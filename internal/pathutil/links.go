package pathutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// maxLinkHops bounds how many symlinks one link may lead through. It is the
// limit of filepath.EvalSymlinks, so no chain a reader here would follow is
// cut short, and a loop is refused.
const maxLinkHops = 255

// ErrLinkLeaves is what CheckLinks refuses a tree with.
var ErrLinkLeaves = errors.New("links in fetched content must stay inside it")

// CheckLinks returns an error if any symlink in the tree at root leads out of
// it. Content fetched from elsewhere is read, copied and exported following
// links, so a link that leaves the tree would read the user's own files.
// CheckSubpath cannot see this: it looks at a path as text.
func CheckLinks(root string) error {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	return filepath.WalkDir(real, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != real && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		rel, err := filepath.Rel(real, path)
		if err != nil {
			return err
		}
		if !linkStays(real, root, rel) {
			return fmt.Errorf("symlink %q leads outside %s or loops: %w", filepath.ToSlash(rel), root, ErrLinkLeaves)
		}
		return nil
	})
}

// LinkLeaves reports whether rel, under root, is a symlink that leads out of
// root. Anything that is not a symlink does not.
func LinkLeaves(root, rel string) bool {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return true
	}
	info, err := os.Lstat(filepath.Join(real, rel))
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return false
	}
	return !linkStays(real, root, rel)
}

// linkStays follows the path rel under root, a resolved directory, one
// component at a time (an absolute target may name root either resolved or as
// given) and reports whether it stays under root at every step.
// A dangling link is judged by where it points, since the target may exist on
// the machine that reads it. A link may not step out and back in, because a
// copy of the tree elsewhere would not come back. Nothing may lead into .git.
func linkStays(root, given, rel string) bool {
	sep := string(filepath.Separator)
	pending := strings.Split(rel, sep)
	var at []string
	hops := 0
	for len(pending) > 0 {
		part := pending[0]
		pending = pending[1:]
		switch {
		case part == "" || part == ".":
			continue
		case part == "..":
			if len(at) == 0 {
				return false
			}
			at = at[:len(at)-1]
			continue
		case strings.EqualFold(part, ".git"):
			return false
		}
		path := filepath.Join(root, filepath.Join(at...), part)
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&fs.ModeSymlink == 0 {
			at = append(at, part)
			continue
		}
		if hops++; hops > maxLinkHops {
			return false
		}
		target, err := os.Readlink(path)
		if err != nil {
			return false
		}
		if filepath.IsAbs(target) {
			inside, ok := insideAbs(target, root, given)
			if !ok {
				return false
			}
			at, target = nil, inside
		}
		pending = append(strings.Split(filepath.FromSlash(target), sep), pending...)
	}
	return true
}

// insideAbs returns what follows the root in an absolute link target, for a
// target that begins with one of roots.
func insideAbs(target string, roots ...string) (string, bool) {
	for _, root := range roots {
		if abs, err := filepath.Abs(root); err == nil {
			if target == abs {
				return "", true
			}
			if rest, ok := strings.CutPrefix(target, abs+string(filepath.Separator)); ok {
				return rest, true
			}
		}
	}
	return "", false
}
