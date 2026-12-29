package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/resolver"
)

// harnessRepo writes a harness manifest into dir and commits it.
func harnessRepo(t *testing.T, dir, manifest string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".agents/harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, ".agents/harness", "plugin.json"), manifest)
	initGitRepo(t, dir)
	runGitInDir(t, dir, "add", ".")
	runGitInDir(t, dir, "commit", "-m", "init")
}

func skillRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	initGitRepo(t, dir)
	writeTestFile(t, filepath.Join(dir, "SKILL.md"), "---\nname: skill\ndescription: s\n---\n")
	runGitInDir(t, dir, "add", ".")
	runGitInDir(t, dir, "commit", "-m", "s")
	return dir
}

func profileIncluding(git string) string {
	return fmt.Sprintf(`"profiles":{"p":{"includes":[{"git":%q}]}}`, git)
}

// TestCmdUpdate_FetchesProfileIncludesOfIncludedHarnesses reproduces ynh
// #1489: after a plain folder install, the trust gate reads the profile
// includes of every included harness and delegate from the cache and says to
// run 'ynh update', which must then fetch them.
func TestCmdUpdate_FetchesProfileIncludesOfIncludedHarnesses(t *testing.T) {
	// Each case returns the folder harness's include or delegate entry.
	cases := map[string]func(t *testing.T, folder, c string) string{
		"local include": func(t *testing.T, folder, c string) string {
			harnessRepo(t, filepath.Join(folder, "b"), `{"name":"b","version":"0.1.0",`+profileIncluding(c)+`}`)
			return `"includes":[{"local":"b"}]`
		},
		"git include": func(t *testing.T, _, c string) string {
			b := t.TempDir()
			harnessRepo(t, b, `{"name":"b","version":"0.1.0",`+profileIncluding(c)+`}`)
			return fmt.Sprintf(`"includes":[{"git":%q}]`, b)
		},
		"include of a delegate": func(t *testing.T, _, c string) string {
			b, d := t.TempDir(), t.TempDir()
			harnessRepo(t, b, `{"name":"b","version":"0.1.0",`+profileIncluding(c)+`}`)
			harnessRepo(t, d, fmt.Sprintf(`{"name":"d","version":"0.1.0","includes":[{"git":%q}]}`, b))
			return fmt.Sprintf(`"delegates_to":[{"git":%q,"transport":"native"}]`, d)
		},
		"profile of a delegate": func(t *testing.T, _, c string) string {
			d := t.TempDir()
			harnessRepo(t, d, `{"name":"d","version":"0.1.0",`+profileIncluding(c)+`}`)
			return fmt.Sprintf(`"delegates_to":[{"git":%q,"profile":"p"}]`, d)
		},
	}
	for name, entry := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("YNH_HOME", "")
			folder, c := t.TempDir(), skillRepo(t)
			harnessRepo(t, folder, `{"name":"a","version":"0.1.0","default_vendor":"claude",`+
				`"hooks":{"before_tool":[{"command":"true"}]},`+entry(t, folder, c)+`}`)

			if err := cmdInstall([]string{folder}); err != nil {
				t.Fatalf("install: %v", err)
			}
			accept := func() error { return cmdTrustTo([]string{"accept", "local/a"}, io.Discard, io.Discard) }
			if accept() == nil {
				t.Fatal("precondition: accept must be refused while the profile include is not cached")
			}
			if err := cmdUpdate([]string{"local/a"}); err != nil {
				t.Fatalf("update: %v", err)
			}
			if err := accept(); err != nil {
				t.Fatalf("accept after update: %v", err)
			}
		})
	}
}

// A delegate whose profile include cannot be fetched does not stop the others.
func TestCmdUpdate_BrokenDelegateProfileDoesNotStopTheRest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("YNH_HOME", "")
	folder, c := t.TempDir(), skillRepo(t)
	bad, good := t.TempDir(), t.TempDir()
	harnessRepo(t, bad, `{"name":"bad","version":"0.1.0",`+profileIncluding(filepath.Join(t.TempDir(), "missing"))+`}`)
	harnessRepo(t, good, `{"name":"good","version":"0.1.0",`+profileIncluding(c)+`}`)
	harnessRepo(t, folder, fmt.Sprintf(`{"name":"a","version":"0.1.0","delegates_to":[{"git":%q},{"git":%q}]}`, bad, good))

	if err := cmdInstall([]string{folder}); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := cmdUpdate([]string{"local/a"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, ok := resolver.LookupCache(c, ""); !ok {
		t.Fatal("the second delegate's profile include was not fetched")
	}
}
