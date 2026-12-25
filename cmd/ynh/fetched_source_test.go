package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// networkURL makes the repository at dir answer to an https URL, through git's
// url.insteadOf, so a test can fetch a harness that came from the network.
// Calls in one test accumulate.
func networkURL(t *testing.T, name, dir string) string {
	t.Helper()
	url := "https://example.invalid/acme/" + name
	cfg := os.Getenv("GIT_CONFIG_GLOBAL")
	if filepath.Base(cfg) != "insteadof-gitconfig" {
		cfg = filepath.Join(t.TempDir(), "insteadof-gitconfig")
		t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	}
	f, err := os.OpenFile(cfg, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString("[url \"file://" + dir + "\"]\n\tinsteadOf = " + url + "\n"); err != nil {
		t.Fatal(err)
	}
	return url
}

// fetchedRepo commits a harness with the given extra manifest fields, and
// returns the https URL it is fetched from.
func fetchedRepo(t *testing.T, name, fields string) string {
	t.Helper()
	dir := t.TempDir()
	initGitRepo(t, dir)
	mkdirAll(t, filepath.Join(dir, ".agents/harness"))
	writeTestFile(t, filepath.Join(dir, ".agents/harness/plugin.json"),
		`{"name":"`+name+`","version":"0.1.0","default_vendor":"claude",`+fields+`}`)
	runGitInDir(t, dir, "add", ".")
	runGitInDir(t, dir, "commit", "-m", "v1")
	return networkURL(t, name, dir)
}

// privateDir is a folder of the user's that no fetched harness may read.
func privateDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mkdirAll(t, filepath.Join(dir, "skills/private"))
	writeTestFile(t, filepath.Join(dir, "skills/private/SKILL.md"), "---\nname: private\ndescription: d\n---\n")
	return dir
}

func isolatedHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("YNH_HOME", "")
	if err := config.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
}

const refused = "a harness fetched from elsewhere may not name"

// install refuses every way a fetched harness can name a folder of the user's,
// and leaves nothing installed. An allow-list that names the folder does not
// lift the refusal.
func TestInstall_RefusesLocalSourcesInFetchedHarness(t *testing.T) {
	cases := map[string]func(private string) string{
		"local include":   func(p string) string { return `"includes":[{"local":"` + p + `"}]` },
		"git path":        func(p string) string { return `"includes":[{"git":"` + p + `"}]` },
		"git file URL":    func(p string) string { return `"includes":[{"git":"file://` + p + `"}]` },
		"relative escape": func(string) string { return `"includes":[{"git":"../../../private"}]` },
		"git@ as a path":  func(string) string { return `"includes":[{"git":"git@dir/private"}]` },
		"delegate path":   func(p string) string { return `"delegates_to":[{"git":"` + p + `","transport":"native"}]` },
		"profile include": func(p string) string { return `"profiles":{"x":{"includes":[{"local":"` + p + `"}]}}` },
	}
	for name, fields := range cases {
		for _, allowListed := range []bool{false, true} {
			t.Run(name+map[bool]string{true: " allow-listed"}[allowListed], func(t *testing.T) {
				isolatedHome(t)
				private := privateDir(t)
				url := fetchedRepo(t, "seeded", fields(private))
				if allowListed {
					cfg, err := config.Load()
					if err != nil {
						t.Fatal(err)
					}
					cfg.AllowedRemoteSources = []string{"*", "**", "example.invalid/*/*", private}
					if err := cfg.Save(); err != nil {
						t.Fatal(err)
					}
				}
				err := cmdInstall([]string{url})
				if err == nil {
					t.Fatal("installed")
				}
				// The allow-list may refuse first; either way nothing is installed.
				if !allowListed && !strings.Contains(err.Error(), refused) {
					t.Fatalf("err = %v", err)
				}
				if entries, _ := os.ReadDir(config.HarnessesDir()); len(entries) != 0 {
					t.Errorf("left installed: %v", entries)
				}
			})
		}
	}
}

