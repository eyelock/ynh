package vendor

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/modeltier"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/warn"
)

// ErrUnknownVendor is returned when a vendor name is not registered.
var ErrUnknownVendor = errors.New("unknown vendor")

// ErrInitialPromptNotSupported is returned by LaunchWithInitialPrompt on
// vendors whose CLI has no mechanism to pass an initial message into an
// interactive session.
var ErrInitialPromptNotSupported = errors.New("vendor does not support interactive sessions with an initial prompt")

// ErrResumeNotSupported is returned by LaunchResume on vendors whose CLI has
// no mechanism to continue a previous interactive session.
var ErrResumeNotSupported = errors.New("vendor does not support resuming sessions")

// ErrResumePromptNotSupported is returned by LaunchResume when a prompt was
// supplied but the vendor's CLI has no documented way to send one to a resumed
// session in the requested mode. Callers surface it as a refusal naming the
// vendor; the prompt is never dropped silently.
var ErrResumePromptNotSupported = errors.New("vendor cannot resume a session with a prompt")

// ErrNoResumableSession is returned by ResolveLastSession when the vendor's
// session store was readable but holds nothing for the given directory.
// Callers treat this as "launch cold", not as a failure: there is genuinely no
// prior session, so the vendor's continue-last form would find nothing either
// (or worse, for Copilot, would resume some other directory's session).
var ErrNoResumableSession = errors.New("no resumable session found")

// ErrSessionLookupUnavailable is returned by ResolveLastSession on a vendor
// that cannot identify a session id locally at all. Today that is OpenCode,
// whose store is SQLite, which ynh will not take a driver for. Codex
// (rollout-*.jsonl) and Cursor (chats meta.json) read their stores and do not
// return it; `ynh run --resume` on them looks the session up in the harness's
// snapshots and refuses when none is found (resolveSnapshotSession).
//
// Distinct from ErrNoResumableSession because it says nothing about whether a
// session exists: such a vendor can still resume via its continue-last form,
// so callers resume with an empty id rather than launching cold.
var ErrSessionLookupUnavailable = errors.New("vendor cannot resolve session ids locally")

// LaunchPreparer is an optional capability for vendors that write files into
// the run dir to start (OpenCode's composed AGENTS.md and the output of its
// on_session_start hooks). `ynh run` calls PrepareLaunch on the staged tree
// before the snapshot is sealed, so those files are part of the snapshot's hash
// and a Launch* method only reads the run dir: a snapshot is never written to
// once a session may be running on it (ynh #765).
type LaunchPreparer interface {
	PrepareLaunch(runDir string) error
}

// MCPToolApprover is an optional capability for vendors that refuse an MCP
// tool call on a one-shot run or an agent worker turn until the tool is approved (Codex: "MCP tool
// call requires approval, but approval policy is never"). ApproveMCPTools
// returns the vendor arguments that approve the tools of the MCP servers the
// run directory declares, leaving alone anything callerArgs or the user's own
// config already settles. Copilot needs no such capability: ynh adds
// --allow-all-tools there.
type MCPToolApprover interface {
	ApproveMCPTools(runDir string, callerArgs []string, w io.Writer) []string
}

// SessionBinder is an optional capability for vendors whose CLI accepts a
// caller-chosen id for a new session and whose session store ynh can read.
// `ynh run --session-name` uses it to bind `--resume` to one named session
// instead of the newest in the directory (#601). Only Claude implements it;
// every other vendor keeps the continue-newest behaviour, so none needs a
// stub. Check with a type assertion.
type SessionBinder interface {
	// SessionExists reports whether the vendor's store holds sessionID for cwd.
	SessionExists(cwd, sessionID string) bool

	// LaunchWithSessionID starts a new session with the given id, which the
	// caller has already recorded. prompt and interactive mean what they do for
	// LaunchResume: an empty prompt is interactive, a prompt with interactive
	// false is a one-shot run.
	LaunchWithSessionID(configPath, sessionID, prompt string, interactive bool, extraArgs []string) error
}

