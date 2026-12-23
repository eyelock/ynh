// Package runsnap turns a harness's run directory into content-addressed
// snapshots behind a stable link (ynh #765).
//
// A run assembles into a staging folder, hashes the tree, and seals it as
// <run>/.snapshots/<name>/<hash>, reusing the snapshot already there when it still
// hashes to the same value. <run>/<name> is then swapped, atomically, to a symlink to the
// snapshot. A session that already holds a snapshot keeps reading it
// unchanged however many later runs build or reuse others, because a
// snapshot a session holds is never rewritten: Seal replaces a written-into
// snapshot at the same path only when no session holds it, and otherwise
// seals a sibling beside it.
//
// Every function here that changes <run>/<name> or .snapshots/<name> must be
// called under the caller's assembly lock (assembler.LockRunDir) for that
// name. Seal ends by deleting every snapshot that is neither the one it just
// made current, pinned (PinPath) nor held: a session holds its snapshot's shared lock for the
// child vendor's whole life, so a snapshot that can be locked exclusively
// without waiting has no live session. Stale staging folders, which no one
// else can hold under the assembly lock, are cleared too.
package runsnap

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/config"
)

// SnapshotsDirName is the folder under the run directory that holds every
// snapshot. Code that lists the run directory must skip it.
const SnapshotsDirName = ".snapshots"

const stagingPrefix = ".staging-"

// pinsDirName is the folder under the run directory that holds the links Seal
// pins, <run>/.pins/<name>/<label>. It is apart from the snapshot store, where
// every folder is a snapshot.
const pinsDirName = ".pins"

// Snapshot is a sealed run directory.
type Snapshot struct {
	Name   string // the run-dir name, as in <run>/<name>
	Hash   string // hex SHA-256 of the tree
	Dir    string // the snapshot's real path
	Link   string // the stable link, <run>/<name>
	Reused bool   // an existing snapshot with this hash was used

	release func()
}

// Release drops the snapshot's shared lock. Safe to call more than once.
func (s *Snapshot) Release() {
	if s != nil && s.release != nil {
		s.release()
		s.release = nil
	}
}

// IsSnapshotsDir reports whether a run-directory entry name is the snapshot
// store, or its pins, rather than a harness.
func IsSnapshotsDir(name string) bool { return name == SnapshotsDirName || name == pinsDirName }

// Stage makes an empty staging folder (0700) for name's next assembly, first
// clearing staging folders an earlier, interrupted run left behind. The caller
// must hold the assembly lock: that is what makes those folders safe to clear.
func Stage(runRoot, name string) (string, error) {
	base := filepath.Join(runRoot, SnapshotsDirName, name)
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", fmt.Errorf("creating snapshot dir: %w", err)
	}
	if entries, err := os.ReadDir(base); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), stagingPrefix) {
				_ = os.RemoveAll(filepath.Join(base, e.Name()))
			}
		}
	}
	dir, err := os.MkdirTemp(base, stagingPrefix)
	if err != nil {
		return "", fmt.Errorf("creating staging dir: %w", err)
	}
	return dir, nil
}