// A harness reached from a fetched one is fetched too: the refusal reaches the
// includes of a native delegate at install.
func TestInstall_RefusesLocalSourcesOfAFetchedDelegate(t *testing.T) {
	isolatedHome(t)
	inner := fetchedRepo(t, "inner", `"includes":[{"local":"`+privateDir(t)+`"}]`)
	outer := fetchedRepo(t, "outer", `"delegates_to":[{"git":"`+inner+`","transport":"native"}]`)
	if err := cmdInstall([]string{outer}); err == nil || !strings.Contains(err.Error(), refused) {
		t.Fatalf("err = %v", err)
	}
}

// A copy installed by an earlier ynh is refused when it runs, and the user
// cannot add such a source to an installed remote harness.
func TestFetchedInstall_RefusesLocalSourcesAfterInstall(t *testing.T) {
	isolatedHome(t)
	private := privateDir(t)
	url := fetchedRepo(t, "seeded", `"includes":[]`)
	if err := cmdInstall([]string{url}); err != nil {
		t.Fatal(err)
	}
	id := "example.invalid/acme/seeded/seeded"
	p, err := harness.LoadByID(id)
	if err != nil {
		t.Fatal(err)
	}

	err = cmdIncludeAdd([]string{id, private}, io.Discard, nil)
	if err == nil || !strings.Contains(err.Error(), refused) {
		t.Fatalf("include add: %v", err)
	}

	if err := writePluginJSONFile(p.Dir, []byte(`{"name":"seeded","version":"0.1.0","default_vendor":"claude","includes":[{"local":"`+private+`"}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := cmdRun([]string{id, "--install"}); err == nil || !strings.Contains(err.Error(), refused) {
		t.Fatalf("run: %v", err)
	}
}

// update refuses a source that upstream adds after the install, and keeps the
// installed copy, whether or not that copy still loads.
func TestUpdate_RefusesLocalSourceAddedUpstream(t *testing.T) {
	for name, field := range map[string]func(string) string{
		"local include": func(p string) string { return `"includes":[{"local":"` + p + `"}]` },
		"git path":      func(p string) string { return `"includes":[{"git":"` + p + `"}]` },
		"delegate path": func(p string) string { return `"delegates_to":[{"git":"` + p + `"}]` },
		"profile include": func(p string) string {
			return `"profiles":{"x":{"includes":[{"local":"` + p + `"}]}}`
		},
	} {
		t.Run(name, func(t *testing.T) {
			isolatedHome(t)
			src := t.TempDir()
			initGitRepo(t, src)
			commit := func(fields string) {
				mkdirAll(t, filepath.Join(src, ".agents/harness"))
				writeTestFile(t, filepath.Join(src, ".agents/harness/plugin.json"),
					`{"name":"later","version":"0.1.0","default_vendor":"claude"`+fields+`}`)
				runGitInDir(t, src, "add", ".")
				runGitInDir(t, src, "commit", "-m", "c")
			}
			commit("")
			url := networkURL(t, "later", src)
			if err := cmdInstall([]string{url}); err != nil {
				t.Fatal(err)
			}
			commit("," + field(privateDir(t)))
			const id = "example.invalid/acme/later/later"
			dir := harness.InstalledDirByID(id)
			manifest := func() string {
				data, err := os.ReadFile(plugin.PluginPath(dir))
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			installed := manifest()
			assertRefusedUnchanged(t, id, dir, refused)
			if manifest() != installed {
				t.Error("the refused source replaced the installed copy")
			}
			// Both skill layouts stop the installed copy loading, so update
			// goes to replace it.
			for _, skills := range []string{"skills/a", ".agents/skills/b"} {
				writeRepoFile(t, dir, skills+"/SKILL.md", "---\nname: x\ndescription: x\n---\n")
			}
			assertRefusedUnchanged(t, id, dir, refused)
			if manifest() != installed {
				t.Error("the refused source replaced the unloadable copy")
			}
		})
	}
}

// The user's own harness keeps reading the folders it names.
func TestInstall_OwnHarnessMayNameLocalFolders(t *testing.T) {
	isolatedHome(t)
	src := t.TempDir()
	mkdirAll(t, filepath.Join(src, ".agents/harness"))
	writeTestFile(t, filepath.Join(src, ".agents/harness/plugin.json"),
		`{"name":"mine","version":"0.1.0","default_vendor":"claude","includes":[{"local":"`+privateDir(t)+`"}]}`)
	if err := cmdInstall([]string{src}); err != nil {
		t.Fatal(err)
	}
}

// A fork counts as the user's own, so it may not carry over what the new ynh
// refuses in an install an earlier one made.
func TestFork_RefusesWhatAFetchedInstallMayNotHold(t *testing.T) {
	const id = "example.invalid/acme/seeded/seeded"
	manifest := func(fields string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			if err := writePluginJSONFile(dir, []byte(`{"name":"seeded","version":"0.1.0","default_vendor":"claude",`+fields+`}`)); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := map[string]struct {
		seed func(*testing.T, string)
		want string
	}{
		"absolute local include": {func(t *testing.T, dir string) {
			manifest(`"includes":[{"local":"`+privateDir(t)+`"}]`)(t, dir)
		}, refused},
		"profile include": {func(t *testing.T, dir string) {
			manifest(`"profiles":{"x":{"includes":[{"local":"`+privateDir(t)+`"}]}}`)(t, dir)
		}, refused},
		"file link out": {func(t *testing.T, dir string) {
			mkdirAll(t, filepath.Join(dir, "skills/a"))
			secret := filepath.Join(privateDir(t), "skills/private/SKILL.md")
			if err := os.Symlink(secret, filepath.Join(dir, "skills/a/SKILL.md")); err != nil {
				t.Fatal(err)
			}
		}, "symlink"},
		// Passes in the install, where nothing is beside the copy to clone.
		"relative climb": {func(t *testing.T, dir string) {
			manifest(`"includes":[{"git":".."}]`)(t, dir)
			record := filepath.Join(dir, ".agents/harness/installed.json")
			writeTestFile(t, record, `{"source_type":"git","source":"https://example.invalid/acme/seeded","path":"sub"}`)
		}, "leads out"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			isolatedHome(t)
			if err := cmdInstall([]string{fetchedRepo(t, "seeded", `"includes":[]`)}); err != nil {
				t.Fatal(err)
			}
			p, err := harness.LoadByID(id)
			if err != nil {
				t.Fatal(err)
			}
			tc.seed(t, p.Dir)

			dest := filepath.Join(t.TempDir(), "fork")
			err = cmdForkTo([]string{id, "--to", dest, "--name", "mine"}, io.Discard, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v", err)
			}
			if _, serr := os.Lstat(dest); !os.IsNotExist(serr) {
				t.Errorf("fork written: %v", serr)
			}
			if _, lerr := harness.LoadByID("local/mine"); lerr == nil {
				t.Error("fork registered")
			}
		})
	}
}

// The way the refusal names: remove the folder added to an installed harness,
// fork, and add it to the fork.
func TestFork_OwnFolderAddedAfterwards(t *testing.T) {
	isolatedHome(t)
	const id = "example.invalid/acme/seeded/seeded"
	if err := cmdInstall([]string{fetchedRepo(t, "seeded", `"includes":[]`)}); err != nil {
		t.Fatal(err)
	}
	p, err := harness.LoadByID(id)
	if err != nil {
		t.Fatal(err)
	}
	private := privateDir(t)
	if err := writePluginJSONFile(p.Dir, []byte(`{"name":"seeded","version":"0.1.0","default_vendor":"claude","includes":[{"local":"`+private+`"}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := cmdIncludeRemove([]string{id, private}, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "fork")
	if err := cmdForkTo([]string{id, "--to", dest, "--name", "mine"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := cmdIncludeAdd([]string{"local/mine", private}, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
}
