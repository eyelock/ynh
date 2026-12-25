package resolver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
)

// linkRepo commits a repository holding skills/s/SKILL.md and one symlink.
func linkRepo(t *testing.T, link, target string) string {
	t.Helper()
	src := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", src, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	if err := os.MkdirAll(filepath.Join(src, "skills", "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "skills", "s", "SKILL.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(src, link)); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "c")
	return src
}

func TestFetchedLinkOutIsRefused(t *testing.T) {
	outside := t.TempDir()
	for name, link := range map[string]struct{ at, target, path string }{
		"include path is the link": {"inc", outside, "inc"},
		"file in a skill":          {"skills/s/notes", filepath.Join(outside, "f"), ""},
		"instructions":             {"AGENTS.md", "../../AGENTS.md", ""},
		"unrelated to the path":    {"other", outside, "skills"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			src := linkRepo(t, link.at, link.target)
			gs := harness.GitSource{Git: "file://" + src, Path: link.path}
			for attempt := range 2 {
				_, _, err := ResolveGitSource(gs, "")
				if err == nil || !strings.Contains(err.Error(), "leads outside") {
					t.Fatalf("attempt %d: err = %v, want a refusal", attempt, err)
				}
			}
			if _, ok := LookupCache(gs.Git, ""); ok {
				t.Error("a refused clone was left in the cache")
			}
		})
	}
}

// A link added upstream after the first fetch is refused by the update, and by
// a later read of the cache.
func TestFetchedLinkAddedLaterIsRefused(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	src := linkRepo(t, "in", "skills")
	gs := harness.GitSource{Git: "file://" + src}
	if _, _, err := ResolveGitSource(gs, ""); err != nil {
		t.Fatalf("a link inside the repository was refused: %v", err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(src, "out")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "out"}} {
		cmd := exec.Command("git", append([]string{"-C", src, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if _, _, err := ResolveGitSource(gs, ""); err == nil {
		t.Fatal("update: want a refusal")
	}
	if _, _, err := ResolveGitSourceFromCache(gs, ""); err == nil {
		t.Fatal("cache read: want a refusal")
	}
}

// A repository named by a directory on this machine is the user's own.
func TestOwnDirectoryLinkIsAllowed(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	src := linkRepo(t, "out", t.TempDir())
	if _, _, err := ResolveGitSource(harness.GitSource{Git: src}, ""); err != nil {
		t.Fatal(err)
	}
}
