package resolver

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// gitToplevel returns the root of the git working tree containing dir, with
// symlinks resolved, or "" when dir is not inside one.
func gitToplevel(dir string) string {
	top, err := askGit(dir, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(top); err == nil {
		return resolved
	}
	return top
}

// IsOwnRepoSource reports whether a git source is the harness's own repo: a
// relative path ("." or "./sub") that GitSourceURL makes absolute and that
// lies in the same git working tree as harnessDir. Such a source is read live
// anyway, so refreshing its cached clone adds no trust. Everything else
// (another repo on disk, an absolute path, file://, a remote URL, or a harness
// directory that is not a git repo, such as a copy installed from a remote) is
// not, and must not be fetched on every run. Apart from the git toplevel
// lookup it is pure.
func IsOwnRepoSource(gs harness.GitSource, harnessDir string) bool {
	if _, ok := InstalledFolder(gs, harnessDir); ok {
		return true
	}
	if gs.Git == "" || !strings.HasPrefix(gs.Git, ".") || harnessDir == "" {
		return false
	}
	own := gitToplevel(harnessDir)
	if own == "" {
		return false
	}
	return gitToplevel(GitSourceURL(gs.Git, harnessDir)) == own
}

// InstalledFolder is the folder of an installed copy that a relative source
// ("./sub", or "." with a path) of the harness in it names. The copy holds the
// harness's folder without the repository around it, so there is nothing to
// clone: the folder is read as it was installed. It is the source's folder
// without its path. It is false for a source with a ref, which names a commit
// rather than what was installed, for one that is not strictly inside
// harnessDir, and for a copy that is a repository itself (IsOwnRepoSource).
func InstalledFolder(gs harness.GitSource, harnessDir string) (string, bool) {
	if !strings.HasPrefix(gs.Git, ".") || gs.Ref != "" || harnessDir == "" || !within(config.HarnessesDir(), harnessDir) {
		return "", false
	}
	dir := GitSourceURL(gs.Git, harnessDir)
	target := filepath.Join(dir, gs.Path)
	if !within(harnessDir, target) {
		return "", false
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		return "", false
	}
	if top := gitToplevel(harnessDir); top != "" && within(config.HarnessesDir(), top) {
		return "", false
	}
	return dir, true
}

// missingPathError is returned when a source's path is missing from a clone.
type missingPathError struct {
	path, git string
}

func (e *missingPathError) Error() string {
	return fmt.Sprintf("path %q not found in %s", e.path, e.git)
}

// ResolveSourceForRun resolves a delegate's or include's git source for a
// run. The harness's own repo is fetched on every call (cheap, offline, and
// it picks up new commits); any other source is served from the cache so a
// run stays off the network. A path missing from a cached clone that was not just
// fetched gets a hint that the cache may be out of date.
func ResolveSourceForRun(gs harness.GitSource, harnessDir string) (string, *RepoResult, error) {
	return resolveForRunWith(gs, harnessDir, CacheOnlyRepo, RefreshOwnRepo)
}

func resolveForRunWith(gs harness.GitSource, harnessDir string, cached, fetch repoFunc) (string, *RepoResult, error) {
	use := cached
	fresh := false
	if IsOwnRepoSource(gs, harnessDir) {
		use = fetch
		fresh = true
	}
	basePath, res, err := resolveGitSourceWith(gs, harnessDir, func(url, ref string) (RepoResult, error) {
		r, err := use(url, ref)
		if r.Cloned {
			fresh = true
		}
		return r, err
	})
	var missing *missingPathError
	if errors.As(err, &missing) && !fresh {
		return "", nil, fmt.Errorf("%w (the cached copy may be out of date; run `ynh update <harness>` to refresh it)", err)
	}
	return basePath, res, err
}

// ownRepoRefresh remembers which own-repo cache entries this process has
// already refreshed. It is off unless a command turns it on
// (RefreshOwnReposOnce), so a caller that resolves, changes the repo and
// resolves again still sees the change.
var ownRepoRefresh struct {
	mu   sync.Mutex
	on   bool
	done map[string]RepoResult
}

// RefreshOwnReposOnce makes the process refresh each own-repo cache entry
// (IsOwnRepoSource) at most once, however many times its includes, delegates
// and sensors are resolved. One `ynh run` resolves the same includes several
// times (the trust gate, the sensor walks, the run itself), and each pass
// fetched the same cache again: a dozen fetches for one seat launch, minutes
// when the machine is busy (ynh #1241). A command calls it once, at its start.
// It also turns on the memory of git's answers (gitMemo).
func RefreshOwnReposOnce() {
	ownRepoRefresh.mu.Lock()
	defer ownRepoRefresh.mu.Unlock()
	ownRepoRefresh.on = true
	ownRepoRefresh.done = map[string]RepoResult{}
	setGitMemo(true)
}

// stopRefreshingOwnReposOnce turns RefreshOwnReposOnce off and forgets what it
// remembered. For tests.
func stopRefreshingOwnReposOnce() {
	ownRepoRefresh.mu.Lock()
	defer ownRepoRefresh.mu.Unlock()
	ownRepoRefresh.on = false
	ownRepoRefresh.done = nil
	setGitMemo(false)
}

// RefreshOwnRepo is EnsureRepo for the harness's own repo's cache entry: under
// RefreshOwnReposOnce a second call for the same entry returns the first
// call's result without fetching. A failed refresh is not remembered, so the
// next call tries again.
func RefreshOwnRepo(gitURL, ref string) (RepoResult, error) {
	ownRepoRefresh.mu.Lock()
	defer ownRepoRefresh.mu.Unlock()
	if !ownRepoRefresh.on {
		return EnsureRepo(gitURL, ref)
	}
	key := config.CacheDir() + "\x00" + gitURL + "\x00" + ref
	if res, ok := ownRepoRefresh.done[key]; ok {
		return res, nil
	}
	res, err := EnsureRepo(gitURL, ref)
	if err == nil {
		ownRepoRefresh.done[key] = res
	}
	return res, err
}

// ResolveSelectedReadOnly is ResolveIncludesLocal for a command that only
// reads (`ynh info`): it reaches no network and writes nothing in the cache,
// the harness's own repo included. It also returns the focus of an included
// harness when sel names one (--focus ns:name), as ResolveSelectedFromCache
// does for a run.
//
// A run refreshes the own repo's cache entry, so it carries what is committed
// now. Where the entry is at that commit it is read as it is; otherwise the
// commit is read from a temporary clone. done removes those clones: call it,
// error or not, once nothing more is read under the results' BasePaths.
func ResolveSelectedReadOnly(p *harness.Harness, sel harness.Selection) (results []ResolveResult, focus *plugin.Focus, done func(), err error) {
	var tmp string
	done = func() {
		if tmp != "" {
			_ = os.RemoveAll(tmp)
		}
	}
	clones := map[string]RepoResult{}
	readOwn := func(url, ref string) (RepoResult, error) {
		want := ref
		if want == "" {
			want = "HEAD"
		}
		if head := gitCommit(url, want); head != "" {
			if res, ok := LookupCache(url, ref); ok && gitCommit(res.Path, "HEAD") == head {
				return res, nil
			}
		}
		key := url + "\x00" + ref
		if res, ok := clones[key]; ok {
			return res, nil
		}
		if tmp == "" {
			dir, err := os.MkdirTemp("", "ynh-read-*")
			if err != nil {
				return RepoResult{}, err
			}
			tmp = dir
		}
		res, err := ensureRepoLocked(filepath.Join(tmp, repoDirName(url, ref)), NormalizeGitURL(url), ref)
		if err == nil {
			clones[key] = res
		}
		return res, err
	}
	results, focus, err = resolveSelected(p, nil, func(gs harness.GitSource, dir string) (string, *RepoResult, error) {
		fetch := repoFunc(lookupOnlyRepo)
		if IsOwnRepoSource(gs, dir) {
			fetch = readOwn
		}
		return resolveGitSourceWith(gs, dir, fetch)
	}, sel)
	return results, focus, done, err
}

// gitCommit is the full SHA of the commit ref names in the repo at dir, or ""
// when it cannot be told.
func gitCommit(dir, ref string) string {
	out, err := exec.Command(gitBin, "-C", dir, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
