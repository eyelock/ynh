//go:build unix

package resolver

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func checkTestRepo(t *testing.T) string {
	t.Helper()
	srcDir := t.TempDir()
	runGit(t, srcDir, "init")
	runGit(t, srcDir, "config", "user.email", "test@test.com")
	runGit(t, srcDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(srcDir, "data.txt"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, srcDir, "add", ".")
	runGit(t, srcDir, "commit", "-m", "init")
	t.Setenv("YNH_HOME", "")
	t.Setenv("HOME", t.TempDir())
	return srcDir
}

// lockHeldByAnother reports whether the flock on lockPath is held, probing
// with a second descriptor (flock locks are per open file description).
func lockHeldByAnother(t *testing.T, lockPath string) bool {
	t.Helper()
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0o644)
	if err != nil {
		t.Fatalf("opening lock: %v", err)
	}
	defer func() { _ = f.Close() }()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return false
	}
	return errors.Is(err, syscall.EWOULDBLOCK)
}

// A failing check removes the clone this call made, and does so while the
// cache entry's lock is still held, so no concurrent install of the same URL
// can be reading it when it goes. The lock file is left in place.
func TestEnsureRepoChecked_RefusalRemovesFreshCloneUnderLock(t *testing.T) {
	src := checkTestRepo(t)
	refused := errors.New("refused")
	var path string
	var heldDuringCheck bool
	res, err := EnsureRepoChecked(src, "", func(r RepoResult) error {
		path = r.Path
		heldDuringCheck = lockHeldByAnother(t, path+".lock")
		return refused
	})
	var ce *CheckError
	if !errors.As(err, &ce) || !errors.Is(err, refused) {
		t.Fatalf("want a CheckError wrapping the refusal, got %v", err)
	}
	if !res.Cloned {
		t.Error("want Cloned true on a fresh clone")
	}
	if !heldDuringCheck {
		t.Error("the check must run with the cache lock held")
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Errorf("the fresh clone must be removed, stat: %v", statErr)
	}
	if _, statErr := os.Stat(path + ".lock"); statErr != nil {
		t.Errorf("the lock file must be left in place: %v", statErr)
	}
	if lockHeldByAnother(t, path+".lock") {
		t.Error("the lock must be released after the call")
	}
}

// A cache entry that existed before the call is never removed by a refusal.
func TestEnsureRepoChecked_RefusalKeepsExistingEntry(t *testing.T) {
	src := checkTestRepo(t)
	first, err := EnsureRepo(src, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = EnsureRepoChecked(src, "", func(RepoResult) error { return errors.New("refused") })
	if err == nil {
		t.Fatal("want the refusal")
	}
	if _, statErr := os.Stat(filepath.Join(first.Path, ".git")); statErr != nil {
		t.Errorf("an existing cache entry must survive a refusal: %v", statErr)
	}
}

// A refusing install racing a plain install of the same entry never breaks
// it: whichever takes the lock second finds a whole clone or makes its own.
func TestEnsureRepoChecked_ConcurrentInstallNotBroken(t *testing.T) {
	src := checkTestRepo(t)
	const rounds = 8
	for i := 0; i < rounds; i++ {
		done := make(chan error, 2)
		go func() {
			_, err := EnsureRepoChecked(src, "", func(RepoResult) error { return errors.New("refused") })
			done <- err
		}()
		go func() {
			r, err := EnsureRepo(src, "")
			if err == nil {
				if _, serr := os.Stat(filepath.Join(r.Path, "data.txt")); serr != nil {
					err = serr
				}
			}
			done <- err
		}()
		var refusals, oks int
		for j := 0; j < 2; j++ {
			if err := <-done; err != nil {
				var ce *CheckError
				if !errors.As(err, &ce) {
					t.Fatalf("round %d: concurrent install broken: %v", i, err)
				}
				refusals++
			} else {
				oks++
			}
		}
		if refusals != 1 || oks != 1 {
			t.Fatalf("round %d: want one refusal and one success, got %d and %d", i, refusals, oks)
		}
	}
}
