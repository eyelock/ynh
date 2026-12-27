package vendor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/telemetry"
	"github.com/eyelock/ynh/internal/warn"
)

// cursorPluginJSON is the Cursor plugin.json schema: identity fields, plus a
// pointer to the plugin's hooks file when it carries one.
type cursorPluginJSON struct {
	Name        string             `json:"name"`
	Version     string             `json:"version"`
	Description string             `json:"description,omitempty"`
	Author      *plugin.AuthorInfo `json:"author,omitempty"`
	Keywords    []string           `json:"keywords,omitempty"`
	Hooks       string             `json:"hooks,omitempty"`
}

func init() {
	Register(&Cursor{})
}

// cursorCLI is Cursor's CLI, which is not the editor's "cursor" launcher:
// see CLIName in adapter.go. Cursor's docs install it as "agent" and name
// "cursor-agent" only as an alias kept for older scripts
// (cursor.com/docs/cli/installation; the 8 Jan 2026 release notes: "The new
// primary entrypoint is agent (cursor-agent still works as an alias)"), so an
// install that has the alias also has "agent", and one name is enough.
const cursorCLI = "agent"

// Cursor implements the Adapter interface for Cursor Agent CLI.
// Uses .cursor/rules/ for rules and .cursorrules at project root.
// Cursor is the Cursor Agent CLI adapter. WorkDir, when set, is the folder a
// person's own run starts in (the project, ynh #1116 C) instead of the sealed
// snapshot; LaunchLog is where ynh notes each such launch so --resume can tell
// its own sessions from the ones the person started there without ynh
// (see CursorLaunchLog).
type Cursor struct {
	WorkDir   string
	LaunchLog string
}

// dir is the folder cursor-agent starts in: the project when WorkDir is set,
// else configPath (the snapshot).
func (c *Cursor) dir(configPath string) string {
	if c.WorkDir != "" {
		return c.WorkDir
	}
	return configPath
}

func (c *Cursor) Name() string        { return "cursor" }
func (c *Cursor) DisplayName() string { return "Cursor" }
func (c *Cursor) CLIName() string     { return cursorCLI }

// ModelTiers: Cursor has no built-in row yet (see Adapter.ModelTiers), so a
// model tier word is refused on it unless the harness or the config sets the cell.
func (c *Cursor) ModelTiers() map[string]string { return nil }

func (c *Cursor) ConfigDir() string {
	return ".cursor"
}

func (c *Cursor) InstructionsFile() string { return ".cursorrules" }

// ExportCarriesInstructions: a Cursor plugin cannot carry instructions.
// Cursor's plugin docs (cursor.com/docs/plugins, /docs/reference/plugins) list
// six components - rules, commands, agents, skills, hooks, MCP servers - and no
// instructions file; AGENTS.md is read from a project's root and
// subdirectories (cursor.com/docs/context/rules), and .cursorrules is not
// mentioned. OBSERVED live on cursor-agent 2026.11.05, 2026-11-05: `-p
// --plugin-dir` on a `ynd export -v cursor` package whose .cursorrules and
// AGENTS.md held a codeword returned "unknown" in 3 runs while the skill's,
// agent's and hook's codewords came back. Under `ynh run` ynh writes the
// instructions into the run directory instead.
func (c *Cursor) ExportCarriesInstructions() bool { return false }

func (c *Cursor) ArtifactDirs() map[string]string { return DefaultArtifactDirs() }

func (c *Cursor) GenerateSystemPrompt(content []byte) map[string][]byte {
	// AGENTS.md: cross-vendor format
	// .cursorrules: Cursor-native instructions
	return map[string][]byte{
		"AGENTS.md":    content,
		".cursorrules": content,
	}
}

func (c *Cursor) NeedsSymlinks() bool { return true }

func (c *Cursor) Install(stagingDir string, projectDir string) ([]SymlinkEntry, error) {
	return installSymlinks(stagingDir, projectDir, c.ConfigDir(), c.ArtifactDirs())
}

func (c *Cursor) Clean(entries []SymlinkEntry) error {
	return cleanSymlinks(entries)
}

