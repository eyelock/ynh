package main

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
)

// errNestedRefused marks an allow-list refusal, which callers treat as an
// error, unlike a fetch failure.
type errNestedRefused struct{ err error }

func (e *errNestedRefused) Error() string { return e.err.Error() }
func (e *errNestedRefused) Unwrap() error { return e.err }

// fetchDelegateProfileIncludes fetches, for every delegate p reaches, the
// includes of every profile of the delegate and of the harnesses it includes,
// which `ynh trust` reads from the cache (ynh #1489). The delegates must be
// fetched already. One that cannot be completed is reported and the rest are
// still fetched.
func fetchDelegateProfileIncludes(p *harness.Harness, cfg *config.Config) error {
	flat, err := resolver.FlattenDelegates(p.DelegatesTo, p.Dir, p.Name, resolver.ResolveDelegateLocal)
	if err != nil {
		return err
	}
	var errs []error
	for _, d := range flat {
		if err := resolver.FetchEveryProfile(d.Harness, cfg); err != nil {
			errs = append(errs, fmt.Errorf("delegate %s: %w", d.Harness.Name, err))
		}
	}
	return errors.Join(errs...)
}

// isNestedRefusal reports whether err is an allow-list refusal from
// fetchNestedDelegates.
func isNestedRefusal(err error) bool {
	var r *errNestedRefused
	return errors.As(err, &r)
}

// sameDir reports whether a and b name the same directory.
func sameDir(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// fetchNestedDelegates fetches the delegates that p's own delegates reach,
// the ones its delegates_to do not name, so the whole flattened graph is in
// the cache before a run and `ynh trust` can read every delegate's servers.
// Each source is checked against the allow-list first. p's own delegates
// must already be fetched. It returns what each nested delegate resolved to,
// for the install record, each anchored to the delegate that declares it
// (never a bare relative string). A source that is the root itself is not
// recorded. An allow-list refusal comes back as an error for which
// isNestedRefusal is true.
func fetchNestedDelegates(p *harness.Harness, cfg *config.Config) ([]plugin.ResolvedSourceJSON, error) {
	var got []plugin.ResolvedSourceJSON
	withIncludes := map[string]bool{}
	// fetchIncludes fetches the includes of the delegate at base, once, since
	// the cache-only trust walk reads a delegate's own includes too (its
	// sensors and MCP servers) and would otherwise find them missing.
	fetchIncludes := func(base string) error {
		if withIncludes[base] {
			return nil
		}
		withIncludes[base] = true
		l, err := harness.LoadDir(base)
		if err != nil || len(l.Includes) == 0 || (p.Name != "" && l.Name == p.Name) {
			return nil // the walk reports a delegate it cannot load
		}
		if _, err := resolver.Resolve(l, cfg); err != nil {
			return fmt.Errorf("includes of delegate %s: %w", l.Name, err)
		}
		return nil
	}
	_, err := resolver.FlattenDelegates(p.DelegatesTo, p.Dir, p.Name, func(gs harness.GitSource, dir string) (string, error) {
		if dir == p.Dir {
			// One of p's own: its repository is fetched already, its includes
			// are not.
			base, _, err := resolver.ResolveGitSourceFromCache(gs, dir)
			if err != nil {
				return base, err
			}
			return base, fetchIncludes(base)
		}
		if err := cfg.CheckSource(gs.Git, dir); err != nil {
			return "", &errNestedRefused{err}
		}
		url := resolver.GitSourceURL(gs.Git, dir)
		base, res, err := resolver.ResolveGitSource(gs, dir)
		_, installed := resolver.InstalledFolder(gs, dir)
		if err == nil && res != nil && !installed {
			// The walk skips the root, but still resolves it, so it is
			// fetched (the cache-only trust walk needs it); it is not
			// recorded, since the root is no resolved source of itself.
			if gs.Path == "" && sameDir(url, p.Dir) {
				return base, nil
			}
			if l, lerr := harness.LoadDir(base); lerr == nil && p.Name != "" && l.Name == p.Name {
				return base, nil
			}
			got = append(got, plugin.ResolvedSourceJSON{Git: url, Ref: res.ResolvedRef, Path: gs.Path, SHA: res.SHA})
		}
		if err != nil {
			return base, err
		}
		return base, fetchIncludes(base)
	})
	return got, err
}
