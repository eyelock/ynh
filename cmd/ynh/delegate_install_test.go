package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/namespace"
	"github.com/eyelock/ynh/internal/plugin"
)

// harnessDir writes a harness called name in dir, which runs command.
func harnessDir(t *testing.T, dir, name, command, more string) string {
	t.Helper()
	body := `{"name":"` + name + `","version":"0.1.0","mcp_servers":{"x":{"command":"` + command + `"}}` + more + `}`
	if err := writePluginJSONFile(dir, []byte(body)); err != nil {
		t.Fatal(err)
	}
	return realDir(dir)
}

// installAccepted installs the folder dir and accepts it, as a person would.
func installAccepted(t *testing.T, dir string) {
	t.Helper()
	if err := cmdInstall([]string{dir, "--trust"}); err != nil {
		t.Fatal(err)
	}
}

// installState is what an install of id and the launcher of name amount to.
func installState(t *testing.T, id, name string) []any {
	t.Helper()
	ptr, err := harness.LoadPointerByID(id)
	if err != nil {
		t.Fatal(err)
	}
	launcher, err := os.ReadFile(filepath.Join(config.BinDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	store, err := loadTrustStore()
	if err != nil {
		t.Fatal(err)
	}
	return []any{ptr, string(launcher), store.Harnesses}
}

// folderWithDelegate is a new Git repository with an a2a delegate in ./helper
// called helper, the shape that replaced an install of the same name.
func folderWithDelegate(t *testing.T) (dir, sub string) {
	t.Helper()
	dir = t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	harnessDir(t, dir, "team", "true", `,"delegates_to":[{"git":".","path":"helper","transport":"a2a"}]`)
	sub = harnessDir(t, filepath.Join(dir, "helper"), "helper", "echo other", "")
	return dir, sub
}

func TestTrustRoutesNeverReplaceADelegateInstallFromAnotherSource(t *testing.T) {
	routes := map[string]func(dir string) error{
		"folder run": func(dir string) error { return acceptFolderRunFor(dir, io.Discard) },
		"check": func(dir string) error {
			var out, errOut bytes.Buffer
			err := cmdCheck([]string{dir, "--trust"}, &out, &errOut)
			if err != nil {
				return &checkFailure{errOut.String() + err.Error()}
			}
			return nil
		},
	}
	for name, run := range routes {
		t.Run(name, func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			mine := harnessDir(t, t.TempDir(), "helper", "true", "")
			installAccepted(t, mine)
			dir, sub := folderWithDelegate(t)
			before := installState(t, "local/helper", "helper")

			err := run(dir)
			if err == nil {
				t.Fatal("want the run refused")
			}
			for _, want := range []string{"nothing was accepted", "local/helper is already installed from folder " + mine, "comes from folder " + sub} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error lacks %q:\n%v", want, err)
				}
			}
			if after := installState(t, "local/helper", "helper"); !reflect.DeepEqual(before, after) {
				t.Errorf("the install, its launcher or the trust records changed:\n%v\n%v", before, after)
			}
		})
	}
}

type checkFailure struct{ msg string }

func (f *checkFailure) Error() string { return f.msg }

// A folder that has gone is still where its install came from.
func TestDelegateInstallKeepsAnInstallWhoseFolderIsGone(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	mine := harnessDir(t, filepath.Join(t.TempDir(), "mine"), "helper", "true", "")
	installAccepted(t, mine)
	if err := os.RemoveAll(mine); err != nil {
		t.Fatal(err)
	}
	dir, _ := folderWithDelegate(t)

	err := acceptFolderRunFor(dir, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "already installed from folder "+mine) {
		t.Fatalf("want a refusal naming the gone folder, got %v", err)
	}
}