func (c *Cursor) LaunchInteractive(configPath string, extraArgs []string) error {
	return launchCursor(c.dir(configPath), extraArgs)
}

func (c *Cursor) LaunchNonInteractive(configPath string, prompt string, extraArgs []string) error {
	warn.Print(os.Stderr, CursorPrintModeWarnings(configPath)...)
	args := append([]string{"-p", prompt}, extraArgs...)
	return launchCursor(c.dir(configPath), args)
}

func (c *Cursor) LaunchWithInitialPrompt(configPath, prompt string, extraArgs []string) error {
	// Positional arg without -p starts an interactive session with the prompt
	// pre-loaded as the first user message (documented: agent "query").
	args := append(extraArgs, prompt)
	return launchCursor(c.dir(configPath), args)
}

func (c *Cursor) SupportsInitialPrompt() bool { return true }

func (c *Cursor) SupportsResume() bool { return true }

// LaunchResume continues a prior Cursor chat. An empty sessionID uses
// --continue ("Continue previous session"). A bare --resume is never emitted:
// Cursor documents it as "Select a session to resume", i.e. a picker.
//
// A prompt is delivered to the resumed session: one-shot as `-p <prompt>`, as
// a fresh one-shot run is, and interactive as the positional prompt, which
// opens the session with it as the first message. Both were observed to answer
// from the earlier session (cursor-agent 2026.10.22, 2026-11-05):
// `cursor-agent -p --resume <id> "<prompt>"`.
func (c *Cursor) LaunchResume(configPath, sessionID, prompt string, interactive bool, extraArgs []string) error {
	if prompt != "" && !interactive {
		warn.Print(os.Stderr, CursorPrintModeWarnings(configPath)...)
	}
	return launchCursor(c.dir(configPath), cursorResumeArgs(sessionID, prompt, interactive, extraArgs))
}

// cursorResumeArgs is a resume's arguments: the session selector, then the
// prompt (after -p for a one-shot run), then the caller's.
func cursorResumeArgs(sessionID, prompt string, interactive bool, extraArgs []string) []string {
	var args []string
	if sessionID != "" {
		args = []string{"--resume", sessionID}
	} else {
		args = []string{"--continue"}
	}
	switch {
	case prompt == "":
	case interactive:
		args = append(args, extraArgs...)
		return append(args, prompt)
	default:
		args = append(args, "-p", prompt)
	}
	return append(args, extraArgs...)
}

// IsolateMCP cannot isolate on Cursor, and the limit is Cursor's: a launch has
// no way to leave ~/.cursor/mcp.json or .cursor/mcp.json out. cursor-agent
// 2026.11.05-86047df has no flag for it (--approve-mcps only approves), no
// environment variable that moves its config (the bundle reads none), and its
// `agent mcp disable <name>` persists to the user's own state, which a launch
// must not rewrite. From Cursor's documentation and the CLI's own help, not a
// live run (docs/vendor-parity.md, L6). ynh says so and launches normally.
// No fix: the limit is Cursor's, and no edit of the harness lifts it.
func (c *Cursor) IsolateMCP(configPath string) ([]string, []warn.Warning) {
	return nil, []warn.Warning{{Message: "MCP isolation is not supported by Cursor: servers in ~/.cursor/mcp.json and .cursor/mcp.json will still load"}}
}

func (c *Cursor) ApplyRuntimeInstructions(runDir, text string) ([]string, error) {
	cursorrules := filepath.Join(runDir, ".cursorrules")
	f, err := os.OpenFile(cursorrules, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("opening .cursorrules: %w", err)
	}
	if _, err := fmt.Fprintf(f, "\n\n%s\n", text); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("writing runtime instructions: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("closing .cursorrules: %w", err)
	}
	return nil, nil
}

