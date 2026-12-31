package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eyelock/ynh/internal/modeltier"
	"github.com/eyelock/ynh/internal/vendor"

	"github.com/eyelock/ynh/internal/backend"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

// resolvedDelegate is a delegates_to entry matched to the installed, trusted
// harness it runs as. A delegate is its own ynh session under its own trust
// grant, so the parent's digest does not cover its commands.
type resolvedDelegate struct {
	// ID is the installed harness's canonical id, the key of its trust grant.
	ID string
	// Harness is the installed harness the entry resolved to.
	Harness *harness.Harness
	// Profile and Focus are the entry's selection, carried through to the
	// launch. At most one is set.
	Profile string
	Focus   string
	// Entry is the delegates_to entry itself, which carries the parent's
	// per-entry model and effort.
	Entry harness.Delegate
}

// delegateSource is where a delegates_to entry points, in a form comparable
// with an install's recorded source: a remote URL and path, or a local folder.
type delegateSource struct {
	git   string // the remote source as spelled, to fetch and install it by
	url   string // normalised remote URL, empty for a local folder
	path  string // subdirectory within the remote
	ref   string
	local string // absolute folder, empty for a remote
}

func (s delegateSource) String() string {
	if s.local != "" {
		return s.local
	}
	if s.path != "" {
		return s.url + " (path " + s.path + ")"
	}
	return s.url
}

// normalizeSourceURL reduces a Git URL to host/path so the https, ssh and
// shorthand spellings of one repository compare equal.
func normalizeSourceURL(u string) string {
	s := strings.TrimSpace(u)
	if rest, ok := strings.CutPrefix(s, "git@"); ok {
		s = strings.Replace(rest, ":", "/", 1)
	}
	for _, p := range []string{"https://", "http://", "ssh://git@", "ssh://"} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
	return s
}

func cleanSubpath(p string) string {
	p = filepath.ToSlash(filepath.Clean(p))
	if p == "." {
		return ""
	}
	return p
}

func realDir(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// delegateEntrySource says where parent's entry d points. A relative git
// source ("." for the parent's own repo) is the parent's folder when the
// parent runs from a source tree, and the parent's own remote when the
// parent is a git install, whose copy is not a repository. An absolute git
// source is a local folder, the same as a local entry.
func delegateEntrySource(parent *harness.Harness, d harness.Delegate) (delegateSource, error) {
	src := delegateSource{ref: d.Ref, path: cleanSubpath(d.Path)}
	if err := resolver.CheckFetchedSource(d.GitSource, parent.Dir); err != nil {
		return src, err
	}
	switch {
	case d.Git != "" && strings.HasPrefix(d.Git, "."):
		if harnessHasRemoteSource(parent) && cleanSubpath(d.Git) == "" {
			pr := parent.InstalledFrom
			src.git = pr.Source
			src.url = normalizeSourceURL(pr.Source)
			src.path = cleanSubpath(filepath.Join(pr.Path, d.Path))
			return src, nil
		}
		src.local = realDir(filepath.Join(resolver.GitSourceURL(d.Git, parent.Dir), d.Path))
	case d.Git != "" && filepath.IsAbs(d.Git):
		// An absolute path names a local folder, and "ynh install <path>"
		// records one as a local install, so it compares as a folder, not
		// as a remote URL.
		src.local = realDir(filepath.Join(d.Git, d.Path))
	case d.Git != "":
		src.git = d.Git
		src.url = normalizeSourceURL(d.Git)
	case d.Local != "":
		l := d.Local
		if !filepath.IsAbs(l) {
			l = filepath.Join(parent.Dir, l)
		}
		src.local = realDir(filepath.Join(l, d.Path))
	default:
		return src, fmt.Errorf("delegates_to entry names no git URL or local folder")
	}
	return src, nil
}

// installedMatches reports whether the installed harness h was installed
// from src.
func installedMatches(h *harness.Harness, src delegateSource) bool {
	pr := h.InstalledFrom
	if src.local != "" {
		if pr == nil || (pr.SourceType != "local" && pr.SourceType != "source") {
			return false
		}
		return realDir(h.Dir) == src.local
	}
	if pr == nil || (pr.SourceType != "git" && pr.SourceType != "registry") || pr.Source == "" {
		return false
	}
	if normalizeSourceURL(pr.Source) != src.url || cleanSubpath(pr.Path) != src.path {
		return false
	}
	return src.ref == "" || pr.Ref == "" || src.ref == pr.Ref
}

// resolveDelegate finds the installed harness whose source matches the
// delegates_to entry d of parent and checks it carries a current trust grant.
// It installs and trusts nothing: when no install matches, or the match is
// not trusted, the error names the command to run.
func resolveDelegate(parent *harness.Harness, d harness.Delegate, store trustStore) (*resolvedDelegate, error) {
	rd, err := resolveDelegateEntry(parent, d, store)
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", err, parentAcceptHint(parent))
	}
	return rd, nil
}

// parentAcceptHint names the parent and the one command that accepts it with
// its a2a delegates (ynh #1058, S1), so a refusal about a delegate does not
// leave the reader accepting delegates one by one.
func parentAcceptHint(parent *harness.Harness) string {
	id := canonicalIDForHarness(parent)
	if h, err := harness.LoadByID(id); err != nil || !sameDir(h.Dir, parent.Dir) {
		return fmt.Sprintf("  %s runs from a folder: 'ynh run <folder> --trust' accepts its a2a delegates with it.", parent.Name)
	}
	return fmt.Sprintf("  Accept the parent, which accepts all its a2a delegates with it: ynh trust accept %s", id)
}