// SessionPluginNamer is an optional capability for vendors that load the run
// directory's vendor folder as a plugin and name it from a manifest inside
// that folder. Claude does: `--plugin-dir <run>/.claude`, and a plugin with no
// manifest of its own is named after its directory (".claude"), which turned
// every MCP tool into plugin:.claude:<server>. Check with a type assertion.
type SessionPluginNamer interface {
	// GenerateSessionPluginManifest returns the manifest, keyed by its path
	// relative to runDir, that gives the loaded plugin the harness's name.
	GenerateSessionPluginManifest(hj *plugin.HarnessJSON, runDir string) (map[string][]byte, error)
}

// SymlinkEntry records a single symlink created during Install.
type SymlinkEntry struct {
	Target string `json:"target"` // Where the symlink points (staging dir)
	Link   string `json:"link"`   // Where the symlink lives (project dir)
}

// Adapter knows how to lay out config files and launch a session for a specific vendor.
type Adapter interface {
	// Name returns the vendor identifier (e.g. "claude", "codex", "cursor").
	Name() string

	// DisplayName returns the human-friendly name (e.g. "Claude Code", "OpenAI Codex").
	DisplayName() string

	// CLIName returns the CLI binary name (e.g. "claude", "codex", "agent").
	//
	// It is the only place a vendor's binary is spelled. Everything that
	// finds or runs a vendor CLI asks the adapter: the launchers here, the
	// `ynh agent run` workers (internal/agent), `ynh vendors`, and ynd's
	// compress and inspect. When those kept their own copies, the agent
	// worker drifted to "cursor", the Cursor editor's launcher, while the
	// adapter ran "agent", Cursor's CLI (#524).
	CLIName() string

	// ConfigDir returns the vendor's config directory name (e.g. ".claude").
	ConfigDir() string

	// ModelTiers is the adapter's built-in row of the model tier table: the
	// vendor model each of "fast", "balanced" and "deep" stands for on this
	// vendor, the lowest of the table's three layers (the harness manifest's
	// model_tiers and the user's config model_tiers win over it, cell by cell:
	// internal/modeltier). Each adapter owns its row, and there is no central
	// table. A row may leave a tier out when the vendor has no model that
	// fits it, and a vendor with no row returns nil; a model tier word with no
	// cell is refused with a reason unless a higher layer sets it. Aliases, never
	// dated ids. docs/delegates-reference.md lists every row, and a test holds
	// the two in step.
	ModelTiers() map[string]string

	// ArtifactDirs maps artifact types to their directory names within the config dir.
	ArtifactDirs() map[string]string

	// InstructionsFile returns the filename for project-level instructions
	// (e.g. "CLAUDE.md", "AGENTS.md", ".cursorrules"). The file is placed at
	// the project root, not inside the config directory.
	InstructionsFile() string

	// NeedsSymlinks returns true if this vendor requires symlink installation
	// into the project directory (Cursor, Codex). False for vendors that use
	// native plugin loading (Claude).
	NeedsSymlinks() bool

	// Install creates the necessary integration between the assembled config
	// directory and the target project. For symlink vendors, this creates
	// symlinks from the project's vendor config dir to the staging dir.
	// For Claude, this is a no-op.
	Install(stagingDir string, projectDir string) ([]SymlinkEntry, error)

	// Clean removes any integration artifacts created by Install.
	// Only removes symlinks that were created by ynh (verified via entries).
	Clean(entries []SymlinkEntry) error

	// LaunchInteractive starts an interactive session with the vendor CLI.
	// configPath is the assembled config directory.
	// extraArgs are passed through verbatim to the vendor CLI.
	LaunchInteractive(configPath string, extraArgs []string) error

	// LaunchNonInteractive runs a one-shot prompt.
	// extraArgs are passed through verbatim to the vendor CLI.
	LaunchNonInteractive(configPath string, prompt string, extraArgs []string) error

	// LaunchWithInitialPrompt starts an interactive session with the prompt
	// pre-populated as the first user message. Unlike LaunchNonInteractive,
	// the session continues after the LLM responds. Vendors that cannot
	// support this return ErrInitialPromptNotSupported.
	LaunchWithInitialPrompt(configPath string, prompt string, extraArgs []string) error

	// SupportsResume reports whether this vendor's CLI can continue a previous
	// interactive session at all. Drives `supports_resume` in
	// `ynh vendors --format json`.
	//
	// Note this is true for every current vendor, so it says nothing about
	// whether a *specific* session can be pinned — that additionally requires a
	// readable local session store, which only Claude and Copilot have.
	SupportsResume() bool

	// ResolveLastSession returns the id of the most recent session the vendor
	// recorded for cwd. It returns ErrNoResumableSession when the store was
	// readable but empty for cwd, and ErrSessionLookupUnavailable when this
	// vendor cannot resolve ids locally at all — the two lead callers to
	// different fallbacks, so keep them distinct.
	// notBefore, when non-zero, ignores sessions last touched before it.
	//
	// Implementations read the vendor's own on-disk session store. They must
	// never parse terminal output: the resume banner a CLI prints on exit is
	// undocumented UI that changes without notice, and the same identifier is
	// already on disk.
	ResolveLastSession(cwd string, notBefore time.Time) (string, error)

	// LaunchResume starts an interactive session continuing sessionID. An empty
	// sessionID means "whatever the vendor considers most recent".
	//
	// Implementations MUST NOT emit a bare resume flag. On every current vendor
	// a bare --resume opens an interactive session *picker* rather than
	// resuming the latest, which would hang an unattended relaunch waiting for
	// a keypress. Emit an explicit id, or the vendor's continue-last form
	// (claude --continue, opencode -c) — never neither. `ynh run --resume`
	// does not use codex resume --last or cursor --continue: it resolves an id
	// from the harness's snapshots (or, for a Codex run in the project, from
	// the harness's marker line in that folder's sessions) and refuses when it
	// finds none.
	//
	// prompt, when non-empty, is delivered to the resumed session. With
	// interactive true the session stays open after the prompt is answered
	// (the prompt is the first message sent into it); with interactive false
	// it is a one-shot run, mirroring LaunchNonInteractive. A vendor with no
	// documented way to do the requested combination returns
	// ErrResumePromptNotSupported before launching anything. An empty prompt
	// always resumes interactively and ignores interactive.
	LaunchResume(configPath string, sessionID string, prompt string, interactive bool, extraArgs []string) error

	// IsolateMCP returns the extra launch arguments that restrict the vendor
	// CLI to the MCP servers the harness composes (the assembled config in
	// configPath), and a warning when the vendor cannot do that
	// fully. Either may be empty. The arguments are safe to append after a
	// positional prompt. It never fails a run: a vendor that cannot isolate
	// says so in the warning and the run goes ahead.
	IsolateMCP(configPath string) (args []string, warnings []warn.Warning)

	// GenerateSystemPrompt produces vendor-native instruction files from the
	// harness instructions content. Returns a map of relative file paths to
	// file contents. Always includes AGENTS.md (cross-vendor); vendors add
	// their own files as needed (e.g. CLAUDE.md, .cursorrules).
	GenerateSystemPrompt(content []byte) map[string][]byte

	// ApplyRuntimeInstructions injects per-invocation context into the vendor's
	// instructions pipeline. For CLI-flag vendors (Claude, Codex) it returns
	// extra args to append to the launch call; for file-based vendors (Cursor)
	// it writes directly to the run dir and returns nil args.
	// text is guaranteed non-empty by the caller.
	ApplyRuntimeInstructions(runDir, text string) ([]string, error)

	// GenerateHookConfig translates canonical hook declarations to vendor-native
	// hook configuration files. Returns a map of relative file paths to file contents.
	// Returns nil if hooks is nil or empty.
	GenerateHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error)

	// GenerateMCPConfig translates MCP server declarations to vendor-native
	// MCP configuration files for the assembled session layout (`ynh run`,
	// `ynd preview`, the agent loop). Returns a map of relative file paths to
	// file contents. Returns nil if servers is nil or empty. A vendor whose
	// plugin reads a different path also implements GeneratePluginMCPConfig,
	// which the exporter prefers (see exporter.PluginMCPGenerator).
	GenerateMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error)

	// GeneratePluginManifest produces vendor-native plugin manifest files
	// (e.g. .claude-plugin/plugin.json). Returns a map of relative file paths
	// to file contents. The outputDir is needed by some vendors to detect
	// existing content (e.g. Codex checks for skills/ and .mcp.json), never to
	// guess the layout. A vendor whose run-dir layout differs from its export
	// layout (Copilot) writes the run-dir manifest here and also implements
	// GenerateExportPluginManifest, which the exporter prefers (see
	// exporter.ExportManifestGenerator). Returns nil if the vendor has no
	// manifest format.
	GeneratePluginManifest(hj *plugin.HarnessJSON, outputDir string) (map[string][]byte, error)

	// PluginManifestDir returns the directory GeneratePluginManifest writes
	// plugin.json into (e.g. ".claude-plugin", ".codex-plugin"). A vendor
	// whose run-dir layout nests its plugin under ConfigDir (Copilot) writes
	// it at ConfigDir()/PluginManifestDir() there, and at PluginManifestDir()
	// in an export. Not the marketplace index
	// directory: Codex keeps its index at .agents/plugins, apart from its
	// manifest. Returns empty string if the vendor has no manifest format.
	PluginManifestDir() string

	// ExportArtifactDirs returns the artifact directory mapping for export.
	// Some vendors support a subset of artifact types in their plugin format
	// (e.g. Codex only supports skills). Returns nil to use ArtifactDirs().
	ExportArtifactDirs() map[string]string

	// SupportsExportDelegates reports whether this vendor supports delegate
	// harnesses in exported plugins. Codex does not support delegates.
	SupportsExportDelegates() bool

	// SupportsNativeSubagents reports whether this vendor has subagents a
	// delegate can run as when its transport is native (a delegates_to entry
	// or harness "transport": "native"). A vendor without them has a native
	// delegate refused by ynh install, ynh run and ynd validate
	// (harness.CheckDelegateTransports). Each adapter declares it as a bare
	// true or false, which scripts/subagent-parity.sh holds every vendor to.
	SupportsNativeSubagents() bool

	// MarketplaceManifestDir returns the directory name for marketplace index
	// files (e.g. ".claude-plugin", ".agents/plugins"). It can differ from
	// PluginManifestDir, so it never locates a plugin manifest. Returns empty
	// string if the vendor has no marketplace system.
	MarketplaceManifestDir() string

	// GenerateMarketplaceIndex produces vendor-native marketplace index content.
	// Returns nil if the vendor has no marketplace system.
	GenerateMarketplaceIndex(cfg MarketplaceIndexConfig, plugins []MarketplacePluginInfo) ([]byte, error)

	// AgentPluginLayout describes where this vendor's client-specific
	// components sit inside a portable Agent Plugins package
	// (https://agent-plugins.org, §8). The portable core, skills/ and
	// mcp.json, is the same for every vendor and is not described here.
	AgentPluginLayout() AgentPluginLayout
}