// cursorHookEventMap maps canonical event names to Cursor hook events
// (cursor.com/docs/hooks lists 18 agent events plus Tab and app-lifecycle
// ones). before_tool and after_tool map to preToolUse and postToolUse, which
// fire for any tool (Shell, Read, Write, Grep, Delete, Task, MCP), so they
// mean what they mean on Claude Code and Codex. They used to map to
// beforeShellExecution and afterFileEdit, which cover shell commands and file
// edits only. sessionEnd is tied to the IDE composer session: Cursor does not
// run it for cloud agents, and the docs do not say whether the CLI does.
var cursorHookEventMap = map[string]string{
	"before_tool":      "preToolUse",
	"after_tool":       "postToolUse",
	"before_prompt":    "beforeSubmitPrompt",
	"on_stop":          "stop",
	"on_session_start": "sessionStart",
	"on_session_end":   "sessionEnd",
}

// How on_session_start output reaches the model: CONFIRMED live (cursor-
// agent 2026.10.01, 2026-10-30): plain stdout does NOT reach the model;
// {"additional_context": "..."} does (cursor.com/docs/hooks). ynh wraps the
// hook.
var cursorSessionStartContext = "json-field:additional_context"

// cursorUnsupportedHookEvents names the canonical events Cursor cannot
// express, each with the reason. Empty: every canonical event maps.
var cursorUnsupportedHookEvents = map[string]string{}

// Per-script timeout, in seconds, written as "timeout" (cursor.com/docs/hooks,
// "Command format": per-script options include "timeout (seconds, default is
// platform-dependent)"). The page documents no maximum.
var cursorHookTimeoutField = "timeout"
var cursorHookTimeoutUnsupported = ""

var cursorHookTimeoutCaps = map[string]int{}

// cursorMatcherEvents are the native events whose matcher Cursor documents for
// a canonical hook: preToolUse and postToolUse match the tool type (Shell,
// Read, Write, Grep, Delete, Task, MCP:<tool>) as a regex. Cursor documents no
// matcher for sessionStart or sessionEnd, and stop, beforeSubmitPrompt match a
// fixed word (Stop, UserPromptSubmit) so a canonical matcher is meaningless.
var cursorMatcherEvents = map[string]bool{"preToolUse": true, "postToolUse": true}

// GenerateHookConfig writes the project hook file, .cursor/hooks.json, the
// only project-level path Cursor reads (cursor.com/docs/hooks). It serves
// `ynh run`, `ynd preview` and the agent loop, which all launch Cursor in the
// assembled directory. A plugin reads a different path; see
// GeneratePluginHookConfig.
func (c *Cursor) GenerateHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error) {
	data, err := cursorHookDocument(hooks, keepHookCommand)
	if err != nil || data == nil {
		return nil, err
	}
	files := map[string][]byte{filepath.Join(".cursor", "hooks.json"): data}
	sessionContextFiles(files, SessionContextScript, sessionContextMode("cursor"), hooks)
	return files, nil
}

// GeneratePluginHookConfig writes the plugin hook file, hooks/cursor.json at
// the plugin root, which GeneratePluginManifest names in the manifest's
// "hooks" field. A Cursor plugin reads hooks/hooks.json by default, and a
// manifest "hooks" path replaces that discovery
// (cursor.com/docs/reference/plugins), so Cursor reads this file and nothing
// else. The exporter uses it for `ynd export` and marketplace packages. Each
// context reads exactly one of the two files (#454, #469). The document is the
// project file's except for "./" commands, which name a script shipped in the
// plugin and are anchored to ${CURSOR_PLUGIN_ROOT}, which Cursor expands in a
// plugin hook command (cursor.com/docs/reference/plugins, #483).
func (c *Cursor) GeneratePluginHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error) {
	data, err := cursorHookDocument(hooks, pluginRootCommand("CURSOR_PLUGIN_ROOT"))
	if err != nil || data == nil {
		return nil, err
	}
	files := map[string][]byte{pluginHookFile(c.Name()): data}
	sessionContextFiles(files, SessionContextScript, sessionContextMode("cursor"), hooks)
	return files, nil
}