func resolveDelegateEntry(parent *harness.Harness, d harness.Delegate, store trustStore) (*resolvedDelegate, error) {
	src, err := delegateEntrySource(parent, d)
	if err != nil {
		return nil, fmt.Errorf("delegate of %s: %w", parent.Name, err)
	}
	entries, err := harness.ListAll()
	if err != nil {
		return nil, fmt.Errorf("delegate %s: listing installed harnesses: %w", src, err)
	}
	// Several installs can match one entry (one source installed by git and
	// by registry, or at two refs). The result must not depend on listing
	// order: the trusted match with the smallest id wins, and when none is
	// trusted the smallest id's refusal is the one reported.
	type match struct {
		id string
		h  *harness.Harness
	}
	var matches []match
	for _, e := range entries {
		id := canonicalIDForEntry(e)
		h, lerr := harness.LoadByID(id)
		if lerr != nil || !installedMatches(h, src) {
			continue
		}
		matches = append(matches, match{id, h})
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].id < matches[j].id })
	var refusal error
	for _, m := range matches {
		id, h := m.id, m.h
		adm := decideTrustIn(store, id, h, purposeDelegate, nil)
		if err := adm.err(); err == nil {
			return &resolvedDelegate{ID: id, Harness: h, Profile: d.Profile, Focus: d.Focus, Entry: d}, nil
		} else if len(scriptBlockers(adm.Status.Executables, adm.Status.Hooks, adm.Status.MCPServers)) > 0 {
			// A script the digest could not read in full blocks a delegate as
			// it blocks a run: accepting cannot make it reviewable.
			if refusal == nil {
				refusal = fmt.Errorf("delegate %s of %s is installed as %s: %w", src, parent.Name, id, err)
			}
			continue
		}
		st := adm.Status
		switch st.State {
		case trustUnavailable:
			if refusal == nil {
				refusal = fmt.Errorf("delegate %s of %s is installed as %s but cannot be read in full: %s\n  Run: ynh update %s",
					src, parent.Name, id, strings.Join(st.Problems, "; "), id)
			}
		case trustNewerScheme:
			if refusal == nil {
				refusal = fmt.Errorf("delegate %s of %s is installed as %s but %s", src, parent.Name, id, st.NewerSchemeNote)
			}
		case trustChanged:
			if refusal == nil {
				what := "its commands changed since you accepted them"
				if reasons := st.toolReasons(); len(reasons) > 0 {
					if st.executesDiffers() {
						what += "\n  Also, " + strings.Join(reasons, "\n  Also, ")
					} else {
						what = strings.Join(reasons, "\n  and ")
					}
				}
				refusal = fmt.Errorf("delegate %s of %s is installed as %s but %s\n  Review with 'ynh trust show %s', then run: ynh trust accept %s",
					src, parent.Name, id, what, id, id)
			}
		default:
			if refusal == nil {
				refusal = fmt.Errorf("delegate %s of %s is installed as %s but not trusted\n  Review with 'ynh trust show %s', then run: ynh trust accept %s",
					src, parent.Name, id, id, id)
			}
		}
	}
	if refusal != nil {
		return nil, refusal
	}
	return nil, fmt.Errorf("delegate %s of %s is not installed\n  Run: %s, then ynh trust accept <the installed id>",
		src, parent.Name, installHint(d, src))
}

// installHint is the ynh install command for an entry's source.
func installHint(d harness.Delegate, src delegateSource) string {
	cmd := "ynh install " + src.local
	if src.local == "" {
		cmd = "ynh install " + d.Git
		if strings.HasPrefix(d.Git, ".") {
			cmd = "ynh install " + src.url
		}
		if src.path != "" {
			cmd += " --path " + src.path
		}
		if d.Ref != "" {
			cmd += " --ref " + d.Ref
		}
	}
	return cmd
}

// delegateVendor is the vendor name the delegate h runs on: the vendor
// `ynh run` of it resolves (YNH_VENDOR, the harness's default_vendor, the
// global config), without a backend's redirection.
func delegateVendor(h *harness.Harness) (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", fmt.Errorf("loading config: %w", err)
	}
	spec, err := resolveVendor("", h, cfg)
	if err != nil {
		return "", err
	}
	vs, err := backend.ParseSpec(spec)
	if err != nil {
		return "", err
	}
	return vs.Vendor, nil
}

// delegateModelTiers is the model tier table's harness layer for a delegate's
// own harness: its manifest's model_tiers, nil when it has none.
func delegateModelTiers(h *harness.Harness) modeltier.Table {
	if h == nil {
		return nil
	}
	return h.ModelTiers()
}

// resolveDelegateModel turns a model a delegation was given (the call's, the
// entry's or the delegate's default_model) into the vendor model: a model
// tier word through the user's config, the delegate harness's model_tiers and
// the vendor adapter's row, any other value unchanged. A tier with no cell on
// the vendor is refused with the reason, before anything starts.
func resolveDelegateModel(vendorName, model string, h *harness.Harness) (string, error) {
	r, err := resolveDelegateModelFrom(vendorName, model, h)
	return r.Model, err
}

// resolveDelegateModelFrom is resolveDelegateModel that also reports the tier
// named and the layer of the table that set its cell.
func resolveDelegateModelFrom(vendorName, model string, h *harness.Harness) (modeltier.Resolution, error) {
	if !modeltier.Is(model) {
		return modeltier.Resolution{Model: model}, nil
	}
	cfg, err := config.Load()
	if err != nil {
		return modeltier.Resolution{}, err
	}
	return vendor.ResolveModelFrom(vendorName, model, delegateModelTiers(h), cfg)
}
