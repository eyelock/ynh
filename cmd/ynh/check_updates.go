package main

import (
	"strings"
	"sync"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/registry"
	"github.com/eyelock/ynh/internal/resolver"
)

// updateProbe is the test seam for upstream lookups. Production code routes
// through resolver.LsRemote and a registry walk; tests swap probeGit and
// probeRegistry to avoid network I/O.
type updateProbe struct {
	git      func(gitURL, ref string) (sha string, ok bool)
	registry func(name, source, path string) (version, sha string, ok bool)
}

// fetchRegistries is the registry fetch behind defaultProbe, replaceable in
// tests.
var fetchRegistries = registry.FetchAll

// defaultProbe wires the production probe functions.
//
// git probe: a failed ls-remote returns ok=false so the caller omits the
// _available field — failures degrade to the "unknown" three-state, never
// to an error.
//
// registry probe: walks all configured registries (hitting network via
// resolver.EnsureRepo inside registry.FetchAll, once for the probe's
// lifetime, which is one command) and looks for an entry
// whose Repo+Path match the install. Lookup is best-effort: missing
// registries, lookup misses, and parse failures all collapse to ok=false.
func defaultProbe() updateProbe {
	registries := sync.OnceValues(func() ([]registry.Registry, error) {
		cfg, err := config.Load()
		if err != nil || len(cfg.Registries) == 0 {
			return nil, err
		}
		return fetchRegistries(cfg.Registries)
	})
	return updateProbe{
		git: func(gitURL, ref string) (string, bool) {
			sha, err := resolver.LsRemote(gitURL, ref)
			if err != nil || sha == "" {
				return "", false
			}
			return sha, true
		},
		registry: func(name, source, path string) (string, string, bool) {
			regs, err := registries()
			if err != nil {
				return "", "", false
			}
			for _, reg := range regs {
				for _, entry := range reg.Entries {
					if !registryEntryMatches(entry, name, source, path) {
						continue
					}
					if entry.Version == "" {
						return "", "", false
					}
					return entry.Version, "", true
				}
			}
			return "", "", false
		},
	}
}

// registryEntryMatches identifies the upstream registry entry for an
// installed harness. The install records `source` (the upstream URL) and
// `path` (subdir within the repo); the registry entry's `Repo` and `Path`
// must match. Name fallback handles older installs without a recorded
// source.
func registryEntryMatches(entry registry.Entry, name, source, path string) bool {
	if source != "" {
		entrySource := strings.TrimSuffix(entry.Repo, ".git")
		installSource := strings.TrimSuffix(source, ".git")
		if entrySource == installSource && entry.Path == path {
			return true
		}
	}
	return entry.Name == name && source == ""
}

// oncePerRemote wraps a git probe so each distinct remote and ref is asked
// once, a failure included, with at most limit probes running at a time.
// Callers that share a question wait for its answer without using up the
// limit.
func oncePerRemote(probe func(gitURL, ref string) (string, bool), limit int) func(gitURL, ref string) (string, bool) {
	type question struct{ url, ref string }
	sem := make(chan struct{}, limit)
	var mu sync.Mutex // guards asked
	asked := map[question]func() (string, bool){}

	return func(gitURL, ref string) (string, bool) {
		// Two spellings of one remote are one question.
		q := question{url: resolver.NormalizeGitURL(gitURL), ref: ref}
		mu.Lock()
		answer, ok := asked[q]
		if !ok {
			answer = sync.OnceValues(func() (string, bool) {
				sem <- struct{}{}
				defer func() { <-sem }()
				return probe(gitURL, ref)
			})
			asked[q] = answer
		}
		mu.Unlock()
		return answer()
	}
}

