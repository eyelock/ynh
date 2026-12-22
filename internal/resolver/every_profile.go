package resolver

import (
	"maps"
	"slices"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
)

// ResolveEveryProfileLocal is ResolveIncludesLocal for every profile a run
// could select: none, each of p's own, and each of every included harness's
// (--profile, --focus). The trust gate of a folder run reads it, so that an
// include only a profile declares needs accepting too (ynh #1327).
func ResolveEveryProfileLocal(p *harness.Harness) ([]ResolveResult, error) {
	return resolveEveryProfile(p, nil, localSource)
}

// localSource resolves a source without touching the network, the harness's
// own repo excepted (see ResolveSelectedLocal).
func localSource(gs harness.GitSource, dir string) (string, *RepoResult, error) {
	fetch := repoFunc(lookupOnlyRepo)
	if IsOwnRepoSource(gs, dir) {
		fetch = RefreshOwnRepo
	}
	return resolveGitSourceWith(gs, dir, fetch)
}

// resolveEveryProfile walks the includes of p, and of every harness they
// reach, once with no profile and once with each profile. Each harness's
// profiles are walked on their own, not in combination: a profile changes
// only what its own harness includes, so this reaches what any combination
// would. A result may be listed more than once.
func resolveEveryProfile(p *harness.Harness, cfg *config.Config, resolve sourceResolver) ([]ResolveResult, error) {
	var out []ResolveResult
	walked := map[string]bool{}
	queue := []*harness.Harness{p}
	for len(queue) > 0 {
		h := queue[0]
		queue = queue[1:]
		variants := []*harness.Harness{h}
		for _, name := range slices.Sorted(maps.Keys(h.Profiles)) {
			v, err := harness.ResolveProfile(h, name)
			if err != nil {
				return nil, err
			}
			variants = append(variants, v)
		}
		for _, v := range variants {
			results, _, err := walkIncludes(v, cfg, resolve, nil)
			if err != nil {
				return nil, err
			}
			for _, r := range results {
				out = append(out, r)
				// A picked include's own includes are not followed.
				if r.Harness != nil && len(r.Content.Paths) == 0 && !walked[r.id] {
					walked[r.id] = true
					queue = append(queue, r.Harness)
				}
			}
		}
	}
	return out, nil
}