// AgentPluginLayout is a vendor's answer to "what do you read from an Agent
// Plugins package beyond the portable core, and where". The specification
// leaves agents, rules, commands and hooks to each client, under a
// reverse-domain namespace the client documents. A client that has not
// adopted the format at all is reached through its own legacy manifest and
// layout at the plugin root instead, which the specification's migration
// guide calls a compatibility package.
//
// Every path is relative to the plugin root, slash-separated.
type AgentPluginLayout struct {
	// LoadsFormat is false for a client that does not read root plugin.json
	// as an Agent Plugins manifest. Such a client gets its own
	// GeneratePluginManifest output and GenerateSystemPrompt files at the
	// root, alongside the portable ones.
	LoadsFormat bool

	// Namespace is the reverse-domain identifier the client has published
	// for its extension data and directory, or "" when it has none.
	Namespace string

	// ArtifactDir is where the vendor's non-portable artifacts (agents,
	// rules, commands, per ExportArtifactDirs) and delegate agents go: "."
	// for the plugin root, the namespace directory, or "" when the client
	// cannot receive them from this package at all.
	ArtifactDir string

	// Hooks is the file the vendor's plugin hook config is written to
	// (GeneratePluginHookConfig where the vendor has one, so commands are
	// anchored at the plugin root), or "" when the client does not load
	// hooks from this package.
	Hooks string

	// HooksExtension, when true, records the Hooks path under
	// extensions.<Namespace>.hooks in the portable manifest, for a client
	// whose manifest pointer replaces its default hook discovery.
	HooksExtension bool

	// MCP is the file the vendor's plugin MCP config is written to
	// (GeneratePluginMCPConfig where the vendor has one), or "" when the
	// client reads the portable mcp.json.
	MCP string
}