// fillUpdates populates version_available / ref_available across one or
// more harness entries by running probes concurrently. Entries that share a
// remote and ref share one git probe, and bounded fan-out keeps a 50-include
// harness from spawning 50 simultaneous ls-remotes.
//
// Per-probe failure is silent — the corresponding _available field stays
// omitted ("unknown" state). The command itself never errors on probe
// failure; --check-updates is best-effort by contract.
func fillUpdates(entries []listEntry, probe updateProbe) {
	const concurrency = 8

	type job struct {
		harnessIdx int
		includeIdx int // -1 means harness-level
	}

	var jobs []job
	for hi, e := range entries {
		if shouldProbeHarness(e) {
			jobs = append(jobs, job{harnessIdx: hi, includeIdx: -1})
		}
		for ii, inc := range e.Includes {
			if inc.Git != "" {
				jobs = append(jobs, job{harnessIdx: hi, includeIdx: ii})
			}
		}
	}

	probe.git = oncePerRemote(probe.git, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex // guards entries during write-back

	for _, j := range jobs {
		wg.Add(1)
		go func(j job) {
			defer wg.Done()

			if j.includeIdx == -1 {
				probeHarness(&entries[j.harnessIdx], probe, &mu)
				return
			}
			probeInclude(&entries[j.harnessIdx], j.includeIdx, probe, &mu)
		}(j)
	}
	wg.Wait()
}

// shouldProbeHarness reports whether the harness has enough provenance to
// look up upstream. Pure local installs (no installed_from, or only a
// filesystem source) cannot be probed.
func shouldProbeHarness(e listEntry) bool {
	if e.InstalledFrom == nil {
		return false
	}
	switch e.InstalledFrom.SourceType {
	case "registry", "git":
		return e.InstalledFrom.Source != ""
	}
	return false
}

func probeHarness(entry *listEntry, probe updateProbe, mu *sync.Mutex) {
	prov := entry.InstalledFrom
	switch prov.SourceType {
	case "registry":
		// Registry harnesses get two signals (Option C):
		//   version_available / ref_available — from the registry entry's
		//     marketplace.json (maintainer-controlled, may be stale)
		//   sha_available — live ls-remote against the underlying git source
		// They answer different questions ("has the registry entry moved?"
		// vs "has the source moved since I installed?"). Consumers may want
		// both. Exception: when sha_available matches ref_installed (no
		// drift), version_available is clamped to version_installed below —
		// a stale marketplace.json version string must never contradict a
		// live signal that says nothing changed.
		if version, sha, ok := probe.registry(entry.Name, prov.Source, prov.Path); ok {
			mu.Lock()
			if version != "" {
				entry.VersionAvailable = version
			}
			if sha != "" {
				entry.RefAvailable = sha
			}
			mu.Unlock()
		}
		if prov.Source != "" {
			if sha, ok := probe.git(prov.Source, prov.Ref); ok {
				mu.Lock()
				entry.SHAAvailable = sha
				// The live SHA probe shows no drift since install — the
				// source hasn't moved. A version_available that disagrees
				// with version_installed here reflects a stale/unvalidated
				// marketplace.json version string, not a real available
				// update; clamp it so consumers don't offer an update (or
				// worse, a downgrade) for a harness already at the
				// upstream HEAD it was installed from.
				if sha != "" && sha == entry.RefInstalled {
					entry.VersionAvailable = entry.VersionInstalled
				}
				mu.Unlock()
			}
		}
	case "git":
		// A git-installed harness was tracked at a specific ref; "available"
		// is the current SHA of the same ref upstream. Prefer the recorded
		// install ref so probe targets the same branch ynh update tracks.
		// Pre-migration installs lack prov.Ref — fall back to RefInstalled
		// (the legacy field that may hold the manifest ref). SHAAvailable
		// mirrors RefAvailable for git source — they differ only for registry.
		ref := prov.Ref
		if ref == "" {
			ref = entry.RefInstalled
		}
		if harness.IsPinnedRef(ref) {
			// Pinned to a SHA — probe HEAD instead of re-resolving the SHA.
			ref = ""
		}
		sha, ok := probe.git(prov.Source, ref)
		if !ok {
			return
		}
		mu.Lock()
		entry.RefAvailable = sha
		entry.SHAAvailable = sha
		mu.Unlock()
	}
}

func probeInclude(entry *listEntry, idx int, probe updateProbe, mu *sync.Mutex) {
	inc := entry.Includes[idx]
	// IsPinned reflects the manifest pin (a SHA-shaped ref). For pinned
	// entries we probe HEAD instead — there's no point re-resolving the
	// pinned SHA. For floating-ref entries we probe the manifest ref
	// (branch/tag), not RefInstalled (which is now the resolved SHA at
	// install time, not a fetchable ref).
	ref := ""
	if !inc.IsPinned {
		ref = inc.Ref
	}
	// entry.Path is the harness directory, which a relative source names.
	sha, ok := probe.git(resolver.GitSourceURL(inc.Git, entry.Path), ref)
	if !ok {
		return
	}
	mu.Lock()
	entry.Includes[idx].RefAvailable = sha
	mu.Unlock()
}