// Another id of the same name installs, but the bare-name launcher stays with
// the install that had it.
func TestDelegateInstallLeavesAnotherInstallsLauncher(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	idA := installGitHarness(t, "github.com/o/a", "", sha1, "helper", mcpFields("true"))
	if err := generateLauncher("helper", idA); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(config.BinDir(), "helper"))
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := folderWithDelegate(t)

	if err := acceptFolderRunFor(dir, io.Discard); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(config.BinDir(), "helper"))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("the launcher was taken over:\n%s", after)
	}
}

func TestRefuseReplacement(t *testing.T) {
	remote := func(source, path, ref string) *plugin.InstalledJSON {
		return &plugin.InstalledJSON{SourceType: "git", Source: source, Path: path, Ref: ref, SHA: ref}
	}
	t.Setenv("YNH_HOME", t.TempDir())
	id := installGitHarness(t, "https://github.com/o/a", "one", sha1, "helper", "")

	for name, next := range map[string]*plugin.InstalledJSON{
		"same source and commit, another spelling": remote("git@github.com:o/a.git", "one", sha1),
		"same source from a registry":              {SourceType: "registry", Source: "https://github.com/o/a", Path: "one", SHA: sha1},
	} {
		if err := refuseReplacement(id, next); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, next := range map[string]*plugin.InstalledJSON{
		"another path":       remote("https://github.com/o/a", "two", sha1),
		"another repository": remote("https://github.com/o/b", "one", sha1),
		"a folder":           {SourceType: "local", Source: t.TempDir()},
	} {
		if err := refuseReplacement(id, next); err == nil {
			t.Errorf("%s: want a refusal", name)
		}
	}

	unrecorded := installGitHarness(t, "https://github.com/o/c", "", "main", "helper", "")
	if err := refuseReplacement(unrecorded, remote("https://github.com/o/c", "", sha1)); err == nil || !strings.Contains(err.Error(), "no recorded commit") {
		t.Errorf("an install with no recorded commit must be kept, got %v", err)
	}
	// History that cannot be fetched is not taken to be newer.
	gone := "file://" + filepath.Join(t.TempDir(), "gone")
	lost := installGitHarness(t, gone, "", sha1, "helper", "")
	if err := refuseReplacement(lost, remote(gone, "", sha2)); err == nil || !strings.Contains(err.Error(), "cannot be told") {
		t.Errorf("unknown history must keep the install, got %v", err)
	}

	if err := refuseReplacement("local/absent", remote("https://github.com/o/a", "", sha1)); err != nil {
		t.Errorf("nothing installed: %v", err)
	}
	if err := os.MkdirAll(harness.InstalledDirByID("local/norecord"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := refuseReplacement("local/norecord", remote("https://github.com/o/a", "", sha1)); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("an install with no record must be kept, got %v", err)
	}
}

// helperRepo is a repository holding the harness "helper". commit changes what
// it runs, commits and returns the commit.
func helperRepo(t *testing.T) (src string, commit func(command string) string) {
	t.Helper()
	manifest := func(command string) string {
		return `{"name":"helper","version":"0.1.0","mcp_servers":{"x":{"command":"` + command + `"}}}`
	}
	src = gitRepoWith(t, map[string]string{".agents/harness/plugin.json": manifest("true")})
	return src, func(command string) string {
		writeTestFile(t, filepath.Join(src, ".agents", "harness", "plugin.json"), manifest(command))
		gitIn(t, src, "add", ".")
		gitIn(t, src, "commit", "-qm", command)
		return gitRevParse(t, src)
	}
}

// folderPinning is a new folder harness whose a2a delegate is src at sha.
func folderPinning(t *testing.T, src, sha string) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	return harnessDir(t, dir, "team", "true",
		`,"delegates_to":[{"git":"file://`+src+`","ref":"`+sha+`","transport":"a2a"}]`)
}

// gitInstallState is what a git install of id, its launcher and the trust
// records amount to.
func gitInstallState(t *testing.T, id string) []any {
	t.Helper()
	dir := harness.InstalledDirByID(id)
	ins, err := plugin.LoadInstalledJSON(dir)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, p := range []string{filepath.Join(dir, plugin.PluginDir, plugin.PluginFile), filepath.Join(config.BinDir(), "helper")} {
		body, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, string(body))
	}
	store, err := loadTrustStore()
	if err != nil {
		t.Fatal(err)
	}
	return []any{ins, files, store.Harnesses[id]}
}