// HashTree hashes a folder by relative path, file type and permission bits,
// and content (a symlink by its target). Modification times and the folder
// root's own mode do not count, so identical inputs hash identically.
func HashTree(root string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		mode := info.Mode()
		_, _ = fmt.Fprintf(h, "%q %o ", filepath.ToSlash(rel), uint32(mode.Type())|uint32(mode.Perm()))
		switch {
		case mode&os.ModeSymlink != 0:
			t, err := os.Readlink(path)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(h, "L %q\n", t)
		case mode.IsRegular():
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			n, cerr := io.Copy(h, f)
			_ = f.Close()
			if cerr != nil {
				return cerr
			}
			_, _ = fmt.Fprintf(h, "F %d\n", n)
		default:
			_, _ = fmt.Fprintf(h, "D\n")
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("hashing %s: %w", root, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Stderr is where Seal reports a written-into snapshot it discarded.
var Stderr io.Writer = os.Stderr

// Seal hashes the staged tree and seals it as a snapshot, taking a shared lock
// on the snapshot's lock file at lockPath(key) and swapping <runRoot>/<name>
// to a link to the snapshot. key is the snapshot's folder name: the tree hash,
// or <hash>.<n> for a sibling.
//
// A snapshot already at the hash is re-hashed before it is reused, because a
// vendor may have written into it. Equal: reused. Different and held by a
// session: left alone, and the next sibling <hash>.<n> is tried. Different and
// unheld: replaced, or, when it cannot be removed, passed over like a held one. One line on Stderr says so for each snapshot discarded.
// On error nothing is left locked and the staging folder is removed.
func Seal(runRoot, name, staging string, lockPath func(key string) string, pins ...string) (*Snapshot, error) {
	fail := func(err error) (*Snapshot, error) {
		_ = os.RemoveAll(staging)
		return nil, err
	}
	hash, err := HashTree(staging)
	if err != nil {
		return fail(err)
	}
	base := filepath.Join(runRoot, SnapshotsDirName, name)
	var key, dest string
	reused := false
	for n := 0; ; n++ {
		key = hash
		if n > 0 {
			key = fmt.Sprintf("%s.%d", hash, n)
		}
		dest = filepath.Join(base, key)
		fi, err := os.Lstat(dest)
		if err != nil || !fi.IsDir() {
			if err := sealInto(staging, dest); err != nil {
				return fail(err)
			}
			break
		}
		got, err := HashTree(dest)
		if err == nil && got == hash {
			reused = true
			_ = os.RemoveAll(staging)
			break
		}
		unlock, ok := tryLockExclusive(lockPath(key))
		if !ok {
			continue // a session holds the written-into snapshot
		}
		rmErr := os.RemoveAll(dest)
		unlock()
		if rmErr != nil {
			// A vendor wrote something that cannot be removed (a read-only
			// folder with files in it). Failing would fail every later run of
			// the harness, so pass it over as a held one is; Prune retries.
			_, _ = fmt.Fprintf(Stderr, "ynh: snapshot %s of %s had been written into and could not be removed (%v); using a new one\n", key, name, rmErr)
			continue
		}
		_, _ = fmt.Fprintf(Stderr, "ynh: snapshot %s of %s had been written into; rebuilt it\n", key, name)
		if err := sealInto(staging, dest); err != nil {
			return fail(err)
		}
		break
	}
	release, err := LockShared(lockPath(key))
	if err != nil {
		return nil, err
	}
	link := filepath.Join(runRoot, name)
	if err := swapLink(link, filepath.Join(SnapshotsDirName, name, key)); err != nil {
		release()
		return nil, err
	}
	// Before Prune, so the snapshot a moved pin leaves behind goes now.
	for _, label := range pins {
		if err := pin(runRoot, name, label, key); err != nil {
			release()
			return nil, err
		}
	}
	Prune(runRoot, name, key, lockPath)
	return &Snapshot{Name: name, Hash: hash, Dir: dest, Link: link, Reused: reused, release: release}, nil
}

func sealInto(staging, dest string) error {
	if err := os.Chmod(staging, 0o700); err != nil {
		return fmt.Errorf("sealing snapshot: %w", err)
	}
	if err := os.Rename(staging, dest); err != nil {
		return fmt.Errorf("sealing snapshot: %w", err)
	}
	return nil
}

// PinPath is the stable path of name's pin for label: it resolves to the
// snapshot the last Seal given that label made, whatever <run>/<name> has been
// swapped to since (ynh #1330).
func PinPath(runRoot, name, label string) string {
	return filepath.Join(runRoot, pinsDirName, name, label)
}

// Pinned reports whether name has a pin for label.
func Pinned(runRoot, name, label string) bool {
	_, err := os.Lstat(PinPath(runRoot, name, label))
	return err == nil
}

// PinnedNames is the run-dir names that have a pin folder.
func PinnedNames(runRoot string) []string {
	entries, _ := os.ReadDir(filepath.Join(runRoot, pinsDirName))
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// PinsDir is the folder that holds name's pins.
func PinsDir(runRoot, name string) string {
	return filepath.Join(runRoot, pinsDirName, name)
}

// RemovePins removes every pin of name, so that project links planted through
// them stop resolving. The snapshots they held go at the next Prune.
func RemovePins(runRoot, name string) error {
	return os.RemoveAll(PinsDir(runRoot, name))
}

// pin points name's pin for label at the snapshot key, making it if needed.
// Prune keeps a pinned snapshot.
func pin(runRoot, name, label, key string) error {
	link := PinPath(runRoot, name, label)
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		return fmt.Errorf("creating pin dir: %w", err)
	}
	return swapLink(link, filepath.Join("..", "..", SnapshotsDirName, name, key))
}

// pinnedKeys is the snapshots name's pins point at.
func pinnedKeys(runRoot, name string) map[string]bool {
	keys := map[string]bool{}
	dir := filepath.Join(runRoot, pinsDirName, name)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if target, err := os.Readlink(filepath.Join(dir, e.Name())); err == nil {
			keys[filepath.Base(target)] = true
		}
	}
	return keys
}

// Prune deletes every snapshot of name except current, and those pinned, that
// no session holds: one whose lock can be taken exclusively without waiting. Its lock file goes
// with it. A snapshot it cannot lock, or cannot remove, is left for the next
// run. The caller must hold the assembly lock for name, which is what stops a
// run from taking a shared lock between the check and the removal.
func Prune(runRoot, name, current string, lockPath func(key string) string) {
	base := filepath.Join(runRoot, SnapshotsDirName, name)
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	pinned := pinnedKeys(runRoot, name)
	for _, e := range entries {
		hash := e.Name()
		if hash == current || pinned[hash] || strings.HasPrefix(hash, stagingPrefix) || !e.IsDir() {
			continue
		}
		unlock, ok := tryLockExclusive(lockPath(hash))
		if !ok {
			continue
		}
		if err := os.RemoveAll(filepath.Join(base, hash)); err == nil {
			// The Codex secrets file lives in the cache, not in the snapshot.
			_ = config.RemoveMCPEnv(filepath.Join(base, hash))
			_ = os.Remove(lockPath(hash))
		}
		unlock()
	}
}

// swapLink makes link a symlink to target (relative to link's folder) such
// that a reader resolving link sees the old target or the new one, never
// nothing. A real directory left by a ynh from before snapshots is removed
// once; that single swap is not atomic.
func swapLink(link, target string) error {
	if fi, err := os.Lstat(link); err == nil && fi.Mode()&os.ModeSymlink == 0 {
		if err := os.RemoveAll(link); err != nil {
			return fmt.Errorf("replacing run dir %s: %w", link, err)
		}
	}
	tmp := fmt.Sprintf("%s.tmp-%d", link, os.Getpid())
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return fmt.Errorf("creating run link: %w", err)
	}
	if err := os.Rename(tmp, link); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("swapping run link: %w", err)
	}
	return nil
}
