//go:build unix

package runsnap

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/eyelock/ynh/internal/config"
)

func lockPathFn(root string) func(string) string {
	return func(h string) string { return filepath.Join(root, "locks", h+".lock") }
}

func build(t *testing.T, root, name string, files map[string]string) *Snapshot {
	t.Helper()
	st, err := Stage(root, name)
	if err != nil {
		t.Fatal(err)
	}
	for p, c := range files {
		full := filepath.Join(st, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Seal(root, name, st, lockPathFn(root))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Release)
	return s
}

func TestUnchangedRebuildReusesSnapshot(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{".claude/a.md": "one", "b": "two"}
	a := build(t, root, "h", files)
	b := build(t, root, "h", files)
	if a.Hash != b.Hash || a.Dir != b.Dir {
		t.Fatalf("expected reuse: %s vs %s", a.Dir, b.Dir)
	}
	if a.Reused || !b.Reused {
		t.Fatalf("Reused: first=%v second=%v", a.Reused, b.Reused)
	}
	entries, _ := os.ReadDir(filepath.Join(root, SnapshotsDirName, "h"))
	if len(entries) != 1 {
		t.Fatalf("want one snapshot and no staging, got %d entries", len(entries))
	}
	got, err := filepath.EvalSymlinks(filepath.Join(root, "h"))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(a.Dir)
	if got != want {
		t.Fatalf("link resolves to %s, want %s", got, want)
	}
}

func TestChangedInputsMakeNewSnapshotAndKeepOld(t *testing.T) {
	root := t.TempDir()
	a := build(t, root, "h", map[string]string{"f": "v1"})
	b := build(t, root, "h", map[string]string{"f": "v2"})
	if a.Hash == b.Hash {
		t.Fatal("different content hashed the same")
	}
	data, err := os.ReadFile(filepath.Join(a.Dir, "f"))
	if err != nil || string(data) != "v1" {
		t.Fatalf("live session's snapshot changed: %q %v", data, err)
	}
	data, _ = os.ReadFile(filepath.Join(root, "h", "f"))
	if string(data) != "v2" {
		t.Fatalf("link not swapped: %q", data)
	}
}

func TestModeAndPathAffectHash(t *testing.T) {
	d1, d2 := t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(d1, "x"), []byte("c"), 0o644)
	_ = os.WriteFile(filepath.Join(d2, "x"), []byte("c"), 0o755)
	h1, _ := HashTree(d1)
	h2, _ := HashTree(d2)
	if h1 == h2 {
		t.Fatal("mode ignored")
	}
}

func TestSwapReplacesPreexistingRealDirOnce(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "h")
	_ = os.MkdirAll(old, 0o755)
	_ = os.WriteFile(filepath.Join(old, "legacy"), []byte("x"), 0o644)
	s := build(t, root, "h", map[string]string{"f": "v1"})
	fi, err := os.Lstat(filepath.Join(root, "h"))
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("not a link: %v %v", fi, err)
	}
	if _, err := os.Stat(filepath.Join(s.Link, "legacy")); err == nil {
		t.Fatal("legacy file survived")
	}
}

func TestSwapIsAtomicUnderReaders(t *testing.T) {
	root := t.TempDir()
	build(t, root, "h", map[string]string{"f": "v0"})
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				// Where the link points just before the read. Every snapshot
				// here has a distinct hash, so the same target afterwards means
				// no swap happened in between.
				before, beforeErr := os.Readlink(filepath.Join(root, "h"))
				if _, err := readThroughLink(filepath.Join(root, "h", "f")); err != nil {
					obs := missingPathObservations(root, before, beforeErr, err)
					t.Errorf("reader saw a missing path: %v\n%s", err, missingPathDiagnostics(root, obs))
					return
				}
			}
		}()
	}
	for i := range 60 {
		// Each snapshot stays held until the test ends: this test is about the
		// link swap, and a reader resolving the link is not a session, so it
		// holds no lock and an unheld old snapshot may be pruned under it.
		build(t, root, "h", map[string]string{"f": "v" + string(rune('a'+i%26)) + string(rune('A'+i/26))})
	}
	close(stop)
	wg.Wait()
}

