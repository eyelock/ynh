package resolver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// CheckFetchedSource refuses an include or delegate source that reads a
// directory on this machine when the harness naming it, at harnessDir, was
// fetched from elsewhere: an absolute "local" path, a "git" source that is an
// absolute path or a file:// URL, or a relative one that leaves the harness's
// repository. Its author would otherwise choose which of the user's files the
// harness reads. The allow-list does not lift this: it says which sources the
// user trusts, not which ones somebody else's harness may name for them.
//
// A harness that itself came from a repository on disk (a file:// URL or a
// path) may name file:// URLs: the user chose to read from their disk, and no
// harness from the network can lead to such a one, since its own file://
// source is refused.
func CheckFetchedSource(gs harness.GitSource, harnessDir string) error {
	named := gs.Git
	switch {
	case gs.IsLocal():
		if !filepath.IsAbs(gs.Local) {
			return nil // confined to the harness, see resolveLocalSource
		}
		named = gs.Local
	case gs.Git == "":
		return nil
	}
	from, fetched := fetchedFrom(harnessDir)
	if !fetched {
		return nil
	}
	if !gs.IsLocal() {
		if isFileURL(gs.Git) && (isFileURL(from) || filepath.IsAbs(from)) {
			return nil
		}
		if !readsThisMachine(gs.Git, harnessDir) {
			return nil
		}
	}
	return fmt.Errorf("source %q reads a directory on this machine, which a harness fetched from elsewhere may not name; if you added it to an installed harness, remove it (ynh include remove), then fork the harness (ynh fork) and add your folder to the fork", named)
}

func isFileURL(url string) bool {
	return strings.HasPrefix(strings.ToLower(url), "file://")
}

// readsThisMachine reports whether a git source, named by a fetched harness,
// is a directory on this machine other than the harness's own repository.
func readsThisMachine(git, harnessDir string) bool {
	switch {
	case filepath.IsAbs(git), isFileURL(git):
		return true
	case strings.HasPrefix(git, "git@"):
		// git reads "git@x" as a path unless a ":" comes before any "/".
		colon, slash := strings.Index(git, ":"), strings.Index(git, "/")
		return colon < 0 || slash >= 0 && slash < colon
	case strings.HasPrefix(git, "."):
		// A cached clone holds the whole repository. An installed copy
		// holds only the harness.
		root := harnessDir
		if within(config.CacheDir(), harnessDir) {
			root = gitToplevel(harnessDir)
		}
		target := GitSourceURL(git, harnessDir)
		return dirIdentity(target) != dirIdentity(root) && !within(root, target) &&
			!namesRepoRootFromCopy(git, harnessDir, target)
	}
	return false
}

// namesRepoRootFromCopy reports whether git climbs from an installed copy of
// a subfolder towards its repository's root ("../.."), no higher than the
// subfolder was deep. `ynh image` bakes that source into the cache under the
// path it gives from the copy. The path must not be a repository itself, so
// nothing is cloned from it.
func namesRepoRootFromCopy(git, harnessDir, target string) bool {
	if !within(config.HarnessesDir(), harnessDir) {
		return false
	}
	ins, err := plugin.LoadInstalledJSON(harnessDir)
	if err != nil || ins.Path == "" {
		return false
	}
	up := strings.Split(filepath.ToSlash(filepath.Clean(git)), "/")
	if slices.ContainsFunc(up, func(part string) bool { return part != ".." }) {
		return false
	}
	if len(up) > len(strings.Split(filepath.ToSlash(filepath.Clean(ins.Path)), "/")) {
		return false
	}
	_, err = os.Stat(filepath.Join(target, ".git"))
	return errors.Is(err, fs.ErrNotExist)
}

// IsFetched reports whether the harness at dir came from elsewhere.
func IsFetched(dir string) bool {
	_, fetched := fetchedFrom(dir)
	return fetched
}

// fetchedFrom reports whether the harness at dir came from elsewhere, and the
// URL it came from, "" when that is not known. It did when it is in a cached
// clone of a remote repository, or is a copy ynh installed from one. A
// directory anywhere else is the user's own.
func fetchedFrom(dir string) (string, bool) {
	// A relative source is cloned again from the clone that names it, so
	// follow a cached clone's origin back while it stays in ynh's home.
	for range 16 {
		if !within(config.CacheDir(), dir) {
			break
		}
		// As written, before any url.insteadOf rewrite.
		out, err := exec.Command(gitBin, "-C", dir, "config", "--get", "remote.origin.url").Output()
		origin := strings.TrimSpace(string(out))
		if err != nil || !filepath.IsAbs(origin) {
			return origin, true
		}
		if !within(config.HomeDir(), origin) {
			return "", false // a clone of a repository the user has on disk
		}
		dir = origin
	}
	if within(config.CacheDir(), dir) {
		return "", true
	}
	if !within(config.HarnessesDir(), dir) {
		return "", false
	}
	rel, err := filepath.Rel(dirIdentity(config.HarnessesDir()), dirIdentity(dir))
	if err != nil {
		return "", true
	}
	name, _, _ := strings.Cut(rel, string(filepath.Separator))
	return installedFrom(filepath.Join(config.HarnessesDir(), name))
}

// installedFrom is fetchedFrom for the installed copy at dir, by its record.
// An install never copies the source's record, so it is ynh's own. An install
// old enough to have none kept its provenance in the manifest, and a copy
// with neither is the user's own. A record that cannot be read is taken as
// remote.
func installedFrom(dir string) (string, bool) {
	var kind, url string
	ins, err := plugin.LoadInstalledJSON(dir)
	switch {
	case err == nil:
		kind, url = ins.SourceType, ins.Source
	case !errors.Is(err, fs.ErrNotExist):
		return "", true
	default:
		hj, herr := plugin.LoadPluginJSON(dir)
		if herr != nil || hj.InstalledFrom == nil {
			return "", false
		}
		kind, url = hj.InstalledFrom.SourceType, hj.InstalledFrom.Source
	}
	return url, kind != "local" && kind != "source"
}