func TestTrustRoutesNeverRollADelegateInstallBack(t *testing.T) {
	routes := map[string]func(t *testing.T, dir string) error{
		"folder run": func(_ *testing.T, dir string) error { return acceptFolderRunFor(dir, io.Discard) },
		"check": func(_ *testing.T, dir string) error {
			var out, errOut bytes.Buffer
			if err := cmdCheck([]string{dir, "--trust"}, &out, &errOut); err != nil {
				return &checkFailure{errOut.String() + err.Error()}
			}
			return nil
		},
		"install": func(t *testing.T, dir string) error {
			_, err := installOut(t, dir, "--trust")
			return err
		},
		"trust accept": func(t *testing.T, dir string) error {
			if out, err := installOut(t, dir); err != nil {
				t.Fatalf("installing the folder: %v\n%s", err, out)
			}
			return cmdTrustTo([]string{"accept", "local/team"}, io.Discard, io.Discard)
		},
	}
	for name, run := range routes {
		t.Run(name, func(t *testing.T) {
			fakeHome(t)
			src, commit := helperRepo(t)
			old := gitRevParse(t, src)
			current := commit("echo current")
			if out, err := installOut(t, "file://"+src, "--ref", current, "--trust"); err != nil {
				t.Fatalf("install: %v\n%s", err, out)
			}
			id := namespace.CanonicalID("file://"+src, "helper")
			before := gitInstallState(t, id)

			err := run(t, folderPinning(t, src, old))
			if err == nil {
				t.Fatal("want the rollback refused")
			}
			for _, want := range []string{"nothing was accepted", id + " is installed at commit " + shortSHA(current), "commit " + shortSHA(old) + " does not come after it"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error lacks %q:\n%v", want, err)
				}
			}
			if after := gitInstallState(t, id); !reflect.DeepEqual(before, after) {
				t.Errorf("the install, its launcher or its trust record changed:\n%v\n%v", before, after)
			}
		})
	}
}

// An install that tracks a branch, the plain `ynh install`, moves forward with
// a delegate's pin, but neither back nor onto another line of history.
func TestDelegateInstallMovesATrackedInstallOnlyForward(t *testing.T) {
	fakeHome(t)
	src, commit := helperRepo(t)
	old := gitRevParse(t, src)
	gitIn(t, src, "checkout", "-qb", "side")
	side := commit("echo side")
	gitIn(t, src, "checkout", "-q", "main")
	current := commit("echo current")
	if out, err := installOut(t, "file://"+src); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	newer := commit("echo newer")
	id := namespace.CanonicalID("file://"+src, "helper")
	installedAt := func() string {
		ins, err := plugin.LoadInstalledJSON(harness.InstalledDirByID(id))
		if err != nil {
			t.Fatal(err)
		}
		return ins.SHA
	}

	for name, sha := range map[string]string{"older": old, "another branch": side} {
		err := acceptFolderRunFor(folderPinning(t, src, sha), io.Discard)
		if err == nil || !strings.Contains(err.Error(), "does not come after it") {
			t.Errorf("%s: want a refusal, got %v", name, err)
		}
		if got := installedAt(); got != current {
			t.Errorf("%s: installed at %s, want %s", name, got, current)
		}
	}

	if err := acceptFolderRunFor(folderPinning(t, src, newer), io.Discard); err != nil {
		t.Fatalf("a newer commit: %v", err)
	}
	if got := installedAt(); got != newer {
		t.Errorf("installed at %s, want %s", got, newer)
	}
}