// cursorHookDocument renders canonical hooks in Cursor's flat format, or nil
// when none of them maps to a Cursor event. anchor rewrites each command for
// where the file is read.
func cursorHookDocument(hooks map[string][]plugin.HookEntry, anchor func(string) string) ([]byte, error) {
	if len(hooks) == 0 {
		return nil, nil
	}

	// Cursor flat format: { "hooks": { "preToolUse": [ { "command": "...", "matcher": "Shell" } ] } }
	type cursorHookEntry struct {
		Command string `json:"command"`
		Matcher string `json:"matcher,omitempty"`
		Timeout int    `json:"timeout,omitempty"`
	}

	allEvents := make(map[string][]cursorHookEntry)

	var events []string
	for event := range hooks {
		events = append(events, event)
	}
	sort.Strings(events)

	for _, event := range events {
		entries := hooks[event]
		cursorEvent, ok := cursorHookEventMap[event]
		if !ok {
			continue
		}

		var hookEntries []cursorHookEntry
		for _, entry := range entries {
			e := cursorHookEntry{Command: sessionCommand(sessionContextMode("cursor"), event, entry.Command, anchor), Timeout: hookTimeoutValue("cursor", event, entry.Timeout)}
			if cursorMatcherEvents[cursorEvent] {
				e.Matcher = entry.Matcher
			}
			hookEntries = append(hookEntries, e)
		}

		allEvents[cursorEvent] = hookEntries
	}

	if len(allEvents) == 0 {
		return nil, nil
	}

	config := map[string]any{
		"version": 1,
		"hooks":   allEvents,
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling hook config: %w", err)
	}
	data = append(data, '\n')

	return data, nil
}

func (c *Cursor) GeneratePluginManifest(hj *plugin.HarnessJSON, outputDir string) (map[string][]byte, error) {
	pj := &cursorPluginJSON{
		Name:        hj.Name,
		Version:     hj.Version,
		Description: hj.Description,
		Author:      hj.Author,
		Keywords:    hj.Keywords,
		Hooks:       pluginHookPointer(outputDir, c.Name()),
	}
	data, err := json.MarshalIndent(pj, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling plugin.json: %w", err)
	}
	data = append(data, '\n')
	return map[string][]byte{
		filepath.Join(c.PluginManifestDir(), "plugin.json"): data,
	}, nil
}

func (c *Cursor) ExportArtifactDirs() map[string]string { return nil }

func (c *Cursor) SupportsExportDelegates() bool { return true }

// Cursor's subagents are unverified (limit L35 on docs/vendor-parity.md), so a native delegate is refused.
func (c *Cursor) SupportsNativeSubagents() bool { return false }

func (c *Cursor) PluginManifestDir() string { return ".cursor-plugin" }

// AgentPluginLayout: Cursor loads the portable core and has published no
// extension namespace (cursor.com/docs/plugins), so rules, agents, commands
// and hooks cannot reach it through this package. Cursor also does not
// expand ${PLUGIN_ROOT} or ${PLUGIN_DATA} in mcp.json.
func (c *Cursor) AgentPluginLayout() AgentPluginLayout {
	return AgentPluginLayout{LoadsFormat: true}
}

func (c *Cursor) MarketplaceManifestDir() string { return ".cursor-plugin" }

// GenerateMarketplaceIndex writes Cursor's own index shape.
//
// This was a byte-for-byte copy of Claude's, which is how Cursor came to emit
// Claude's format. Two things differ, per `references/cursor.md:127` and the
// committed `.cursor-plugin/marketplace.json` that
// `scripts/marketplace-consistency.sh` already gates on:
//
//   - `description` nests under `metadata`, rather than sitting at the top level
//   - plugins carry no `version`
//
// The `source` field deliberately keeps `./plugins/<name>` rather than the bare
// `"plugin-name"` the reference shows. That is not a third divergence: the
// reference's example describes a marketplace whose plugins sit at its root —
// like this repository's own committed index, which uses "./" and "./.agents" —
// while `ynd marketplace build` copies each plugin into `./plugins/<name>`.
// The source has to say where the plugin actually is.
func (c *Cursor) GenerateMarketplaceIndex(cfg MarketplaceIndexConfig, plugins []MarketplacePluginInfo) ([]byte, error) {
	type indexPlugin struct {
		Name        string `json:"name"`
		Source      any    `json:"source"`
		Description string `json:"description,omitempty"`
	}
	type indexOwner struct {
		Name  string `json:"name"`
		Email string `json:"email,omitempty"`
	}
	type indexMetadata struct {
		Description string `json:"description,omitempty"`
	}
	type indexJSON struct {
		Name     string        `json:"name"`
		Owner    indexOwner    `json:"owner"`
		Metadata indexMetadata `json:"metadata"`
		Plugins  []indexPlugin `json:"plugins"`
	}

	idx := indexJSON{
		Name:     cfg.Name,
		Owner:    indexOwner{Name: cfg.OwnerName, Email: cfg.OwnerEmail},
		Metadata: indexMetadata{Description: cfg.Description},
	}
	for _, p := range plugins {
		src, srcType := indexSource(p.Name, p.Source)
		_ = srcType
		idx.Plugins = append(idx.Plugins, indexPlugin{
			Name:        p.Name,
			Source:      src,
			Description: p.Description,
		})
	}

	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	return data, nil
}

