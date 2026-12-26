package resolver

import (
	"os"
	"path/filepath"
	"testing"
)

// A run asks git each question once, and still sees a repository change
// (ynh #1395).
func TestGitMemo(t *testing.T) {
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		if err := gitCmdFunc(append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "f"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit("add", "f")
		runGit("commit", "--quiet", "-m", content)
	}
	runGit("init", "--quiet")
	commit("one")

	RefreshOwnReposOnce()
	t.Cleanup(stopRefreshingOwnReposOnce)

	first, top := gitHead(repo), gitToplevel(repo)
	if first == "" || top == "" {
		t.Fatalf("head %q, top %q", first, top)
	}
	// With git gone, only a remembered answer can be given.
	real := gitBin
	gitBin = filepath.Join(repo, "no-git")
	head, again := gitHead(repo), gitToplevel(repo)
	gitBin = real
	if head != first || again != top {
		t.Errorf("asked git again: head %q, top %q", head, again)
	}

	// Another process moves HEAD: gitCmdFunc does not forget, as gitCmd would.
	commit("two")
	if gitHead(repo) == first {
		t.Error("HEAD moved by another process is not seen")
	}

	// A command of ynh's own forgets the answers about the repository it works
	// on, and only those.
	answered := func() int {
		gitMemo.mu.Lock()
		defer gitMemo.mu.Unlock()
		return len(gitMemo.done)
	}
	other := t.TempDir()
	if err := gitCmd("-C", other, "init", "--quiet"); err != nil {
		t.Fatal(err)
	}
	if answered() != 1 {
		t.Errorf("a command in another repository forgot this one's answers")
	}
	if err := gitCmd("-C", repo, "status"); err != nil {
		t.Fatal(err)
	}
	if answered() != 0 {
		t.Errorf("gitCmd left the answers about its repository")
	}
}
