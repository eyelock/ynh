package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/registry"
	"github.com/eyelock/ynh/internal/resolver"
)

// fakeProbe stubs both git and registry lookups for fillUpdates tests.
// gitResults maps "url|ref" → (sha, ok).
// registryResults maps "name|source|path" → (version, sha, ok).
type fakeProbe struct {
	gitResults map[string]struct {
		sha string
		ok  bool
	}
	registryResults map[string]struct {
		version, sha string
		ok           bool
	}
	gitCalls, regCalls atomic.Int64
}

func (f *fakeProbe) probe() updateProbe {
	return updateProbe{
		git: func(url, ref string) (string, bool) {
			f.gitCalls.Add(1)
			r, ok := f.gitResults[url+"|"+ref]
			if !ok {
				return "", false
			}
			return r.sha, r.ok
		},
		registry: func(name, source, path string) (string, string, bool) {
			f.regCalls.Add(1)
			r, ok := f.registryResults[name+"|"+source+"|"+path]
			if !ok {
				return "", "", false
			}
			return r.version, r.sha, r.ok
		},
	}
}

func TestFillUpdates_GitIncludeFloatingRef(t *testing.T) {
	// Floating-ref include: manifest declares Ref="main", install resolves
	// it to a SHA recorded as RefInstalled. Probe should target "main" upstream.
	entries := []listEntry{{
		Name: "demo",
		Includes: []listInclude{
			{Git: "github.com/example/repo", Ref: "main", RefInstalled: "oldsha", IsPinned: false},
		},
	}}

	fp := &fakeProbe{
		gitResults: map[string]struct {
			sha string
			ok  bool
		}{
			"github.com/example/repo|main": {sha: "newsha123", ok: true},
		},
	}
	fillUpdates(entries, fp.probe())

	if entries[0].Includes[0].RefAvailable != "newsha123" {
		t.Errorf("ref_available = %q, want newsha123", entries[0].Includes[0].RefAvailable)
	}
}

func TestFillUpdates_GitIncludePinnedProbesHEAD(t *testing.T) {
	// Pinned-to-SHA includes probe HEAD (empty ref) instead of re-resolving
	// the SHA. Otherwise a pinned include can never appear behind upstream.
	entries := []listEntry{{
		Name: "demo",
		Includes: []listInclude{
			{
				Git:          "github.com/example/repo",
				Ref:          "abc1234567890abcdef1234567890abcdef12345",
				RefInstalled: "abc1234567890abcdef1234567890abcdef12345",
				IsPinned:     true,
			},
		},
	}}

	fp := &fakeProbe{
		gitResults: map[string]struct {
			sha string
			ok  bool
		}{
			"github.com/example/repo|": {sha: "headsha", ok: true},
		},
	}
	fillUpdates(entries, fp.probe())

	if entries[0].Includes[0].RefAvailable != "headsha" {
		t.Errorf("ref_available = %q, want headsha (probed via empty ref)", entries[0].Includes[0].RefAvailable)
	}
}

func TestFillUpdates_ProbeFailureStaysOmitted(t *testing.T) {
	// A failed probe leaves _available unset — the contractually-correct
	// "unknown" three-state. The command must never error on probe failure.
	entries := []listEntry{{
		Name: "demo",
		Includes: []listInclude{
			{Git: "github.com/example/repo", Ref: "main", RefInstalled: "oldsha", IsPinned: false},
		},
	}}

	fp := &fakeProbe{
		gitResults: map[string]struct {
			sha string
			ok  bool
		}{
			"github.com/example/repo|main": {sha: "", ok: false},
		},
	}
	fillUpdates(entries, fp.probe())

	if entries[0].Includes[0].RefAvailable != "" {
		t.Errorf("expected ref_available omitted on probe failure, got %q", entries[0].Includes[0].RefAvailable)
	}
}

func TestFillUpdates_RegistryHarnessVersion(t *testing.T) {
	entries := []listEntry{{
		Name:         "demo",
		RefInstalled: "v0.1.0",
		InstalledFrom: &listInstalledFrom{
			SourceType: "registry",
			Source:     "github.com/example/registry-harness",
			Path:       "",
		},
	}}

	fp := &fakeProbe{
		registryResults: map[string]struct {
			version, sha string
			ok           bool
		}{
			"demo|github.com/example/registry-harness|": {version: "0.2.0", ok: true},
		},
	}
	fillUpdates(entries, fp.probe())

	if entries[0].VersionAvailable != "0.2.0" {
		t.Errorf("version_available = %q, want 0.2.0", entries[0].VersionAvailable)
	}
}