// GenerateMCPConfig writes the project MCP file, .cursor/mcp.json, the only
// project-level path Cursor reads (cursor.com/docs/context/mcp). It serves
// `ynh run`, `ynd preview` and the agent loop, which all launch Cursor in the
// assembled directory. A plugin reads a different path; see
// GeneratePluginMCPConfig.
func (c *Cursor) GenerateMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error) {
	data, err := cursorMCPDocument(withSessionResourceEnv(servers))
	if err != nil || data == nil {
		return nil, err
	}
	return map[string][]byte{filepath.Join(".cursor", "mcp.json"): data}, nil
}

// withSessionResourceEnv names YNR_RESOURCE_ATTRIBUTES in each stdio server's
// env, unless the server sets it: cursor-agent hands a server neither that nor
// the standard variable otherwise (ynr ADR-006). Unset, the server gets the
// literal reference, which is not a key=value pair, so a reader skips it. Only
// the config of a session ynh starts does this, not an exported plugin's.
func withSessionResourceEnv(servers map[string]plugin.MCPServer) map[string]plugin.MCPServer {
	out := make(map[string]plugin.MCPServer, len(servers))
	for name, s := range servers {
		if _, own := s.Env[telemetry.SessionResourceEnv]; s.Command != "" && !own {
			env := map[string]string{telemetry.SessionResourceEnv: "${env:" + telemetry.SessionResourceEnv + "}"}
			maps.Copy(env, s.Env)
			s.Env = env
		}
		out[name] = s
	}
	return out
}

// GeneratePluginMCPConfig writes the plugin MCP file, mcp.json (no dot) at the
// plugin root, which a Cursor plugin discovers automatically
// (cursor.com/docs/reference/plugins). The exporter uses it for `ynd export`
// and marketplace packages. The document is the same as the project file;
// only the path differs, and each context reads exactly one of them (#470).
func (c *Cursor) GeneratePluginMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error) {
	data, err := cursorMCPDocument(servers)
	if err != nil || data == nil {
		return nil, err
	}
	return map[string][]byte{"mcp.json": data}, nil
}

// cursorMCPDocument renders MCP servers under Cursor's "mcpServers" key, the
// same structure as Claude's, or nil when there are none.
func cursorMCPDocument(servers map[string]plugin.MCPServer) ([]byte, error) {
	if len(servers) == 0 {
		return nil, nil
	}
	// Cursor's mcp.json has no transport field: a command is stdio and a
	// url is auto-detected (cursor.com/docs/mcp), so the canonical type is
	// dropped rather than passed through as a key Cursor does not define.
	out := make(map[string]cursorMCPServer, len(servers))
	for name, s := range servers {
		out[name] = cursorMCPServer{
			Command: s.Command,
			Args:    s.Args,
			Env:     s.Env,
			Cwd:     s.Cwd,
			URL:     s.URL,
			Headers: s.Headers,
		}
	}
	data, err := json.MarshalIndent(map[string]any{"mcpServers": out}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling MCP config: %w", err)
	}
	return append(data, '\n'), nil
}

