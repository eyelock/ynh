package resolver

import (
	"os"
	"path/filepath"
	"testing"
)

// A cached clone already at a full-SHA ref has nothing to ask the remote
// (ynh #1399): it is not fetched, and the working tree is still put back.
func TestEnsureRepo_CachedPinnedCommitIsNotFetched(t *testing.T) {
	isolate(t)
	repo := newRepo(t, "data.txt")
	sha := gitCommit(repo, "HEAD")
	first, err := EnsureRepo(repo, sha)
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(first.Path, "data.txt")
	want, err := os.ReadFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(data, []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(first.Path, "stray.txt")
	if err := os.WriteFile(stray, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fetches := fetchCounter(t)
	// The remote is gone: nothing is asked of it.
	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}

	got, err := EnsureRepo(repo, sha)
	if err != nil {
		t.Fatal(err)
	}
	if *fetches != 0 {
		t.Errorf("fetched %d times, want 0", *fetches)
	}
	if got.SHA != sha || got.ResolvedRef != sha || got.Changed || got.Cloned {
		t.Errorf("result = %+v", got)
	}
	if b, err := os.ReadFile(data); err != nil || string(b) != string(want) {
		t.Errorf("edited file not restored: %q, %v", b, err)
	}
	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Errorf("untracked file not removed: %v", err)
	}
}

// A cached clone that is not at the pinned commit is still fetched.
func TestEnsureRepo_CachedCloneOffThePinIsFetched(t *testing.T) {
	isolate(t)
	repo := newRepo(t, "data.txt")
	sha := gitCommit(repo, "HEAD")
	first, err := EnsureRepo(repo, sha)
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, first.Path, "-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "--allow-empty", "-m", "moved")
	fetches := fetchCounter(t)

	got, err := EnsureRepo(repo, sha)
	if err != nil {
		t.Fatal(err)
	}
	if *fetches != 1 || got.SHA != sha {
		t.Errorf("fetches = %d, SHA = %s, want 1 and %s", *fetches, got.SHA, sha)
	}
}
