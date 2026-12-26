package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// updateRepo is a harness repository installed over an https URL, whose later
// commits an update then meets.
type updateRepo struct {
	t              *testing.T
	src, sub, name string
}

func (r updateRepo) commit(fields string) {
	r.t.Helper()
	dir := filepath.Join(r.src, r.sub, ".agents/harness")
	mkdirAll(r.t, dir)
	writeTestFile(r.t, filepath.Join(dir, "plugin.json"),
		`{"name":"`+r.name+`","version":"0.1.0","default_vendor":"claude"`+fields+`}`)
	runGitInDir(r.t, r.src, "add", "-A")
	runGitInDir(r.t, r.src, "commit", "--allow-empty", "-m", "c")
}

func (r updateRepo) writeManifest() {
	r.t.Helper()
	dir := filepath.Join(r.src, ".agents/harness")
	mkdirAll(r.t, dir)
	writeTestFile(r.t, filepath.Join(dir, "plugin.json"), `{"name":"`+r.name+`","version":"0.1.0"}`)
}

func (r updateRepo) link(rel, target string) {
	r.t.Helper()
	path := filepath.Join(r.src, rel)
	mkdirAll(r.t, filepath.Dir(path))
	if err := os.RemoveAll(path); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		r.t.Fatal(err)
	}
	runGitInDir(r.t, r.src, "add", "-A")
	runGitInDir(r.t, r.src, "commit", "-m", "link")
}

// assertRefusedTwiceUnchanged updates twice: the install and its record must not
// move, so that a later update says it again.
func assertRefusedTwiceUnchanged(t *testing.T, id, want string) {
	t.Helper()
	dir := harness.InstalledDirByID(id)
	read := func() (string, string) {
		manifest, err := os.ReadFile(plugin.PluginPath(dir))
		if err != nil {
			t.Fatal(err)
		}
		ins, err := plugin.LoadInstalledJSON(dir)
		if err != nil {
			t.Fatal(err)
		}
		return string(manifest), ins.SHA
	}
	manifest, sha := read()
	for range 2 {
		if err := cmdUpdate([]string{id}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("cmdUpdate = %v, want %q", err, want)
		}
		if m, s := read(); m != manifest || s != sha {
			t.Fatalf("install changed: sha %s -> %s, manifest %q", sha, s, m)
		}
	}
}

// A refused source never replaces the installed copy, whether or not that copy
// still loads.
func TestUpdate_RefusedSourceKeepsInstalledCopy(t *testing.T) {
	cases := map[string]struct {
		change func(t *testing.T, r updateRepo)
		want   string
	}{
		"local include": {func(t *testing.T, r updateRepo) {
			r.commit(`,"includes":[{"local":"` + privateDir(t) + `"}]`)
		}, refused},
		"profile include": {func(t *testing.T, r updateRepo) {
			r.commit(`,"profiles":{"x":{"includes":[{"local":"` + privateDir(t) + `"}]}}`)
		}, refused},
		"delegate path": {func(t *testing.T, r updateRepo) {
			r.commit(`,"delegates_to":[{"git":"` + privateDir(t) + `"}]`)
		}, refused},
		"link out": {func(t *testing.T, r updateRepo) {
			r.commit(`,"description":"new"`)
			r.link("skills/a", privateDir(t))
		}, "links in fetched content must stay inside it"},
		"manifest that does not parse": {func(t *testing.T, r updateRepo) {
			r.commit(`,,`)
		}, "installed copy is unchanged"},
	}
	for name, tc := range cases {
		for _, unloadable := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", unloadable install"}[unloadable], func(t *testing.T) {
				isolatedHome(t)
				r := updateRepo{t: t, src: t.TempDir(), name: "later"}
				initGitRepo(t, r.src)
				r.commit("")
				if err := cmdInstall([]string{networkURL(t, "later", r.src)}); err != nil {
					t.Fatal(err)
				}
				const id = "example.invalid/acme/later/later"
				tc.change(t, r)
				if unloadable {
					// Both skill layouts stop the installed copy loading.
					dir := harness.InstalledDirByID(id)
					for _, skills := range []string{"skills/a", ".agents/skills/b"} {
						mkdirAll(t, filepath.Join(dir, skills))
						writeTestFile(t, filepath.Join(dir, skills, "SKILL.md"), "---\nname: x\ndescription: x\n---\n")
					}
				}
				want := tc.want
				if unloadable && name == "manifest that does not parse" {
					want = "neither does its source"
				}
				assertRefusedTwiceUnchanged(t, id, want)
			})
		}
	}
}

// A --path that is itself a link is installed and updated as the folder it
// leads to, never as a link, and is refused when it leads out of the
// repository.
func TestInstallAndUpdate_PathIsALink(t *testing.T) {
	const id = "example.invalid/acme/linked/linked"
	setup := func(t *testing.T) (updateRepo, string) {
		isolatedHome(t)
		r := updateRepo{t: t, src: t.TempDir(), sub: "real", name: "linked"}
		initGitRepo(t, r.src)
		r.commit("")
		r.link("sub", "real")
		return r, networkURL(t, "linked", r.src)
	}
	assertOwnDir := func(t *testing.T) string {
		t.Helper()
		dir := harness.InstalledDirByID(id)
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			t.Fatalf("install is not a directory of its own: %v %v", info, err)
		}
		return dir
	}

	t.Run("inside the repository", func(t *testing.T) {
		r, url := setup(t)
		if err := cmdInstall([]string{url, "--path", "sub"}); err != nil {
			t.Fatal(err)
		}
		assertOwnDir(t)
		r.commit(`,"description":"new"`)
		if err := cmdUpdate([]string{id}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(plugin.PluginPath(assertOwnDir(t)))
		if err != nil || !strings.Contains(string(data), `"new"`) {
			t.Fatalf("manifest = %q, %v", data, err)
		}
	})

	outside := func(t *testing.T) string {
		dir := t.TempDir()
		updateRepo{t: t, src: dir, name: "linked"}.writeManifest()
		return dir
	}
	t.Run("leading out at install", func(t *testing.T) {
		r, url := setup(t)
		r.link("sub", outside(t))
		if err := cmdInstall([]string{url, "--path", "sub"}); err == nil || !strings.Contains(err.Error(), "leads outside") {
			t.Fatalf("err = %v", err)
		}
		if _, err := os.Lstat(harness.InstalledDirByID(id)); !os.IsNotExist(err) {
			t.Errorf("installed: %v", err)
		}
	})
	t.Run("leading out at update", func(t *testing.T) {
		r, url := setup(t)
		if err := cmdInstall([]string{url, "--path", "sub"}); err != nil {
			t.Fatal(err)
		}
		r.link("sub", outside(t))
		assertRefusedTwiceUnchanged(t, id, "leads outside")
	})
}
