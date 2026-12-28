package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/harness"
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

// A relative source of a harness in a subfolder of its repository cannot be
// found from the folder the image holds, and the build says so.
func TestBakeIncludeCache_RefusesRelativeDelegateFromSubfolder(t *testing.T) {
	fakeHome(t)
	repo := gitRepoWith(t, map[string]string{
		"team/.agents/harness/plugin.json":     `{"name":"team","version":"0.1.0","delegates_to":[{"git":".","path":"ops","transport":"native"}]}`,
		"team/ops/.agents/harness/plugin.json": `{"name":"ops","version":"0.1.0"}`,
	})
	p, err := harness.LoadDir(filepath.Join(repo, "team"))
	if err != nil {
		t.Fatal(err)
	}
	err = bakeIncludeCache(p, nil, t.TempDir(), imageHarnessDir("team"))
	if err == nil || !strings.Contains(err.Error(), "name the repository by its URL") {
		t.Fatalf("err = %v, want a refusal naming the relative source", err)
	}
}
