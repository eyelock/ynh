package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/eyelock/ynh/internal/modeltier"
)

// Version is the release version, injected by goreleaser via ldflags.
// "dev" when building from a developer checkout.
var Version = "dev"

// CapabilitiesVersion declares the consumer-facing wire-contract version of this
// ynh build. Unlike Version it is a source constant, so developer builds
// (`make install` from any branch) honestly report what the contract supports
// without needing a release tag.
//
// Bump when the JSON shapes consumers decode, the commands they invoke, or
// the manifest fields they rely on change in a way that requires downstream
// code to adapt. Do NOT bump for internal refactors, bug fixes, or additive
// fields older clients can ignore.
//
// Consumers (for example) read this via `ynh version --format json` and gate
// features on it with their own `minimumYNHCapabilities` constant.
const CapabilitiesVersion = "0.15.0"

// features names the capabilities a consumer can gate on without parsing a
// version, reported by `ynh version --format json` and `ynd version --format
// json`. The list is the only place a feature is declared. Keep it sorted.
//
// Names are stable, kebab-case and only ever added: a name that shipped is
// never renamed or removed, and consumers tolerate names they do not know.
// Adding one is additive and does not bump CapabilitiesVersion.
var features = []string{
	"agent-run-fetches-includes",        // a run fetches its git includes at setup (ynf #130)
	"agent-run-harness-path",            // `ynh agent run --harness` takes a path (#564)
	"delegate-graph-flattens",           // delegates_to is flattened: each reachable harness is one agent, the root never its own delegate (#547)
	"image-format-json",                 // `ynh image <name> --format json`: the image build result as JSON (ynh #1025)
	"include-cycles-resolve",            // an include cycle resolves, noted in `ynh info` include_notes, and one source at two versions fails (#547)
	"ps-telemetry-session-id",           // `ynh ps --format json` reports telemetry_session_id, the launch's ynh.session.id (ynh #1361)
	"run-labels",                        // `ynh run` and `ynh agent run` take run labels: config.json, the manifest, YNH_LABELS, --label; `ynh ls --label` (ynw-17g.16)
	"trust-counts-composed-mcp-servers", // `ynh trust` mcp_servers lists servers from includes (source) and delegates (delegate) (#573, ynw-9cc.9)
	"trust-folder-includes",             // `ynh check <folder> --trust` and `ynh trust show <folder>`: a folder's remote includes, reviewed and accepted (ynh #1039)
	"trust-gate",                        // `run`, `agent run`, `check` and `--resume` refuse an unaccepted harness; `install`, `run` and `agent run` take `--trust` (ynh #984)
	"trust-show-image",                  // `ynh trust show --image <ref> [--full]`: an image's trust labels, and what it executes (ynh #1025)
	"workspace-folders",                 // manifest `workspace`, workspace_roots, YNH_WORKSPACE_ROOTS, `ynh run --no-workspace` (#624)
}

// Features returns a copy of the feature names, sorted.
func Features() []string {
	return append([]string(nil), features...)
}

// SchemaVersion declares the on-disk format version of the YNH home
// directory (~/.ynh). Distinct from CapabilitiesVersion: capabilities is
// the wire-contract version (what JSON shapes / commands this binary
// speaks), schema_version is the on-disk format version of the user's
// YNH home that this binary expects.
//
// Bumped when the on-disk layout of installed/, harnesses/, cache/, or
// any associated metadata file changes in a way that requires migration.
//
// Schema 1: name-keyed pointer files, host-stripped namespaces
// (`<org>/<repo>`), no `id` field on disk — `id` is derived on-read.
//
// Future schema 2 (planned in PR-canonical-2/3): id-keyed pointer files
// at `~/.ynh/installed/<host--org--repo--name>.json`, canonical id
// stored explicitly in installed.json, host-prefixed namespaces.
//
// Emitted as a top-level sibling on harness-centric envelopes (ls, info,
// search, fork) so consumers detect format-level capability in the same
// round-trip they use for listing.
const SchemaVersion = 1

const (
	DefaultDirName = ".ynh"
	ConfigFile     = "config.json"
	DefaultVendor  = "claude"
)

// RegistrySource points to a Git repo containing a registry.json.
type RegistrySource struct {
	URL string `json:"url"`
	Ref string `json:"ref,omitempty"`
}

// Source points to a local directory tree containing harnesses.
type Source struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Description string `json:"description,omitempty"`
}