func TestFillUpdates_LocalHarnessNotProbed(t *testing.T) {
	// Pure local installs (no installed_from) yield no probes — there is no
	// upstream to query.
	entries := []listEntry{{Name: "local"}}

	fp := &fakeProbe{}
	fillUpdates(entries, fp.probe())

	if fp.gitCalls.Load() != 0 || fp.regCalls.Load() != 0 {
		t.Errorf("expected zero probes for local-only harness, got git=%d reg=%d",
			fp.gitCalls.Load(), fp.regCalls.Load())
	}
}

func TestFillUpdates_RegistryHarness_LiveSHAProbe(t *testing.T) {
	// Registry harnesses get both signals: marketplace.json's recorded SHA
	// (RefAvailable) AND a live ls-remote against the underlying git source
	// using the recorded install ref (SHAAvailable). The two differ when
	// marketplace.json is stale — the canonical motivating case for this
	// dual-signal contract.
	entries := []listEntry{{
		Name: "demo",
		InstalledFrom: &listInstalledFrom{
			SourceType:   "registry",
			Source:       "github.com/example/registry-harness",
			Ref:          "main",
			Path:         "harnesses/demo",
			RegistryName: "demo-registry",
		},
	}}

	fp := &fakeProbe{
		gitResults: map[string]struct {
			sha string
			ok  bool
		}{
			"github.com/example/registry-harness|main": {sha: "live-sha", ok: true},
		},
		registryResults: map[string]struct {
			version string
			sha     string
			ok      bool
		}{
			"demo|github.com/example/registry-harness|harnesses/demo": {
				version: "0.2.0", sha: "stale-marketplace-sha", ok: true,
			},
		},
	}
	fillUpdates(entries, fp.probe())

	if entries[0].VersionAvailable != "0.2.0" {
		t.Errorf("version_available = %q, want 0.2.0", entries[0].VersionAvailable)
	}
	if entries[0].RefAvailable != "stale-marketplace-sha" {
		t.Errorf("ref_available = %q, want stale-marketplace-sha", entries[0].RefAvailable)
	}
	if entries[0].SHAAvailable != "live-sha" {
		t.Errorf("sha_available = %q, want live-sha", entries[0].SHAAvailable)
	}
}

func TestFillUpdates_RegistryHarness_NoDriftClampsStaleVersion(t *testing.T) {
	// Issue #177: marketplace.json's version string can trail what's
	// actually installed (e.g. the maintainer bumped the SHA/ref without
	// bumping version). When the live SHA probe shows ref_installed ==
	// sha_available — no drift since install — version_available must not
	// report a stale/lower version implying an update (or downgrade) is
	// available.
	entries := []listEntry{{
		Name:             "demo",
		VersionInstalled: "0.2.0",
		RefInstalled:     "0ffa9a4a504d89173ee8a9f66d027d293b768519",
		InstalledFrom: &listInstalledFrom{
			SourceType: "registry",
			Source:     "github.com/example/registry-harness",
			Ref:        "develop",
			Path:       "harnesses/demo",
		},
	}}

	fp := &fakeProbe{
		gitResults: map[string]struct {
			sha string
			ok  bool
		}{
			"github.com/example/registry-harness|develop": {sha: "0ffa9a4a504d89173ee8a9f66d027d293b768519", ok: true},
		},
		registryResults: map[string]struct {
			version string
			sha     string
			ok      bool
		}{
			"demo|github.com/example/registry-harness|harnesses/demo": {version: "0.1.0", ok: true},
		},
	}
	fillUpdates(entries, fp.probe())

	if entries[0].VersionAvailable != "0.2.0" {
		t.Errorf("version_available = %q, want 0.2.0 (clamped to version_installed, no drift)", entries[0].VersionAvailable)
	}
	if entries[0].SHAAvailable != "0ffa9a4a504d89173ee8a9f66d027d293b768519" {
		t.Errorf("sha_available = %q, want 0ffa9a4a504d89173ee8a9f66d027d293b768519", entries[0].SHAAvailable)
	}
}

