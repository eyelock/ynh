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

func TestRefuseOtherSource(t *testing.T) {
	remote := func(source, path, ref string) *plugin.InstalledJSON {
		return &plugin.InstalledJSON{SourceType: "git", Source: source, Path: path, Ref: ref}
	}
	t.Setenv("YNH_HOME", t.TempDir())
	id := installGitHarness(t, "https://github.com/o/a", "one", sha1, "helper", "")

	for name, next := range map[string]*plugin.InstalledJSON{
		"same source, another commit and spelling": remote("git@github.com:o/a.git", "one", sha2),
		"same source from a registry":              {SourceType: "registry", Source: "https://github.com/o/a", Path: "one"},
	} {
		if err := refuseOtherSource(id, next); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, next := range map[string]*plugin.InstalledJSON{
		"another path":       remote("https://github.com/o/a", "two", sha1),
		"another repository": remote("https://github.com/o/b", "one", sha1),
		"a folder":           {SourceType: "local", Source: t.TempDir()},
	} {
		if err := refuseOtherSource(id, next); err == nil {
			t.Errorf("%s: want a refusal", name)
		}
	}

	if err := refuseOtherSource("local/absent", remote("https://github.com/o/a", "", sha1)); err != nil {
		t.Errorf("nothing installed: %v", err)
	}
	if err := os.MkdirAll(harness.InstalledDirByID("local/norecord"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := refuseOtherSource("local/norecord", remote("https://github.com/o/a", "", sha1)); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("an install with no record must be kept, got %v", err)
	}
}