// MarketplaceIndexConfig holds marketplace identity for index generation.
type MarketplaceIndexConfig struct {
	Name        string
	Description string
	OwnerName   string
	OwnerEmail  string
}

// MarketplacePluginInfo holds resolved metadata for one plugin in the marketplace.
type MarketplacePluginInfo struct {
	Name        string
	Description string
	Version     string
	// Source says where the plugin is. nil means the plugin was built into
	// ./plugins/<name> beside the index (the old build); a source means the
	// index points at it where it is published (ynh #395).
	Source *MarketplaceSource
}

// MarketplaceSource is where a plugin listed in an index is published.
// Type is "local" (Path is relative to the index's repository), "github"
// (Repo is host/owner/repo), "url" or "git-subdir" (URL and Path).
type MarketplaceSource struct {
	Type string
	Repo string
	URL  string
	Path string
	Ref  string
	SHA  string
}

// UnsupportedSourceError is a plugin source an index of this vendor cannot
// carry; the build refuses it rather than write an index the vendor rejects.
type UnsupportedSourceError struct {
	Vendor, Entry, Type string
}

func (e *UnsupportedSourceError) Error() string {
	return fmt.Sprintf("entry %q: %s's marketplace cannot carry a %s source", e.Entry, e.Vendor, e.Type)
}