func TestFillUpdates_GitHarness_PrefersRecordedRef(t *testing.T) {
	// Git harness with a recorded install ref — probe targets THAT ref, not
	// the upstream HEAD. Catches the regression that motivated this fix:
	// installs from a non-default branch that drift away from the new default.
	entries := []listEntry{{
		Name: "demo",
		InstalledFrom: &listInstalledFrom{
			SourceType: "git",
			Source:     "github.com/example/harness-repo",
			Ref:        "main",
		},
		RefInstalled: "old-main-sha",
	}}

	fp := &fakeProbe{
		gitResults: map[string]struct {
			sha string
			ok  bool
		}{
			"github.com/example/harness-repo|main": {sha: "main-tip", ok: true},
			"github.com/example/harness-repo|":     {sha: "head-of-default", ok: true},
		},
	}
	fillUpdates(entries, fp.probe())

	if entries[0].SHAAvailable != "main-tip" {
		t.Errorf("sha_available = %q, want main-tip (probed via recorded ref)", entries[0].SHAAvailable)
	}
	if entries[0].RefAvailable != "main-tip" {
		t.Errorf("ref_available = %q, want main-tip (mirrors sha for git source)", entries[0].RefAvailable)
	}
}

func TestFillUpdates_GitHarnessProbesSource(t *testing.T) {
	entries := []listEntry{{
		Name:         "demo",
		RefInstalled: "v1.0",
		InstalledFrom: &listInstalledFrom{
			SourceType: "git",
			Source:     "github.com/example/harness-repo",
		},
	}}

	fp := &fakeProbe{
		gitResults: map[string]struct {
			sha string
			ok  bool
		}{
			"github.com/example/harness-repo|v1.0": {sha: "headsha", ok: true},
		},
	}
	fillUpdates(entries, fp.probe())

	if entries[0].RefAvailable != "headsha" {
		t.Errorf("harness ref_available = %q, want headsha", entries[0].RefAvailable)
	}
}

