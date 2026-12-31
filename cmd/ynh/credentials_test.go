package main

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
)

const dummyToken = "dummy-token"

func withUserinfo(url, userinfo string) string {
	return strings.Replace(url, "https://", "https://"+userinfo+"@", 1)
}

// assertNoToken fails if the dummy token is in text or anywhere under ynh's
// home: a file's path or its content.
func assertNoToken(t *testing.T, text string) {
	t.Helper()
	if strings.Contains(text, dummyToken) {
		t.Errorf("output holds the credential:\n%s", text)
	}
	err := filepath.WalkDir(config.HomeDir(), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.Contains(path, dummyToken) {
			t.Errorf("path holds the credential: %s", path)
		}
		if d.Type().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(data), dummyToken) {
				t.Errorf("file holds the credential: %s", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// captureStderr runs f and returns what it wrote to os.Stderr.
func captureStderr(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = old })
	out := make(chan []byte)
	go func() {
		b, _ := io.ReadAll(r)
		out <- b
	}()
	f()
	os.Stderr = old
	_ = w.Close()
	return string(<-out)
}

// runCaptured runs f and returns everything it printed and its error.
func runCaptured(t *testing.T, f func() error) (string, error) {
	t.Helper()
	var out bytes.Buffer
	var err error
	stderr := captureStderr(t, func() {
		captureStdout(t, &out, func() { err = f() })
	})
	text := out.String() + stderr
	if err != nil {
		text += err.Error()
	}
	return text, err
}

func TestInstall_URLCredentialsAreNotKept(t *testing.T) {
	// The subtest names must not hold the token: they name the temp folders.
	for name, userinfo := range map[string]string{"user and token": "user:" + dummyToken, "token alone": dummyToken} {
		t.Run(name, func(t *testing.T) {
			fakeHome(t)
			src := gitRepoWith(t, map[string]string{".agents/harness/plugin.json": `{"name":"planner","version":"0.1.0"}`})
			url := networkURL(t, "planner", src)

			out, err := runCaptured(t, func() error { return cmdInstall([]string{withUserinfo(url, userinfo)}) })
			if err != nil {
				t.Fatalf("install: %v\n%s", err, out)
			}
			if !strings.Contains(out, "credential helper") {
				t.Errorf("install does not say the credential was dropped:\n%s", out)
			}
			assertNoToken(t, out)

			const id = "example.invalid/acme/planner/planner"
			p, err := harness.LoadByID(id)
			if err != nil {
				t.Fatalf("not installed under the id of the bare URL: %v", err)
			}
			if p.InstalledFrom.Source != url {
				t.Errorf("source = %q, want %q", p.InstalledFrom.Source, url)
			}
			for _, run := range []func() error{
				func() error { return cmdList(nil) },
				func() error { return cmdList([]string{"--format", "json"}) },
				func() error { return cmdInfo([]string{id}) },
				func() error { return cmdUpdate([]string{id}) },
			} {
				out, err := runCaptured(t, run)
				if err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
				assertNoToken(t, out)
			}
		})
	}
}

func TestInstall_URLCredentialsAreNotInErrors(t *testing.T) {
	fakeHome(t)
	// A repository that is not there: the fetch fails.
	missing := networkURL(t, "missing", filepath.Join(t.TempDir(), "nothing"))
	for _, source := range []string{
		withUserinfo(missing, "user:"+dummyToken),
		"http://user:" + dummyToken + "@example.invalid/acme/planner",
		"user:" + dummyToken + "@example.invalid/acme/planner",
	} {
		out, err := runCaptured(t, func() error { return cmdInstall([]string{source}) })
		if err == nil {
			t.Fatalf("install of an unreachable source succeeded:\n%s", out)
		}
		assertNoToken(t, out)
	}
}

// installAsBefore leaves ynh's home as an ynh before 0.20.0 left it after
// `ynh install https://<userinfo>@...`, and returns the old id.
func installAsBefore(t *testing.T, url, userinfo string) string {
	t.Helper()
	if _, err := runCaptured(t, func() error { return cmdInstall([]string{url}) }); err != nil {
		t.Fatal(err)
	}
	const id = "example.invalid/acme/planner/planner"
	dir := harness.InstalledDirByID(id)
	ins, err := plugin.LoadInstalledJSON(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := resolver.ReplaceCachedOrigin(url, withUserinfo(url, userinfo)); err != nil {
		t.Fatal(err)
	}
	oldID := userinfo + "@" + id
	ins.Source = withUserinfo(url, userinfo)
	if err := plugin.SaveInstalledJSON(dir, ins); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, harness.InstalledDirByID(oldID)); err != nil {
		t.Fatal(err)
	}
	if err := generateLauncher("planner", oldID); err != nil {
		t.Fatal(err)
	}
	if err := saveTrustStore(trustStore{Harnesses: map[string]trustRecord{oldID: {}}}); err != nil {
		t.Fatal(err)
	}
	return oldID
}

func TestScrubStoredCredentials(t *testing.T) {
	const id = "example.invalid/acme/planner/planner"
	for name, alsoInstalled := range map[string]bool{"moved": false, "already installed without it": true} {
		t.Run(name, func(t *testing.T) {
			fakeHome(t)
			src := gitRepoWith(t, map[string]string{".agents/harness/plugin.json": `{"name":"planner","version":"0.1.0"}`})
			url := networkURL(t, "planner", src)
			oldID := installAsBefore(t, url, "user:"+dummyToken)
			if alsoInstalled {
				if _, err := runCaptured(t, func() error { return cmdInstall([]string{url}) }); err != nil {
					t.Fatal(err)
				}
			}

			out, _ := runCaptured(t, func() error { scrubStoredCredentials(); return nil })
			if !strings.Contains(out, "replace the token") {
				t.Errorf("no advice to replace the token:\n%s", out)
			}
			assertNoToken(t, out)
			if _, err := os.Stat(harness.InstalledDirByID(oldID)); !os.IsNotExist(err) {
				t.Errorf("the old install folder is still there: %v", err)
			}
			if list, err := harness.ListAll(); err != nil || len(list) != 1 {
				t.Errorf("want one install, got %v (%v)", list, err)
			}
			p, err := harness.LoadByID(id)
			if err != nil {
				t.Fatal(err)
			}
			if p.InstalledFrom.Source != url {
				t.Errorf("source = %q, want %q", p.InstalledFrom.Source, url)
			}
			if out, err := runCaptured(t, func() error { return cmdUpdate([]string{id}) }); err != nil {
				t.Fatalf("update after the move: %v\n%s", err, out)
			}

			// A second pass finds nothing to do.
			if out, _ := runCaptured(t, func() error { scrubStoredCredentials(); return nil }); out != "" {
				t.Errorf("second pass printed:\n%s", out)
			}
		})
	}
}
