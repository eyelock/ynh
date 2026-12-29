package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

// An image of a harness with a git native delegate carries what its own trust
// gate reads: the delegate, what the delegate includes and the delegate's own
// delegate. With the sources and this machine's home gone, the gate finds the
// harness accepted, as at the image's start (ynh #1436).
func TestImageBakesNativeDelegates(t *testing.T) {
	fakeHome(t)
	inc := gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"tools","version":"0.1.0","mcp_servers":{"db":{"command":"echo"}}}`,
	})
	nested := gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"deep","version":"0.1.0","default_vendor":"claude"}`,
	})
	deleg := gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"ops","version":"0.1.0","default_vendor":"claude",` +
			`"includes":[{"git":"file://` + inc + `","ref":"` + gitRevParse(t, inc) + `"}],` +
			`"delegates_to":[{"git":"file://` + nested + `","ref":"` + gitRevParse(t, nested) + `","transport":"native"}]}`,
	})
	team := gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"team","version":"0.1.0","default_vendor":"claude",` +
			`"delegates_to":[{"git":"file://` + deleg + `","ref":"` + gitRevParse(t, deleg) + `","transport":"native"}]}`,
	})
	if out, err := installOut(t, team); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	if err := cmdTrustTo([]string{"accept", "local/team"}, io.Discard, io.Discard); err != nil {
		t.Fatalf("trust accept: %v", err)
	}

	image := t.TempDir()
	imageContextHook = func(dir string) {
		if err := assembler.CopyTree(filepath.Join(dir, "harness"), filepath.Join(image, "harness")); err != nil {
			t.Error(err)
		}
		// copyTreeWithGit, as the clones' .git is what the cache lookup needs.
		if err := copyTreeWithGit(filepath.Join(dir, "home"), filepath.Join(image, "home")); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { imageContextHook = nil })
	if err := cmdImageTo([]string{"local/team", "--dry-run"}, io.Discard, io.Discard); err != nil {
		t.Fatalf("image: %v", err)
	}

	for _, src := range []string{inc, nested, deleg, team} {
		if err := os.RemoveAll(src); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("YNH_HOME", filepath.Join(image, "home"))
	p, err := harness.LoadDir(filepath.Join(image, "harness"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := loadTrustStore()
	if err != nil {
		t.Fatal(err)
	}
	st := trustStatusFor("local/team", p, store, nil)
	if st.State != trustAccepted {
		t.Fatalf("the image's gate reads the harness as %s: %s", st.State, strings.Join(st.Problems, "; "))
	}
}

// A relative source naming a folder of the harness's own repository cannot be
// found from the plain folder the image holds, and the build says so, whether
// the harness sits at the repository's root or in a subfolder of it.
func TestBakeIncludeCache_RefusesRelativeSourceIntoOwnRepo(t *testing.T) {
	ops := `{"name":"ops","version":"0.1.0"}`
	for _, tc := range []struct{ name, dir, declares string }{
		{"delegate from a subfolder", "team/", `"delegates_to":[{"git":".","path":"ops","transport":"native"}]`},
		{"delegate from the root", "", `"delegates_to":[{"git":"./ops","transport":"native"}]`},
		{"include from the root", "", `"includes":[{"git":"./ops"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeHome(t)
			repo := gitRepoWith(t, map[string]string{
				tc.dir + ".agents/harness/plugin.json":     `{"name":"team","version":"0.1.0",` + tc.declares + `}`,
				tc.dir + "ops/.agents/harness/plugin.json": ops,
			})
			p, err := harness.LoadDir(filepath.Join(repo, tc.dir))
			if err != nil {
				t.Fatal(err)
			}
			err = bakeIncludeCache(p, p.Includes, t.TempDir(), imageHarnessDir("team"))
			if err == nil || !strings.Contains(err.Error(), "relative path into that harness's git repository") {
				t.Fatalf("err = %v, want a refusal giving the reason", err)
			}
		})
	}
}

// The form docs/docker.md offers a harness at its repository's root, "." with a
// path, is baked under the key the image computes from the harness's folder.
func TestBakeIncludeCache_BakesRootSourceWithPath(t *testing.T) {
	fakeHome(t)
	repo := gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"team","version":"0.1.0",` +
			`"delegates_to":[{"git":".","path":"ops","transport":"native"}]}`,
		"ops/.agents/harness/plugin.json": `{"name":"ops","version":"0.1.0"}`,
	})
	// The install puts the delegate's clone in the cache.
	if out, err := installOut(t, repo); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	p, err := harness.LoadDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := bakeIncludeCache(p, nil, home, imageHarnessDir("team")); err != nil {
		t.Fatal(err)
	}
	entry := resolver.CacheEntryName(imageHarnessDir("team"), "")
	if _, err := os.Stat(filepath.Join(home, "cache", entry, "ops", ".agents", "harness", "plugin.json")); err != nil {
		t.Fatalf("the image's lookup would miss the delegate: %v", err)
	}
}