func TestCmdListCheckUpdatesEndToEnd(t *testing.T) {
	// Full path through cmdListTo with --check-updates: stub the git ls-remote
	// shellout so the test is hermetic, then confirm version_available /
	// ref_available appear in the JSON.
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	hj := `{
		"name": "demo",
		"version": "0.1.0",
		"default_vendor": "claude",
		"includes": [
			{"git": "github.com/example/repo", "ref": "main"}
		]
	}`
	dir := filepath.Join(home, "harnesses", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writePluginJSONFile(dir, []byte(hj)); err != nil {
		t.Fatal(err)
	}

	// Stub the network primitive — cmdListTo → defaultProbe() routes
	// through resolver.LsRemoteFunc. Force failure so the test is hermetic
	// (no real network call to github.com/example/repo).
	originalLsRemote := resolver.LsRemoteFunc
	resolver.LsRemoteFunc = func(string, string) (string, error) {
		return "", fmt.Errorf("stubbed: probe failure")
	}
	t.Cleanup(func() { resolver.LsRemoteFunc = originalLsRemote })

	var stdout bytes.Buffer
	if err := cmdListTo([]string{"--format", "json", "--check-updates"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdListTo: %v", err)
	}

	var env listEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}
	if len(env.Harnesses) != 1 {
		t.Fatalf("expected 1 harness, got %d", len(env.Harnesses))
	}
	// Stubbed probe fails ⇒ _available fields stay omitted. The assertion is
	// that the command emits the envelope cleanly and does not error on
	// probe failure — the contractually-correct "unknown" three-state.
	if strings.Contains(stdout.String(), `"version_available"`) {
		t.Errorf("version_available should be omitted when probe fails; got: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), `"ref_available"`) {
		t.Errorf("ref_available should be omitted when probe fails; got: %s", stdout.String())
	}
}

func TestCmdListCheckUpdatesEndToEndSuccess(t *testing.T) {
	// Same harness, stubbed probe succeeds — confirms the success path
	// surfaces ref_available on the include.
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	hj := `{
		"name": "demo",
		"version": "0.1.0",
		"default_vendor": "claude",
		"includes": [
			{"git": "github.com/example/repo", "ref": "main"}
		]
	}`
	dir := filepath.Join(home, "harnesses", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writePluginJSONFile(dir, []byte(hj)); err != nil {
		t.Fatal(err)
	}

	originalLsRemote := resolver.LsRemoteFunc
	resolver.LsRemoteFunc = func(string, string) (string, error) {
		return "deadbeef0123456789abcdef0123456789abcdef", nil
	}
	t.Cleanup(func() { resolver.LsRemoteFunc = originalLsRemote })

	var stdout bytes.Buffer
	if err := cmdListTo([]string{"--format", "json", "--check-updates"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdListTo: %v", err)
	}

	var env listEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(env.Harnesses) != 1 || len(env.Harnesses[0].Includes) != 1 {
		t.Fatalf("unexpected envelope shape: %+v", env)
	}
	if got := env.Harnesses[0].Includes[0].RefAvailable; got != "deadbeef0123456789abcdef0123456789abcdef" {
		t.Errorf("ref_available = %q, want deadbeef…", got)
	}
}

func TestFillUpdatesAsksEachRemoteAndRefOnce(t *testing.T) {
	const sha = "deadbeef0123456789abcdef0123456789abcdef"
	var mu sync.Mutex
	calls := map[string]int{}
	var running, peak atomic.Int64
	probe := updateProbe{
		git: func(url, ref string) (string, bool) {
			n := running.Add(1)
			defer running.Add(-1)
			for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
			}
			time.Sleep(5 * time.Millisecond)
			mu.Lock()
			calls[resolver.NormalizeGitURL(url)+"|"+ref]++
			mu.Unlock()
			if strings.Contains(url, "gone") {
				return "", false
			}
			return sha, true
		},
		registry: func(string, string, string) (string, string, bool) { return "", "", false },
	}

	// Twelve harnesses share a source, spelled two ways, a failing include
	// and a floating include; each also has an include of its own.
	var entries []listEntry
	for i := range 12 {
		source := "github.com/example/shared"
		if i%2 == 1 {
			source = "git@github.com:example/shared.git"
		}
		entries = append(entries, listEntry{
			InstalledFrom: &listInstalledFrom{SourceType: "git", Source: source, Ref: "main"},
			Includes: []listInclude{
				{Git: "github.com/example/shared", Ref: "main"},
				{Git: "github.com/example/shared", Ref: "v1"},
				{Git: "github.com/example/gone"},
				{Git: fmt.Sprintf("github.com/example/own%d", i)},
			},
		})
	}
	fillUpdates(entries, probe)

	if len(calls) != 15 {
		t.Errorf("distinct questions = %d, want 15: %v", len(calls), calls)
	}
	for q, n := range calls {
		if n != 1 {
			t.Errorf("%s asked %d times, want 1", q, n)
		}
	}
	if p := peak.Load(); p > 8 {
		t.Errorf("peak concurrent probes = %d, want at most 8", p)
	}
	for i, e := range entries {
		if e.RefAvailable != sha {
			t.Errorf("harness %d ref_available = %q", i, e.RefAvailable)
		}
		for ii, want := range []string{sha, sha, "", sha} {
			if got := e.Includes[ii].RefAvailable; got != want {
				t.Errorf("harness %d include %d ref_available = %q, want %q", i, ii, got, want)
			}
		}
	}
}

func TestDefaultProbeFetchesRegistriesOnce(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	if err := os.WriteFile(filepath.Join(home, "config.json"),
		[]byte(`{"registries":[{"url":"github.com/example/registry"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var fetches atomic.Int64
	original := fetchRegistries
	fetchRegistries = func([]config.RegistrySource) ([]registry.Registry, error) {
		fetches.Add(1)
		return []registry.Registry{{Entries: []registry.Entry{{Name: "a", Version: "2.0.0"}}}}, nil
	}
	t.Cleanup(func() { fetchRegistries = original })

	probe := defaultProbe()
	for range 3 {
		if v, _, ok := probe.registry("a", "", ""); !ok || v != "2.0.0" {
			t.Fatalf("registry probe = %q, %v", v, ok)
		}
	}
	if n := fetches.Load(); n != 1 {
		t.Errorf("registry fetches = %d, want 1", n)
	}
}