// indexSource returns the "source" value of a Claude-style marketplace entry
// (Claude Code, Cursor and Copilot CLI read this shape): a relative path
// string, or an object naming where the plugin is. It returns the source's
// effective type too, so a vendor can refuse the ones it cannot install from.
func indexSource(name string, s *MarketplaceSource) (value any, typ string) {
	if s == nil {
		return "./plugins/" + name, "local"
	}
	obj := func(kind string, kv map[string]string) map[string]string {
		m := map[string]string{"source": kind}
		for k, v := range kv {
			if v != "" {
				m[k] = v
			}
		}
		return m
	}
	switch s.Type {
	case "local":
		return s.Path, "local"
	case "github":
		host, rest, _ := strings.Cut(s.Repo, "/")
		if host == "github.com" && s.Path == "" {
			return obj("github", map[string]string{"repo": rest, "ref": s.Ref, "sha": s.SHA}), "github"
		}
		url := "https://" + s.Repo + ".git"
		if s.Path == "" {
			return obj("url", map[string]string{"url": url, "ref": s.Ref, "sha": s.SHA}), "url"
		}
		return obj("git-subdir", map[string]string{"url": url, "path": s.Path, "ref": s.Ref, "sha": s.SHA}), "git-subdir"
	case "url":
		if s.Path == "" {
			return obj("url", map[string]string{"url": s.URL, "ref": s.Ref, "sha": s.SHA}), "url"
		}
		return obj("git-subdir", map[string]string{"url": s.URL, "path": s.Path, "ref": s.Ref, "sha": s.SHA}), "git-subdir"
	default: // git-subdir
		return obj("git-subdir", map[string]string{"url": s.URL, "path": s.Path, "ref": s.Ref, "sha": s.SHA}), "git-subdir"
	}
}

// DefaultName is the fallback vendor when no vendor is specified.
const DefaultName = "claude"

var registry = map[string]Adapter{}

// Register adds a vendor adapter to the registry.
func Register(a Adapter) {
	registry[a.Name()] = a
}

// Get returns a vendor adapter by name.
func Get(name string) (Adapter, error) {
	a, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("%w %q (available: %v)", ErrUnknownVendor, name, Available())
	}
	return a, nil
}

// DefaultArtifactDirs returns the standard artifact directory mapping
// shared by all current vendors.
func DefaultArtifactDirs() map[string]string {
	return map[string]string{
		"skills":   "skills",
		"agents":   "agents",
		"rules":    "rules",
		"commands": "commands",
	}
}

