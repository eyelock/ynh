package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

// What a folder run brings from other repositories (ynh #1327): its remote
// includes under every profile, and what each native delegate brings, itself
// or through what it includes. An installed harness's one record covers all of
// this; a folder has a record for each thing it brings.

// delegateRecordPrefix starts the key of a native delegate's record. It is
// part of the key as listed, so a delegate and an include of one source read
// apart.
const delegateRecordPrefix = "delegate:"

// nativeDelegate is one native delegate of a folder run.
type nativeDelegate struct {
	Harness *harness.Harness
	Base    string
	delegateOrigin
}

// delegateOrigin says where a delegate's harness comes from.
type delegateOrigin struct {
	// foreign: from another repository, so what it declares needs accepting.
	// A delegate inside the folder's own tree is the folder's own.
	foreign bool
	// nested: a foreign delegate that another delegate declares.
	nested bool
	// inherited: foreign because the delegate declaring it is, and pinned by
	// that delegate's ref.
	inherited bool
	key       string
	ref       string
	commit    string
}

// nativeDelegatesOf lists the native delegates a run of p starts, read from
// the cache, each with where it comes from.
func nativeDelegatesOf(p *harness.Harness) ([]nativeDelegate, error) {
	origins := map[string]delegateOrigin{} // by the directory resolved to
	flat, _, err := resolver.FlattenDelegatesBy(p.DelegatesTo, p.Dir, p.Name, p.Transport, true, func(gs harness.GitSource, dir string) (string, error) {
		base, err := resolver.ResolveDelegateLocal(gs, dir)
		if err != nil {
			return "", err
		}
		parent := origins[dir]
		var o delegateOrigin
		if gs.Git == "" || resolver.IsOwnRepoSource(gs, dir) {
			o = parent
			if parent.foreign {
				o.key += " > " + strings.TrimSuffix(gs.Git+"//"+gs.Path, "//")
				o.nested, o.inherited = true, true
			}
		} else {
			url := resolver.GitSourceURL(gs.Git, dir)
			o = delegateOrigin{
				foreign: true,
				nested:  dir != p.Dir,
				key:     delegateRecordPrefix + resolver.ShortGitURL(url) + "//" + gs.Path + "@" + gs.Ref,
				ref:     gs.Ref,
			}
			if res, ok := resolver.LookupCache(url, gs.Ref); ok {
				o.commit = res.SHA
			}
		}
		if prev, seen := origins[base]; !seen || !prev.foreign {
			origins[base] = o
		}
		return base, nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]nativeDelegate, 0, len(flat))
	for _, fd := range flat {
		d := nativeDelegate{Harness: fd.Harness, Base: fd.BasePath, delegateOrigin: origins[fd.BasePath]}
		// Another selection carries other servers, so it is another record.
		if d.foreign && fd.Entry.Profile != "" {
			d.key += " (profile " + fd.Entry.Profile + ")"
		}
		if d.foreign && fd.Entry.Focus != "" {
			d.key += " (focus " + fd.Entry.Focus + ")"
		}
		out = append(out, d)
	}
	return out, nil
}

// folderSources is everything a run of the folder harness p brings from other
// repositories that executes something: each remote include, under any
// profile, of the folder and of its native delegates, and the servers of each
// native delegate from another repository. verb and fix are as for
// remoteIncludesFor.
func folderSources(p *harness.Harness, verb, fix string) ([]remoteInclude, error) {
	unreadable := func(problems ...string) error {
		return untrustedf("refusing to %s %s: %s", verb, p.Name, includesUnreadable(p, problems, fix))
	}
	if set := harnessExecutables(p); len(set.Problems) > 0 {
		return nil, unreadable(set.Problems...)
	}
	resolved, err := resolver.ResolveEveryProfileLocal(p)
	if err != nil {
		return nil, unreadable(err.Error())
	}
	delegates, err := nativeDelegatesOf(p)
	if err != nil {
		return nil, unreadable(err.Error())
	}
	for _, d := range delegates {
		r, err := resolver.ResolveIncludesLocal(d.Harness, harness.Selection{})
		if err != nil {
			return nil, unreadable(fmt.Sprintf("delegate %s: includes: %v", d.Harness.Name, err))
		}
		resolved = append(resolved, r...)
	}
	out, err := includeRecords(p, resolved, verb, fix)
	if err != nil {
		return nil, err
	}

	views, _, err := delegateViews(p)
	if err != nil {
		return nil, unreadable(err.Error())
	}
	for _, d := range delegates {
		if !d.foreign {
			continue
		}
		i := slices.IndexFunc(views, func(v delegateView) bool { return v.Name == d.Harness.Name })
		if i < 0 {
			continue
		}
		set := trustSet{MCPServers: collectDelegateMCP("", views[i:i+1], d.Base, nil)}
		if set.count() == 0 {
			continue
		}
		out = append(out, remoteInclude{Key: d.key, Ref: d.ref, Set: set, Commit: d.commit, Delegate: true, Nested: d.nested})
	}
	slices.SortFunc(out, func(a, b remoteInclude) int { return strings.Compare(a.Key, b.Key) })
	return out, nil
}

// unpinnedIn lists, one line each, what keeps --trust from accepting p because
// it is not pinned to a full SHA. Every harness is judged by everything it
// brings (folderSources), installed from a folder or not: an include that only
// a profile or a delegate reaches runs all the same. fix is as for
// remoteIncludesFor.
func unpinnedIn(p *harness.Harness, fix string) ([]string, error) {
	remote, err := folderSources(p, "accept", fix)
	if err != nil {
		return nil, err
	}
	return unpinnedSources(p, remote)
}

// unpinnedSources is unpinnedForAcceptance with the native delegates that other
// delegates declare judged too. remote is p's folderSources.
func unpinnedSources(p *harness.Harness, remote []remoteInclude) ([]string, error) {
	nested, err := unpinnedNestedDelegates(p)
	if err != nil {
		return nil, err
	}
	return append(unpinnedForAcceptance(p, remote), nested...), nil
}

// unpinnedNestedDelegates judges the native delegates that other delegates of p
// declare, which p's own entries do not name.
func unpinnedNestedDelegates(p *harness.Harness) ([]string, error) {
	delegates, err := nativeDelegatesOf(p)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range delegates {
		if !d.nested || d.inherited {
			continue
		}
		if why := notPinned(d.ref); why != "" {
			out = append(out, fmt.Sprintf("native delegate %s: %s", strings.TrimPrefix(d.key, delegateRecordPrefix), why))
		}
	}
	return out, nil
}

// recordedFloating is the floating list of the record of r. A delegate's is
// its own: pins names the harness's delegate entries, not their records.
func recordedFloating(pins []floatingPin, r remoteInclude) []floatingPin {
	if !r.Delegate {
		return floatingFor(pins, r.Key)
	}
	why := notPinned(r.Ref)
	if why == "" {
		return nil
	}
	return []floatingPin{{Entry: r.Key, Why: why, Commit: r.Commit}}
}