// readThroughLink reads path, which resolves through the swapped link h. A
// lookup that races the rename over h can return ENOENT although the swap is
// atomic: the old snapshot cannot be missing, because build holds every
// snapshot until cleanup, so Prune skips it, and the new one is complete
// before the rename. Evidence: the red CI run on kernel 7.0 hit the miss, but
// its diagnostics are not conclusive (h had moved between the read and the
// checks, and only the after target was stat'ed); a Linux container under
// load on kernel 6.10 reproduced the miss. A reader that resolves again
// succeeds, so an ENOENT is retried up to 5 times; a path that stays missing
// across all of them (a snapshot or link really gone) still fails.
func readThroughLink(path string) ([]byte, error) {
	var err error
	for range 5 {
		var b []byte
		if b, err = os.ReadFile(path); err == nil {
			return b, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		runtime.Gosched()
	}
	return nil, err
}

// missingPathObservations is what a reader that saw h/f missing can learn at
// once, before anything slow runs: the writer keeps swapping the whole time,
// so a check made tens of milliseconds later says nothing about the moment of
// the miss. before is where h pointed just before the failed read; it is read
// again after the checks. The writer's every snapshot has its own hash, so an
// unchanged target means no swap happened in between.
func missingPathObservations(root, before string, beforeErr, readErr error) string {
	var b strings.Builder
	link := filepath.Join(root, "h")
	fmt.Fprintf(&b, "failed read of h/f: %v\n", readErr)
	fmt.Fprintf(&b, "readlink h just before the read: %q %v\n", before, beforeErr)
	_, err := os.Lstat(link)
	fmt.Fprintf(&b, "lstat h: %v\n", err)
	_, err = os.Stat(filepath.Join(link, "f"))
	fmt.Fprintf(&b, "stat h/f: %v\n", err)
	after, afterErr := os.Readlink(link)
	fmt.Fprintf(&b, "readlink h after: %q %v\n", after, afterErr)
	if afterErr == nil {
		_, err = os.Stat(filepath.Join(root, after))
		fmt.Fprintf(&b, "stat target: %v\n", err)
		_, err = os.Stat(filepath.Join(root, after, "f"))
		fmt.Fprintf(&b, "stat target/f: %v\n", err)
	}
	_, reread := os.ReadFile(filepath.Join(link, "f"))
	fmt.Fprintf(&b, "read h/f again: %v\n", reread)
	fmt.Fprintf(&b, "verdict: %s\n", classifyMiss(before, beforeErr, after, afterErr, reread))
	return b.String()
}

// classifyMiss says what a failed read most likely was, from where h pointed
// before the read and after the checks, and whether a re-read worked. The
// same target both times means no swap between them (every snapshot has a
// distinct hash), so a clean re-read is the kernel's lookup and a path still
// missing is a link or snapshot that is really gone.
func classifyMiss(before string, beforeErr error, after string, afterErr, reread error) string {
	switch {
	case beforeErr != nil:
		return "h was already missing before the read: the link itself was gone, a swapLink bug"
	case afterErr != nil:
		return "h is missing after the checks: the link itself was gone, a swapLink bug"
	case before != after && reread == nil:
		return "h moved to another snapshot between the read and the checks and reads clean now: not conclusive"
	case before != after:
		return "h moved to another snapshot in between and still fails: not conclusive, read the lines above"
	case reread == nil:
		return "same target before and after, and a clean re-read: a transient lookup miss in the kernel, not swapLink"
	default:
		return "same target before and after and still missing: the snapshot or its file is really gone, a swapLink or lock bug"
	}
}

// missingPathDiagnostics adds the slow, environmental facts, after the
// observations above were taken: the kernel and the temp dir's filesystem
// (the swap rests on rename over a symlink being atomic there).
func missingPathDiagnostics(root, observations string) string {
	var b strings.Builder
	b.WriteString(observations)
	run := func(name string, args ...string) {
		out, err := exec.Command(name, args...).CombinedOutput()
		fmt.Fprintf(&b, "$ %s %s\n%s", name, strings.Join(args, " "), out)
		if err != nil {
			fmt.Fprintf(&b, "(%v)\n", err)
		}
	}
	run("uname", "-a")
	run("df", "-P", root)
	if out, err := exec.Command("stat", "-f", "-c", "filesystem type: %T", root).CombinedOutput(); err == nil {
		b.Write(out)
	}
	entries, _ := os.ReadDir(filepath.Join(root, SnapshotsDirName, "h"))
	fmt.Fprintf(&b, "snapshots: %d\n", len(entries))
	return b.String()
}

func TestClassifyMiss(t *testing.T) {
	gone := errors.New("no such file")
	tests := []struct {
		name          string
		before, after string
		beforeErr     error
		afterErr      error
		reread        error
		want          string
	}{
		{name: "kernel miss", before: "s/a", after: "s/a", want: "transient lookup miss in the kernel"},
		{name: "snapshot really gone", before: "s/a", after: "s/a", reread: gone, want: "really gone"},
		{name: "swapped, clean now", before: "s/a", after: "s/b", want: "not conclusive"},
		{name: "swapped, still failing", before: "s/a", after: "s/b", reread: gone, want: "not conclusive"},
		{name: "link missing before", beforeErr: gone, after: "s/a", want: "already missing before the read"},
		{name: "link missing after", before: "s/a", afterErr: gone, reread: gone, want: "missing after the checks"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyMiss(tt.before, tt.beforeErr, tt.after, tt.afterErr, tt.reread)
			if !strings.Contains(got, tt.want) {
				t.Errorf("classifyMiss = %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

func TestSharedLockHeld(t *testing.T) {
	root := t.TempDir()
	a := build(t, root, "h", map[string]string{"f": "v1"})
	f, err := os.OpenFile(lockPathFn(root)(a.Hash), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
		t.Fatal("exclusive lock granted while snapshot held")
	}
	// A second shared holder is fine.
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		t.Fatalf("shared lock refused: %v", err)
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestLiveSessionsSnapshotIsNeverDeleted(t *testing.T) {
	root := t.TempDir()
	a := build(t, root, "h", map[string]string{"f": "v1"}) // live: lock held
	build(t, root, "h", map[string]string{"f": "v2"}).Release()
	build(t, root, "h", map[string]string{"f": "v3"})
	if !exists(a.Dir) {
		t.Fatal("a live session's snapshot was deleted")
	}
	if !exists(lockPathFn(root)(a.Hash)) {
		t.Fatal("a live session's lock file was deleted")
	}
	data, _ := os.ReadFile(filepath.Join(a.Dir, "f"))
	if string(data) != "v1" {
		t.Fatalf("live snapshot changed: %q", data)
	}
}

func TestFinishedSessionsSnapshotIsDeletedByNextRun(t *testing.T) {
	root := t.TempDir()
	a := build(t, root, "h", map[string]string{"f": "v1"})
	b := build(t, root, "h", map[string]string{"f": "v2"})
	if !exists(a.Dir) {
		t.Fatal("snapshot deleted while its session is live")
	}
	a.Release()
	// b is current and held; a is finished and not current.
	c := build(t, root, "h", map[string]string{"f": "v2"})
	if !c.Reused || c.Dir != b.Dir {
		t.Fatal("expected reuse of the current snapshot")
	}
	if exists(a.Dir) {
		t.Fatal("a finished session's non-current snapshot was kept")
	}
	if exists(lockPathFn(root)(a.Hash)) {
		t.Fatal("its lock file was kept")
	}
	if !exists(b.Dir) {
		t.Fatal("current snapshot deleted")
	}
}

func TestCurrentSnapshotIsNeverDeleted(t *testing.T) {
	root := t.TempDir()
	a := build(t, root, "h", map[string]string{"f": "v1"})
	a.Release() // no session holds it
	b := build(t, root, "h", map[string]string{"f": "v1"})
	if !b.Reused || !exists(b.Dir) {
		t.Fatal("the current snapshot was deleted or not reused")
	}
	b.Release()
	Prune(root, "h", b.Hash, lockPathFn(root))
	if !exists(b.Dir) {
		t.Fatal("Prune deleted the current snapshot")
	}
}

// A pruned snapshot takes its Codex secrets file in the cache with it; the
// current snapshot's stays.
func TestPruneRemovesCodexMCPSecrets(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	secret := func(dir string) string {
		return config.MCPEnvDir(dir)
	}
	keep := func(dir string) {
		if err := os.MkdirAll(secret(dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(config.MCPEnvDir(dir), ".env.ynh"), []byte("K=\"v\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Sealing b prunes a, so a's secrets must exist before b is built.
	a := build(t, root, "h", map[string]string{"f": "v1"})
	a.Release()
	keep(a.Dir)
	b := build(t, root, "h", map[string]string{"f": "v2"})
	b.Release()
	keep(b.Dir)
	Prune(root, "h", b.Hash, lockPathFn(root))
	if exists(a.Dir) {
		t.Fatal("the old snapshot was not pruned")
	}
	if exists(secret(a.Dir)) {
		t.Error("the pruned snapshot's secrets folder is still in the cache")
	}
	if !exists(filepath.Join(config.MCPEnvDir(b.Dir), ".env.ynh")) {
		t.Error("Prune removed the current snapshot's secrets file")
	}
}

func TestPruneLeavesOtherHarnessesAndStaging(t *testing.T) {
	root := t.TempDir()
	o := build(t, root, "other", map[string]string{"f": "x"})
	o.Release()
	a := build(t, root, "h", map[string]string{"f": "v1"})
	a.Release()
	b := build(t, root, "h", map[string]string{"f": "v2"})
	staging := filepath.Join(root, SnapshotsDirName, "h", stagingPrefix+"x")
	_ = os.MkdirAll(staging, 0o700)
	Prune(root, "h", b.Hash, lockPathFn(root))
	if !exists(o.Dir) || !exists(staging) {
		t.Fatal("Prune touched another harness's snapshot or a staging folder")
	}
}

// Sessions come and go while runs seal: a held snapshot always survives.
func TestPruneUnderConcurrentSessions(t *testing.T) {
	root := t.TempDir()
	var wg sync.WaitGroup
	var mu sync.Mutex // stands in for the assembly lock
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				mu.Lock()
				st, err := Stage(root, "h")
				if err != nil {
					t.Error(err)
					mu.Unlock()
					return
				}
				_ = os.WriteFile(filepath.Join(st, "f"), []byte{byte('a' + (i+j)%4)}, 0o644)
				s, err := Seal(root, "h", st, lockPathFn(root))
				mu.Unlock()
				if err != nil {
					t.Error(err)
					return
				}
				if !exists(filepath.Join(s.Dir, "f")) {
					t.Error("held snapshot missing")
				}
				s.Release()
			}
		}(i)
	}
	wg.Wait()
}

func TestStageClearsOnlyStaleStaging(t *testing.T) {
	root := t.TempDir()
	a := build(t, root, "h", map[string]string{"f": "v1"})
	stale := filepath.Join(root, SnapshotsDirName, "h", stagingPrefix+"dead")
	_ = os.MkdirAll(stale, 0o700)
	if _, err := Stage(root, "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("stale staging kept")
	}
	if _, err := os.Stat(a.Dir); err != nil {
		t.Fatal("snapshot removed")
	}
}

func captureStderr(t *testing.T) *strings.Builder {
	t.Helper()
	var b strings.Builder
	old := Stderr
	Stderr = &b
	t.Cleanup(func() { Stderr = old })
	return &b
}

func TestWrittenIntoUnheldSnapshotIsReplacedInPlace(t *testing.T) {
	root := t.TempDir()
	out := captureStderr(t)
	files := map[string]string{"f": "v1"}
	a := build(t, root, "h", files)
	probe := filepath.Join(a.Dir, "probe")
	if err := os.WriteFile(probe, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Release()
	b := build(t, root, "h", files)
	if b.Dir != a.Dir || b.Reused {
		t.Fatalf("want in-place rebuild, got dir=%s reused=%v", b.Dir, b.Reused)
	}
	if exists(probe) {
		t.Fatal("written-into file survived")
	}
	if n := strings.Count(out.String(), "ynh: snapshot"); n != 1 {
		t.Fatalf("want one stderr line, got %d: %q", n, out.String())
	}
}

func TestChangedContentAndModeAreDetected(t *testing.T) {
	root := t.TempDir()
	out := captureStderr(t)
	files := map[string]string{"f": "v1"}
	a := build(t, root, "h", files)
	if err := os.WriteFile(filepath.Join(a.Dir, "f"), []byte("zz"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Release()
	b := build(t, root, "h", files)
	if data, _ := os.ReadFile(filepath.Join(b.Dir, "f")); string(data) != "v1" {
		t.Fatalf("content not restored: %q", data)
	}
	if err := os.Chmod(filepath.Join(b.Dir, "f"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.Release()
	c := build(t, root, "h", files)
	if fi, _ := os.Stat(filepath.Join(c.Dir, "f")); fi.Mode().Perm() != 0o644 {
		t.Fatalf("mode not restored: %v", fi.Mode())
	}
	if n := strings.Count(out.String(), "ynh: snapshot"); n != 2 {
		t.Fatalf("want two lines, got %d", n)
	}
}

func TestWrittenIntoHeldSnapshotGetsSibling(t *testing.T) {
	root := t.TempDir()
	out := captureStderr(t)
	files := map[string]string{"f": "v1"}
	a := build(t, root, "h", files) // held
	probe := filepath.Join(a.Dir, "probe")
	if err := os.WriteFile(probe, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := build(t, root, "h", files)
	if b.Dir != a.Dir+".1" {
		t.Fatalf("want sibling %s.1, got %s", a.Dir, b.Dir)
	}
	if !exists(probe) {
		t.Fatal("held snapshot was touched")
	}
	if exists(filepath.Join(b.Dir, "probe")) {
		t.Fatal("sibling is not clean")
	}
	if out.Len() != 0 {
		t.Fatalf("nothing was discarded, but stderr says %q", out.String())
	}
	c := build(t, root, "h", files)
	if c.Dir != b.Dir || !c.Reused {
		t.Fatalf("third run should reuse the sibling, got %s reused=%v", c.Dir, c.Reused)
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected stderr %q", out.String())
	}
	got, _ := filepath.EvalSymlinks(filepath.Join(root, "h"))
	want, _ := filepath.EvalSymlinks(b.Dir)
	if got != want {
		t.Fatalf("link points at %s, want %s", got, want)
	}
	// Once released, Prune removes the written-into snapshot.
	a.Release()
	Prune(root, "h", filepath.Base(b.Dir), lockPathFn(root))
	if exists(a.Dir) {
		t.Fatal("written-into snapshot survived Prune after release")
	}
}

func TestCleanReuseIsSilent(t *testing.T) {
	root := t.TempDir()
	out := captureStderr(t)
	files := map[string]string{"f": "v1"}
	build(t, root, "h", files)
	build(t, root, "h", files)
	if out.Len() != 0 {
		t.Fatalf("unexpected stderr %q", out.String())
	}
}

// A vendor can leave a read-only folder holding a file in a snapshot, which
// RemoveAll cannot clear. The run must still get a clean snapshot, not fail.
func TestWrittenIntoUnremovableSnapshotFallsThroughToSibling(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can remove a read-only folder's files")
	}
	root := t.TempDir()
	out := captureStderr(t)
	files := map[string]string{"f": "v1"}
	a := build(t, root, "h", files)
	locked := filepath.Join(a.Dir, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "x"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	a.Release()

	b := build(t, root, "h", files)
	if b.Dir != a.Dir+".1" {
		t.Fatalf("want sibling %s.1, got %s", a.Dir, b.Dir)
	}
	if got, err := HashTree(b.Dir); err != nil || got != b.Hash {
		t.Fatalf("sibling is not clean: hash=%s err=%v", got, err)
	}
	if n := strings.Count(out.String(), "ynh: snapshot"); n != 1 {
		t.Fatalf("want one stderr line, got %d: %q", n, out.String())
	}
}