// cursorMCPServer is Cursor's mcp.json entry: the canonical fields minus
// the transport, which Cursor infers.
type cursorMCPServer struct {
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Cwd     string            `json:"cwd,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// TransformArtifact rewrites Cursor rule files to the .mdc format Cursor
// requires: renamed from .md to .mdc with Cursor's frontmatter. Plain .md
// files under .cursor/rules are silently ignored by Cursor. Other artifact
// types pass through unchanged.
func (c *Cursor) TransformArtifact(artifactType, name string, data []byte) (string, []byte, error) {
	if artifactType != "rules" || !strings.HasSuffix(name, ".md") {
		return name, data, nil
	}
	stem := strings.TrimSuffix(name, ".md")
	return stem + ".mdc", cursorRule(stem, data), nil
}

// cursorRule renders a rule as an .mdc file with exactly one frontmatter
// block (#532). Cursor reads three fields, description, globs and
// alwaysApply (cursor.com/docs/context/rules), so a source rule's own
// frontmatter is merged into them rather than left in the body as a second
// block:
//
//   - description: the source's, else the humanised file name.
//   - globs: the source's globs, else its paths (Claude Code's rule scoping),
//     comma-joined the way Cursor writes them, in double quotes so the
//     frontmatter stays valid YAML (an unquoted `*` starts an alias, a
//     leading `{` a flow mapping). A globs scalar is already
//     Cursor's form and is kept verbatim.
//   - alwaysApply: the source's when it is a valid boolean; otherwise false
//     for a rule with globs, which Cursor would ignore under alwaysApply:
//     true, and true for one without.
//
// Every other source field (name, for one) is dropped: Cursor does not read
// it, and the .mdc is a rendering for Cursor alone. A source with no closed
// frontmatter block is all body.
func cursorRule(stem string, data []byte) []byte {
	description := humanizeRuleName(stem)
	var globs, paths []string
	alwaysApply, explicit := true, false
	body := data

	if lines, rest, ok := splitFrontmatter(data); ok {
		body = bytes.TrimLeft(rest, "\r\n")
		for _, e := range frontmatterEntries(lines) {
			switch e.key {
			case "description":
				if d := strings.Join(strings.Fields(e.scalar()), " "); d != "" {
					description = d
				}
			case "globs":
				globs = e.list()
			case "paths":
				paths = e.list()
			case "alwaysApply":
				if v, err := strconv.ParseBool(e.scalar()); err == nil {
					alwaysApply, explicit = v, true
				}
			}
		}
	}
	if len(globs) == 0 {
		globs = paths
	}
	if len(globs) > 0 && !explicit {
		alwaysApply = false
	}

	var b bytes.Buffer
	b.WriteString("---\n")
	fmt.Fprintf(&b, "description: %s\n", strconv.Quote(description))
	if len(globs) > 0 {
		fmt.Fprintf(&b, "globs: %s\n", strconv.Quote(strings.Join(globs, ",")))
	}
	fmt.Fprintf(&b, "alwaysApply: %t\n", alwaysApply)
	b.WriteString("---\n\n")
	b.Write(body)
	return b.Bytes()
}

// humanizeRuleName turns a rule filename stem (e.g. "artifact-authoring")
// into a human-readable title (e.g. "Artifact Authoring").
func humanizeRuleName(stem string) string {
	words := strings.FieldsFunc(stem, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		if w == "" {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

func launchCursor(configPath string, extraArgs []string) error {
	agentBin, err := exec.LookPath(cursorCLI)
	if err != nil {
		return err
	}

	// Cursor Agent has no --cwd or --plugin-dir flags.
	// Use symlink-based installation (--install) to integrate with projects.
	// Launch as child process so ynh stays alive for signal handling.
	cmd := exec.Command(agentBin, extraArgs...)
	cmd.Dir = configPath // the snapshot, or the project for a person's own run
	return runChildProcess(cmd)
}

// Workspace folders: Cursor's agent CLI (2026.10.22) takes --add-dir <path>,
// "an additional workspace root directory", repeatable; --workspace still
// names the single primary workspace.
var cursorWorkspaceFlag = "--add-dir"
var cursorWorkspaceUnsupported = ""