// pluginHookFile is where a plugin package carries one vendor's hooks: a file
// under hooks/ named for the vendor, which that vendor's manifest names in its
// "hooks" field. Never the shared default hooks/hooks.json: Claude Code loads
// that file from a plugin root even when the manifest names another, and
// Copilot reads it by default, so in a package several vendors share it would
// hand one vendor's format to another (#469). The same layout is used for a
// single-vendor export, so every plugin ynh writes follows one rule.
func pluginHookFile(vendorName string) string {
	return filepath.Join("hooks", vendorName+".json")
}

// pluginHookPointer returns the manifest "hooks" value naming vendorName's
// plugin hook file, or "" when outputDir does not carry one.
func pluginHookPointer(outputDir, vendorName string) string {
	return pluginFilePointer(outputDir, pluginHookFile(vendorName))
}

// pluginFilePointer returns the manifest value naming rel, a file relative to
// the plugin root outputDir, in the "./"-prefixed form plugin loaders require,
// or "" when the file is not there. A plugin loader rejects a component path
// that does not exist, so a manifest names a file only when it is present.
func pluginFilePointer(outputDir, rel string) string {
	if !fileExists(filepath.Join(outputDir, rel)) {
		return ""
	}
	return "./" + filepath.ToSlash(rel)
}

// pluginRootCommand returns a hook command rewriter for a plugin: a leading
// "./" names a script shipped inside the plugin, so it is anchored to the
// vendor's plugin-root variable, quoted so an install path with spaces stays
// one word (#483). A hook runs in the agent's working directory, not the
// plugin root, so the bare "./" would look in the user's project. Commands
// that are absolute, already anchored or PATH-style are left unchanged. The
// exporter copies each such script into the plugin.
func pluginRootCommand(rootVar string) func(string) string {
	return func(cmd string) string {
		if rest, ok := strings.CutPrefix(cmd, "./"); ok {
			return `"${` + rootVar + `}"/` + rest
		}
		return cmd
	}
}

// keepHookCommand leaves a hook command exactly as the harness wrote it.
func keepHookCommand(cmd string) string { return cmd }

// Available returns all registered vendor names, sorted alphabetically. The
// registry is a map, so every list of vendors shown to a user comes from here:
// ranging over the map directly would change the order on every call (#520).
func Available() []string {
	return slices.Sorted(maps.Keys(registry))
}

// ExportInstructionsCarrier is implemented by an adapter whose exported plugin
// cannot deliver instructions to a session. Without it, an export is assumed to.
type ExportInstructionsCarrier interface {
	ExportCarriesInstructions() bool
}

// ExportCarriesInstructions reports whether a package exported for the
// vendor delivers instructions to a session.
func ExportCarriesInstructions(a Adapter) bool {
	if c, ok := a.(ExportInstructionsCarrier); ok {
		return c.ExportCarriesInstructions()
	}
	return true
}

// ResolveModel is the vendor model for model on the named vendor: a model
// tier word (fast, balanced, deep) is looked up in the user's config, the
// harness's model_tiers and the adapter's built-in row, and any other value
// passes through unchanged. A tier with no cell is an error that says why.
// harnessTiers is the manifest's model_tiers (the delegate's for a
// delegation, the parent's for native); cfg may be nil.
func ResolveModel(vendorName, model string, harnessTiers modeltier.Table, cfg *config.Config) (string, error) {
	r, err := ResolveModelFrom(vendorName, model, harnessTiers, cfg)
	return r.Model, err
}

// ResolveModelFrom is ResolveModel that also reports the tier named and the
// layer of the table that set its cell.
func ResolveModelFrom(vendorName, model string, harnessTiers modeltier.Table, cfg *config.Config) (modeltier.Resolution, error) {
	if !modeltier.Is(model) {
		return modeltier.Resolution{Model: model}, nil
	}
	var builtin map[string]string
	if a, err := Get(vendorName); err == nil {
		builtin = a.ModelTiers()
	}
	var user modeltier.Table
	if cfg != nil {
		user = cfg.ModelTiers
	}
	return modeltier.ResolveFrom(vendorName, model, builtin, harnessTiers, user)
}