// BackendConnection holds the connection details for redirecting one vendor
// CLI at one local model backend (e.g. Ollama) instead of its default cloud
// API. Keyed two levels deep in Config.Backends — backend name, then vendor
// name — because the connection details (notably base_url's wire format)
// differ per vendor even against the same backend server. The model is
// deliberately not stored here: it's supplied per invocation via the vendor
// spec string (e.g. "-v ollama/claude/qwen3"), not pinned in config.
type BackendConnection struct {
	BaseURL   string            `json:"base_url"`
	AuthToken string            `json:"auth_token,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
}

// BackendDef declares one local model backend: what kind of server it is
// (Type, used to decide how to query it for installed models) and its
// per-vendor connection details.
type BackendDef struct {
	// Type identifies the backend server so ynh knows how to query it for
	// installed models — e.g. "ollama" queries Ollama's native /api/tags.
	// Empty (or unrecognized) means model discovery isn't available; the
	// backend still works for launching, just without live enumeration.
	Type    string                       `json:"type,omitempty"`
	Vendors map[string]BackendConnection `json:"vendors"`
}

type Config struct {
	DefaultVendor string `json:"default_vendor,omitempty"`
	// AllowedRemoteSources is omitzero, not omitempty: an empty list denies
	// every source, so a save must not drop it and so allow them all.
	AllowedRemoteSources []string `json:"allowed_remote_sources,omitzero"`
	// WorkspaceRoots is the operator allow-list for harness workspace folders
	// (docs/workspace.md). "~/" expands. YNH_WORKSPACE_ROOTS replaces it for
	// one run.
	WorkspaceRoots []string              `json:"workspace_roots,omitempty"`
	Registries     []RegistrySource      `json:"registries,omitempty"`
	Sources        []Source              `json:"sources,omitempty"`
	Backends       map[string]BackendDef `json:"backends,omitempty"`
	// ModelTiers is the user's layer of the model tier table: vendor, then
	// tier (fast, balanced or deep), then the vendor model. It wins, cell by
	// cell, over the harness's model_tiers and the vendor adapter's built-in
	// row, because the user pays for the models and knows which their account
	// reaches (docs/delegates-reference.md).
	ModelTiers map[string]map[string]string `json:"model_tiers,omitempty"`
	// TelemetryRelay turns on the telemetry relay for every `ynh agent run`
	// and every `ynh run` (docs/telemetry.md); a Claude Code, Codex, Copilot CLI or OpenCode `ynh run` starts one,
	// interactive sessions included. --telemetry-relay and YNH_TELEMETRY_RELAY come
	// first.
	TelemetryRelay bool `json:"telemetry_relay,omitempty"`
	// TelemetryRelayEndpoint is a standing relay's loopback endpoint, such as
	// "http://127.0.0.1:4318". When set, `ynh run` points the vendor's own
	// telemetry at it and starts no relay of its own. Off by default.
	// --telemetry-relay-endpoint and YNH_TELEMETRY_RELAY_ENDPOINT come first
	// (docs/telemetry.md).
	TelemetryRelayEndpoint string `json:"telemetry_relay_endpoint,omitempty"`
	// Labels are run labels (key to value) every `ynh run` and `ynh agent
	// run` carries, the lowest-precedence source: the harness manifest,
	// YNH_LABELS and --label override them per key (docs/telemetry.md).
	Labels map[string]string `json:"labels,omitempty"`
	// SrtDenyRead adds paths to the ones `ynh agent run --sandbox srt` denies
	// the worker reading, beside ynh's default credential paths
	// (docs/agent.md). "~/" expands to the worker's home.
	SrtDenyRead []string `json:"srt_deny_read,omitempty"`
	// SrtAllowRead removes paths from ynh's default read-deny list, so a
	// worker that must read one (a deploy key, say) can. A path is removed
	// when it equals a default after "~/" expands.
	SrtAllowRead []string `json:"srt_allow_read,omitempty"`
}

// HomeDir returns the ynh home directory.
// Uses YNH_HOME env var if set, otherwise ~/.ynh.
func HomeDir() string {
	if env := os.Getenv("YNH_HOME"); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, DefaultDirName)
}

func HarnessesDir() string {
	return filepath.Join(HomeDir(), "harnesses")
}

// PointersDir is where pointer files for local-fork installs live.
// Each file is <name>.json and points at a user-owned source tree —
// edits to that tree are live to ynh run with no copy step.
//
// Distinct from HarnessesDir(): tree-shaped installs (git/registry) live
// under HarnessesDir(); pointer-shaped installs (local forks) live here.
func PointersDir() string {
	return filepath.Join(HomeDir(), "installed")
}

func CacheDir() string {
	return filepath.Join(HomeDir(), "cache")
}

// MCPEnvDir is the folder holding the secrets file of the run directory
// runDir: <cache>/mcp-env/<hash of runDir's path>. The file lives outside
// runDir because runDir may be a sealed snapshot, so whatever removes a
// runDir must also call RemoveMCPEnv.
func MCPEnvDir(runDir string) string {
	abs := runDir
	if a, err := filepath.Abs(runDir); err == nil {
		abs = a
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(CacheDir(), "mcp-env", hex.EncodeToString(sum[:8]))
}

// RemoveMCPEnv deletes runDir's secrets folder. A missing folder is not an
// error.
func RemoveMCPEnv(runDir string) error {
	return os.RemoveAll(MCPEnvDir(runDir))
}

func BinDir() string {
	return filepath.Join(HomeDir(), "bin")
}

func RunDir() string {
	return filepath.Join(HomeDir(), "run")
}

func ConfigPath() string {
	return filepath.Join(HomeDir(), ConfigFile)
}

// SymlinksPath returns the path to the symlink installation log.
// Kept here alongside the other path accessors so every ynh-resolved path
// has a single, authoritative home.
func SymlinksPath() string {
	return filepath.Join(HomeDir(), "symlinks.json")
}

// EnsureDirs creates the ynh directory structure if it doesn't exist.
func EnsureDirs() error {
	dirs := []string{
		HomeDir(),
		HarnessesDir(),
		PointersDir(),
		CacheDir(),
		BinDir(),
		RunDir(),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating directory %s: %w", dir, err)
		}
	}
	return nil
}

func Load() (*Config, error) {
	cfg := &Config{
		DefaultVendor: DefaultVendor,
	}

	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("reading config: %w", err)
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if err := modeltier.Check(cfg.ModelTiers, "config model_tiers"); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) Save() error {
	if err := os.MkdirAll(HomeDir(), 0o755); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling config: %w", err)
	}

	if err := os.WriteFile(ConfigPath(), data, 0o644); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}
	return nil
}
