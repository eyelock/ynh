package vendor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/modeltier"

	"github.com/eyelock/ynh/internal/mcpexec"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/warn"
)

// claudePluginJSON is the Claude Code plugin.json schema: identity fields,
// plus pointers to the plugin's hooks and MCP files when it carries them.
type claudePluginJSON struct {
	Name        string             `json:"name"`
	Version     string             `json:"version"`
	Description string             `json:"description,omitempty"`
	Author      *plugin.AuthorInfo `json:"author,omitempty"`
	Keywords    []string           `json:"keywords,omitempty"`
	Hooks       string             `json:"hooks,omitempty"`
	MCPServers  string             `json:"mcpServers,omitempty"`
}

// claudePluginMCPFile is where an exported Claude plugin carries its MCP
// servers, named by the manifest's "mcpServers" field. A Claude plugin reads
// .mcp.json at its root and what that field names
// (code.claude.com/docs/en/plugins-reference); the root .mcp.json is Codex's
// in a merged package, so Claude gets a file of its own (#481).
var claudePluginMCPFile = filepath.Join("mcp", "claude.json")

func init() {
	Register(&Claude{})
}

// claudeCLI is Claude Code's binary: see CLIName in adapter.go.
const claudeCLI = "claude"

// Claude implements the Adapter interface for Claude Code CLI.
type Claude struct{}

func (c *Claude) Name() string        { return "claude" }
func (c *Claude) DisplayName() string { return "Claude Code" }
func (c *Claude) CLIName() string     { return claudeCLI }

// ModelTiers is the built-in row of the model tier table (see Adapter.ModelTiers).
func (c *Claude) ModelTiers() map[string]string {
	return map[string]string{modeltier.Fast: "haiku", modeltier.Balanced: "sonnet", modeltier.Deep: "opus"}
}

func (c *Claude) ConfigDir() string {
	return ".claude"
}

func (c *Claude) InstructionsFile() string { return "CLAUDE.md" }

func (c *Claude) ArtifactDirs() map[string]string { return DefaultArtifactDirs() }

func (c *Claude) GenerateSystemPrompt(content []byte) map[string][]byte {
	// Required by the adapter interface, but no export path reaches it: a
	// Claude Code plugin cannot carry instructions (ExportCarriesInstructions),
	// so no AGENTS.md or @AGENTS.md-importing CLAUDE.md is exported. Kept for
	// the interface and for any caller that asks for the files directly.
	return map[string][]byte{
		"AGENTS.md": content,
		"CLAUDE.md": []byte("@AGENTS.md\n"),
	}
}

// FoldsRulesIntoInstructions: Claude does not read the rules ynh stages in the
// config dir, so the assembler appends them to the instructions file it does
// read (assembler.RuleFolder).
func (c *Claude) FoldsRulesIntoInstructions() bool { return true }

func (c *Claude) NeedsSymlinks() bool { return false }

func (c *Claude) Install(stagingDir string, projectDir string) ([]SymlinkEntry, error) {
	return nil, nil
}

func (c *Claude) Clean(entries []SymlinkEntry) error {
	return nil
}

func (c *Claude) LaunchInteractive(configPath string, extraArgs []string) error {
	return launchClaude(configPath, "", extraArgs)
}

func (c *Claude) LaunchNonInteractive(configPath string, prompt string, extraArgs []string) error {
	args := append([]string{"-p", prompt}, extraArgs...)
	return launchClaude(configPath, "", args)
}

func (c *Claude) LaunchWithInitialPrompt(configPath, prompt string, extraArgs []string) error {
	return launchClaude(configPath, prompt, extraArgs)
}

func (c *Claude) SupportsInitialPrompt() bool { return true }

func (c *Claude) SupportsResume() bool { return true }

// ResolveLastSession reads Claude's own session store. Claude writes one
// <session-uuid>.jsonl per conversation into
// ~/.claude/projects/<slugified-cwd>/, so the newest file's stem is the id
// `--resume` wants.
//
// This lookup is only correct because Claude is launched as a child of ynh
// without a cmd.Dir and therefore inherits ynh's cwd — the project directory. (Codex and Cursor set
// cmd.Dir to the run dir, so a cwd-keyed lookup would be meaningless for them.)
func (c *Claude) ResolveLastSession(cwd string, notBefore time.Time) (string, error) {
	home, err := vendorHomeDir()
	if err != nil {
		return "", err
	}

	// Claude records the cwd it resolved, which is not necessarily the one ynh
	// was handed: os.Getwd honours $PWD, so a shell sitting in /tmp/x reports
	// that while Claude writes its store under -private-tmp-x. Try every form
	// the directory might have been recorded as.
	var candidates []sessionCandidate
	for _, dir := range dirCandidates(cwd) {
		projectDir := filepath.Join(home, ".claude", "projects", claudeProjectSlug(dir))
		entries, err := dirEntriesByModTimeDesc(projectDir)
		if err != nil {
			if errors.Is(err, ErrNoResumableSession) {
				continue
			}
			return "", err
		}

		for _, e := range entries {
			if e.IsDir() || filepath.Ext(e.Name()) != ".jsonl" {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			candidates = append(candidates, sessionCandidate{
				id:      strings.TrimSuffix(e.Name(), ".jsonl"),
				modTime: info.ModTime(),
			})
		}
	}
	return newestCandidate(candidates, notBefore)
}

// SessionExists reports whether Claude's store holds sessionID for cwd, trying
// every form of the directory ResolveLastSession does. An id that is not a
// plain file stem never exists, so a caller-supplied value cannot walk out of
// the store.
func (c *Claude) SessionExists(cwd, sessionID string) bool {
	if sessionID == "" || sessionID != filepath.Base(sessionID) || sessionID == "." || sessionID == ".." {
		return false
	}
	home, err := vendorHomeDir()
	if err != nil {
		return false
	}
	for _, dir := range dirCandidates(cwd) {
		path := filepath.Join(home, ".claude", "projects", claudeProjectSlug(dir), sessionID+".jsonl")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

// LaunchWithSessionID starts a new Claude conversation under a chosen id.
// Claude documents --session-id as "Use a specific session ID for the
// conversation (must be a valid UUID)"
// (code.claude.com/docs/en/cli-reference).
func (c *Claude) LaunchWithSessionID(configPath, sessionID, prompt string, interactive bool, extraArgs []string) error {
	initial, args := claudeSessionIDArgs(sessionID, prompt, interactive, extraArgs)
	return launchClaude(configPath, initial, args)
}

func claudeSessionIDArgs(sessionID, prompt string, interactive bool, extraArgs []string) (string, []string) {
	idArgs := []string{"--session-id", sessionID}
	if prompt != "" && !interactive {
		return "", append(append([]string{"-p", prompt}, idArgs...), extraArgs...)
	}
	return prompt, append(idArgs, extraArgs...)
}

// claudeProjectSlug converts an absolute path into the directory name Claude
// uses under ~/.claude/projects. Every "/" and "." becomes "-", so a leading
// slash yields a leading dash and "/foo/.worktrees" yields "-foo--worktrees".
// Verified against real directory names; other characters are left alone.
//
// The mapping is lossy (a path containing "-" is indistinguishable from one
// containing "/") so it is only ever computed forward from a known cwd. Never
// try to recover a path from a slug.
func claudeProjectSlug(dir string) string {
	return strings.NewReplacer("/", "-", ".", "-").Replace(dir)
}

// LaunchResume continues a prior Claude conversation. An empty sessionID falls
// back to --continue, which Claude documents as "the most recent conversation
// in the current directory" — directory-scoped, so it stays bound to this
// project. A bare --resume is never emitted: it opens the session picker.
//
// A prompt is delivered as Claude's positional prompt, which starts an
// interactive session with that first message, or with -p for a one-shot run
// (`claude -p --resume <id> "<prompt>"` is the documented headless resume).
func (c *Claude) LaunchResume(configPath, sessionID, prompt string, interactive bool, extraArgs []string) error {
	initial, args := claudeResumeArgs(sessionID, prompt, interactive, extraArgs)
	return launchClaude(configPath, initial, args)
}

// claudeResumeArgs returns the initial prompt for buildClaudeArgs and the
// extra args, with the resume selector in front of the caller's own.
func claudeResumeArgs(sessionID, prompt string, interactive bool, extraArgs []string) (string, []string) {
	var resumeArgs []string
	if sessionID != "" {
		resumeArgs = []string{"--resume", sessionID}
	} else {
		resumeArgs = []string{"--continue"}
	}
	if prompt != "" && !interactive {
		return "", append(append([]string{"-p", prompt}, resumeArgs...), extraArgs...)
	}
	return prompt, append(resumeArgs, extraArgs...)
}

// IsolateMCP restricts Claude to the servers the harness composes (its own and
// its included harnesses', all in the assembled config). --strict-mcp-config
// ignores every other source (user config, claude.ai connectors) and, with no
// --mcp-config, loads none at all, which is the right answer for a harness
// that composes no servers. --plugin-dir stays, so hooks and the rest of the
// plugin still load. The harness's servers then arrive as <server> rather
// than plugin:<harness>:<server>. The "=" spelling keeps --mcp-config, which
// is variadic, from swallowing a positional that follows it.
func (c *Claude) IsolateMCP(configPath string) ([]string, []warn.Warning) {
	return claudeIsolationArgs(configPath), nil
}

// ClaudeIsolationArgs is IsolateMCP for callers that launch Claude without an
// adapter in hand, such as the agent worker.
func ClaudeIsolationArgs(configPath string) []string {
	return claudeIsolationArgs(configPath)
}

func claudeIsolationArgs(configPath string) []string {
	args := []string{"--strict-mcp-config"}
	mcpPath := filepath.Join(configPath, ".claude", ".mcp.json")
	if _, err := os.Stat(mcpPath); err == nil {
		args = append(args, "--mcp-config="+mcpPath)
	}
	return args
}

func (c *Claude) ApplyRuntimeInstructions(runDir, text string) ([]string, error) {
	return []string{"--append-system-prompt", text}, nil
}

// buildClaudeArgs constructs the argument list for the Claude Code CLI.
// initialPrompt, when non-empty, is placed first so it precedes --add-dir;
// --add-dir suppresses any positional arg that follows it.
func buildClaudeArgs(configPath string, initialPrompt string, extraArgs []string) []string {
	args := []string{claudeCLI}

	// Positional prompt must come before --add-dir; --add-dir suppresses any
	// positional arg that follows it in the args list.
	if initialPrompt != "" {
		args = append(args, initialPrompt)
	}

	// Load assembled artifacts (skills, agents, rules, commands) via --plugin-dir.
	// Read access to the run dir, which is outside the project, is an allow
	// rule and not --add-dir: Claude Code asks to trust every --add-dir folder
	// that is new to it, and the run dir is a content-addressed snapshot whose
	// path changes whenever the harness does, so it would ask on every start.
	// An --add-dir folder's .claude/agents also load as project agents, whose
	// own mcpServers Claude blocks as an untrusted agent origin (ynh #898).
	pluginDir := filepath.Join(configPath, ".claude")
	args = append(args, "--plugin-dir", pluginDir)
	args = append(args, ClaudeRunDirReadArgs(configPath)...)

	// Inject harness instructions if present.
	instructionsPath := filepath.Join(configPath, "CLAUDE.md")
	if data, err := os.ReadFile(instructionsPath); err == nil && len(data) > 0 {
		args = append(args, "--append-system-prompt", string(data))
	}

	args = append(args, ClaudeDelegateAgentArgs(configPath)...)

	args = append(args, extraArgs...)
	return args
}

// claudeHookEventMap maps canonical event names to Claude Code hook events
// (code.claude.com/docs/en/hooks). SessionEnd is best-effort: its hooks share a
// 1.5 s budget by default, raisable per hook up to 60 s, and cannot block.
var claudeHookEventMap = map[string]string{
	"before_tool":      "PreToolUse",
	"after_tool":       "PostToolUse",
	"before_prompt":    "UserPromptSubmit",
	"on_stop":          "Stop",
	"on_session_start": "SessionStart",
	"on_session_end":   "SessionEnd",
}

// How on_session_start output reaches the model: CONFIRMED live (Claude
// Code, 2026-10-30): plain stdout of a SessionStart hook reaches the model;
// hookSpecificOutput.additionalContext does too.
var claudeSessionStartContext = "plain"

// claudeUnsupportedHookEvents names the canonical events Claude Code cannot
// express, each with the reason. Empty: every canonical event maps. Declared
// anyway so scripts/hook-event-parity.sh can tell "forgotten" from "refused".
var claudeUnsupportedHookEvents = map[string]string{}

// Per-hook timeout, in seconds, written as the hook's "timeout" field
// (code.claude.com/docs/en/hooks, "Common fields": "Seconds before canceling";
// default 600 for a command hook). SessionEnd hooks share a 1.5 s budget, up to
// 60 s, and a plugin hook's own timeout does NOT raise it (CONFIRMED live,
// Claude Code, 2026-10-30; see ClaudeSessionEndEnv for the variable that does),
// so the value is clamped to 60 for on_session_end and warned about.
var claudeHookTimeoutField = "timeout"
var claudeHookTimeoutUnsupported = ""

var claudeHookTimeoutCaps = map[string]int{"on_session_end": 60}

// anchorHookCommand rewrites a leading "./" in a hook command so it resolves
// from the project root via $CLAUDE_PROJECT_DIR, which Claude Code injects into
// the hook subprocess. Without this, a relative command breaks the moment the
// agent's working directory moves into a subdirectory, and a blocking guard
// hook then silently fails open. Commands that are absolute, already anchored
// to a variable, or PATH-style (no leading "./") are left unchanged. It serves
// the project settings file (ClaudeSettingsHooks), where the hooks and their
// scripts belong to the project.
func anchorHookCommand(cmd string) string {
	if strings.HasPrefix(cmd, "./") {
		return "$CLAUDE_PROJECT_DIR/" + cmd[2:]
	}
	return cmd
}

// ClaudeHookEvent returns the Claude-native event name for a canonical event
// (e.g. "after_tool" → "PostToolUse"), or ("", false) if the name is not a
// canonical event. It is the single source of the canonical→Claude mapping.
func ClaudeHookEvent(canonical string) (string, bool) {
	native, ok := claudeHookEventMap[canonical]
	return native, ok
}

// GenerateHookConfig writes the session hook file, .claude/hooks/hooks.json.
// `ynh run` launches Claude with --plugin-dir pointed at the assembled .claude/
// directory, so this is hooks/hooks.json at that plugin's root, the default
// location Claude Code reads (code.claude.com/docs/en/plugins-reference). It
// serves `ynh run`, `ynd preview` and the agent loop. A "./" command names a
// script the harness ships: Claude loads a --plugin-dir plugin in place, so
// the command is anchored to ${CLAUDE_PLUGIN_ROOT}, which is that .claude/
// directory, and session assembly copies the script there (see
// SessionHookScriptDir, #495). An exported plugin uses
// GeneratePluginHookConfig instead.
func (c *Claude) GenerateHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error) {
	data, err := claudeHookDocument(hooks, pluginRootCommand("CLAUDE_PLUGIN_ROOT"), "", "")
	if err != nil || data == nil {
		return nil, err
	}
	return map[string][]byte{filepath.Join(".claude", "hooks", "hooks.json"): data}, nil
}

// SessionHookScriptDir is where session assembly copies the scripts a session
// hook runs by a "./" path: the --plugin-dir plugin root, which
// ${CLAUDE_PLUGIN_ROOT} names in GenerateHookConfig's commands.
func (c *Claude) SessionHookScriptDir() string { return c.ConfigDir() }

// ClaudeSettingsHooks renders canonical hooks as the "hooks" document `ynh hook
// export` merges into a project's .claude/settings.json. A settings file
// belongs to the project, so a "./" command is anchored to $CLAUDE_PROJECT_DIR
// (see anchorHookCommand). It returns nil when no hook maps to a Claude event.
func ClaudeSettingsHooks(hooks map[string][]plugin.HookEntry) ([]byte, error) {
	return claudeHookDocument(hooks, anchorHookCommand, "", "")
}

// GeneratePluginHookConfig writes the plugin hook file, hooks/claude.json at
// the root of an exported plugin, which GeneratePluginManifest names in the
// manifest's "hooks" field. The exporter uses it for `ynd export` and
// marketplace packages (#468). The document is the session file's: a "./"
// command names a script shipped in the plugin and is anchored to
// ${CLAUDE_PLUGIN_ROOT} (#483).
func (c *Claude) GeneratePluginHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error) {
	data, err := claudeHookDocument(hooks, pluginRootCommand("CLAUDE_PLUGIN_ROOT"), "", "")
	if err != nil || data == nil {
		return nil, err
	}
	return map[string][]byte{pluginHookFile(c.Name()): data}, nil
}

// claudeHookDocument renders canonical hooks in Claude Code's format, or nil
// when none of them maps to a Claude event. anchor rewrites each command for
// where the file is read. cwd is written to each handler when not empty.
// contextMode wraps on_session_start commands (see sessionCommand); Claude's
// own files pass "" because plain stdout is already context.
func claudeHookDocument(hooks map[string][]plugin.HookEntry, anchor func(string) string, cwd, contextMode string) ([]byte, error) {
	if len(hooks) == 0 {
		return nil, nil
	}

	// Claude's three-level structure:
	// { "hooks": { "PreToolUse": [ { "matcher": "X", "hooks": [ { "type": "command", "command": "..." } ] } ] } }

	type claudeInnerHook struct {
		Type    string `json:"type"`
		Command string `json:"command"`
		Cwd     string `json:"cwd,omitempty"`
		Timeout int    `json:"timeout,omitempty"`
	}
	type claudeHookGroup struct {
		Matcher string            `json:"matcher,omitempty"`
		Hooks   []claudeInnerHook `json:"hooks"`
	}

	allEvents := make(map[string][]claudeHookGroup)

	// Process events in sorted order for deterministic output
	var events []string
	for event := range hooks {
		events = append(events, event)
	}
	sort.Strings(events)

	for _, event := range events {
		entries := hooks[event]
		claudeEvent, ok := claudeHookEventMap[event]
		if !ok {
			continue
		}

		// Group entries by matcher
		type matcherGroup struct {
			matcher string
			entries []plugin.HookEntry
		}
		var groups []matcherGroup
		groupIdx := make(map[string]int)

		for _, entry := range entries {
			key := entry.Matcher
			if idx, exists := groupIdx[key]; exists {
				groups[idx].entries = append(groups[idx].entries, entry)
			} else {
				groupIdx[key] = len(groups)
				groups = append(groups, matcherGroup{matcher: key, entries: []plugin.HookEntry{entry}})
			}
		}

		var hookGroups []claudeHookGroup
		for _, g := range groups {
			var inner []claudeInnerHook
			for _, e := range g.entries {
				inner = append(inner, claudeInnerHook{Type: "command", Command: sessionCommand(contextMode, event, e.Command, anchor), Cwd: cwd, Timeout: hookTimeoutValue("claude", event, e.Timeout)})
			}
			hookGroups = append(hookGroups, claudeHookGroup{
				Matcher: g.matcher,
				Hooks:   inner,
			})
		}

		allEvents[claudeEvent] = hookGroups
	}

	if len(allEvents) == 0 {
		return nil, nil
	}

	settings := map[string]any{
		"hooks": allEvents,
	}

	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling hook config: %w", err)
	}
	data = append(data, '\n')

	// Claude Code reads plugin hooks from a hooks file, not from a plugin's
	// settings.json (which only supports the "agent" key in plugins).
	return data, nil
}

func (c *Claude) GeneratePluginManifest(hj *plugin.HarnessJSON, outputDir string) (map[string][]byte, error) {
	data, err := claudePluginManifest(hj, outputDir)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		filepath.Join(c.PluginManifestDir(), "plugin.json"): data,
	}, nil
}

// GenerateSessionPluginManifest writes the manifest inside the plugin folder
// `ynh run` hands to --plugin-dir (<run>/.claude). GeneratePluginManifest
// writes at the run root, which Claude never reads as the plugin, so without
// this the plugin has no manifest and Claude names it after its directory.
// Pointers to hook and MCP files are judged against that folder, since it is
// the plugin root.
func (c *Claude) GenerateSessionPluginManifest(hj *plugin.HarnessJSON, runDir string) (map[string][]byte, error) {
	pluginDir := filepath.Join(runDir, ".claude")
	data, err := claudePluginManifest(hj, pluginDir)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		filepath.Join(".claude", c.PluginManifestDir(), "plugin.json"): data,
	}, nil
}

// claudePluginManifest renders .claude-plugin/plugin.json. Copilot reads the
// same file, so both adapters render it here and a merged package gets the
// same bytes whichever vendor writes it last. The "hooks" field names Claude's
// plugin hook file when outputDir carries one; Claude Code also loads a
// default hooks/hooks.json, which ynh never writes into a plugin. The
// "mcpServers" field names Claude's plugin MCP file when outputDir carries
// one; Claude Code loads a root .mcp.json first and merges the named file
// over it. A session layout carries neither file, so its manifest names
// neither.
func claudePluginManifest(hj *plugin.HarnessJSON, outputDir string) ([]byte, error) {
	pj := &claudePluginJSON{
		Name:        hj.Name,
		Version:     hj.Version,
		Description: hj.Description,
		Author:      hj.Author,
		Keywords:    hj.Keywords,
		Hooks:       pluginHookPointer(outputDir, "claude"),
		MCPServers:  pluginFilePointer(outputDir, claudePluginMCPFile),
	}
	data, err := json.MarshalIndent(pj, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling plugin.json: %w", err)
	}
	return append(data, '\n'), nil
}

func (c *Claude) ExportArtifactDirs() map[string]string { return nil }

// AgentPluginLayout: Claude Code has not adopted Agent Plugins. It reads
// .claude-plugin/plugin.json and agents/ and commands/ at the plugin root
// (code.claude.com/docs/en/plugins-reference), none of which collide with the
// portable files, so the package carries a compatibility layer at the root.
// Its hooks and MCP servers go where its own plugin export puts them,
// hooks/claude.json and mcp/claude.json, named by the manifest: never
// hooks/hooks.json, which Claude always loads (#469), and never .mcp.json,
// which Codex reads by default.
func (c *Claude) AgentPluginLayout() AgentPluginLayout {
	return AgentPluginLayout{
		LoadsFormat: false,
		ArtifactDir: ".",
		Hooks:       filepath.ToSlash(pluginHookFile(c.Name())),
		MCP:         filepath.ToSlash(claudePluginMCPFile),
	}
}

func (c *Claude) SupportsExportDelegates() bool { return true }

// Claude Code, Codex, Copilot CLI and OpenCode have subagents (each carrying only part of a harness: limit L12 on docs/vendor-parity.md).
func (c *Claude) SupportsNativeSubagents() bool { return true }

// ExportCarriesInstructions: a Claude Code plugin cannot carry instructions.
// A plugin's AGENTS.md (and the CLAUDE.md that imports it) is installed with
// it but never reaches the session: Claude Code reads CLAUDE.md only from the
// working directory's project and the user's ~/.claude (OBSERVED live on
// Claude Code 2.1.318, 2026-11-05: `claude -p --plugin-dir` on a
// `ynd export -v claude` package, whose AGENTS.md held a codeword, returned
// "unknown" in two runs while the skill's codeword came back, and a codeword in
// the project's own CLAUDE.md came back too).
func (c *Claude) ExportCarriesInstructions() bool { return false }

func (c *Claude) PluginManifestDir() string { return ".claude-plugin" }

func (c *Claude) MarketplaceManifestDir() string { return ".claude-plugin" }

func (c *Claude) GenerateMarketplaceIndex(cfg MarketplaceIndexConfig, plugins []MarketplacePluginInfo) ([]byte, error) {
	type indexPlugin struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Version     string `json:"version,omitempty"`
		Source      any    `json:"source"`
	}
	type indexOwner struct {
		Name  string `json:"name"`
		Email string `json:"email,omitempty"`
	}
	type indexJSON struct {
		Name        string        `json:"name"`
		Owner       indexOwner    `json:"owner"`
		Description string        `json:"description,omitempty"`
		Plugins     []indexPlugin `json:"plugins"`
	}

	idx := indexJSON{
		Name:        cfg.Name,
		Owner:       indexOwner{Name: cfg.OwnerName, Email: cfg.OwnerEmail},
		Description: cfg.Description,
	}
	for _, p := range plugins {
		src, srcType := indexSource(p.Name, p.Source)
		_ = srcType
		idx.Plugins = append(idx.Plugins, indexPlugin{
			Name:        p.Name,
			Description: p.Description,
			Version:     p.Version,
			Source:      src,
		})
	}

	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	return data, nil
}

// claudeMCPServer is Claude Code's .mcp.json entry. Type is Claude's own
// spelling: "http" for Streamable HTTP, "sse" for the legacy transport, and
// absent for stdio, which is what an entry without a type has always meant
// there. Claude Code rejects a url entry that carries no type
// (code.claude.com/docs/en/mcp), so the remote case is the one that matters.
type claudeMCPServer struct {
	Type    string            `json:"type,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Cwd     string            `json:"cwd,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`

	// HeadersHelper is a command whose stdout is a JSON object of headers
	// (code.claude.com/docs/en/mcp). Only a launch sets it: it carries the
	// headers that reference a secret, so the value is never in an argument.
	HeadersHelper string `json:"headersHelper,omitempty"`
}

// claudeMCPServers maps the canonical servers to Claude Code's .mcp.json
// shape. Codex reads the same shape (developers.openai.com/codex/mcp), so
// its adapter shares this.
func claudeMCPServers(servers map[string]plugin.MCPServer) map[string]claudeMCPServer {
	out := make(map[string]claudeMCPServer, len(servers))
	for name, s := range servers {
		cs := claudeMCPServer{
			Command: s.Command,
			Args:    s.Args,
			Env:     s.Env,
			Cwd:     s.Cwd,
			URL:     s.URL,
			Headers: s.Headers,
		}
		switch s.Transport() {
		case plugin.MCPTypeStreamableHTTP:
			cs.Type = "http"
		case plugin.MCPTypeSSE:
			cs.Type = "sse"
		}
		out[name] = cs
	}
	return out
}

// GenerateMCPConfig writes the session MCP file, .claude/.mcp.json. `ynh run`
// launches Claude with --plugin-dir pointed at the assembled .claude/
// directory, so this is .mcp.json at that plugin's root, the default location
// Claude Code reads. It serves `ynh run`, `ynd preview` and the agent loop.
// An exported plugin uses GeneratePluginMCPConfig instead.
func (c *Claude) GenerateMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error) {
	data, err := claudeMCPDocument(servers)
	if err != nil || data == nil {
		return nil, err
	}
	return map[string][]byte{filepath.Join(".claude", ".mcp.json"): data}, nil
}

// GeneratePluginMCPConfig writes the plugin MCP file, mcp/claude.json at the
// root of an exported plugin, which claudePluginManifest names in the
// manifest's "mcpServers" field. The exporter uses it for `ynd export` and
// marketplace packages (#481). The document is the same as the session file.
func (c *Claude) GeneratePluginMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error) {
	data, err := claudeMCPDocument(servers)
	if err != nil || data == nil {
		return nil, err
	}
	return map[string][]byte{claudePluginMCPFile: data}, nil
}

// DelegateMCPFrontmatter returns the "mcpServers" frontmatter line that gives
// a Claude Code subagent its own MCP servers: the same per-server shape as
// .mcp.json, as a one-line YAML flow mapping (JSON is valid YAML). Claude
// connects them when the subagent starts and disconnects them when it
// finishes (code.claude.com/docs/en/sub-agents).
func (c *Claude) DelegateMCPFrontmatter(servers map[string]plugin.MCPServer) (string, error) {
	data, err := marshalFlat(claudeSubagentMCP(servers))
	if err != nil {
		return "", fmt.Errorf("marshalling subagent MCP servers: %w", err)
	}
	return "mcpServers: " + data, nil
}

// claudeSubagentMCP is the servers as a subagent's "mcpServers" takes them: a
// list, each entry a one-key map of the server's name to its definition (a
// plain name would refer to a server already configured). A map is rejected.
func claudeSubagentMCP(servers map[string]plugin.MCPServer) []map[string]claudeMCPServer {
	defs := claudeMCPServers(servers)
	out := make([]map[string]claudeMCPServer, 0, len(defs))
	for _, name := range slices.Sorted(maps.Keys(defs)) {
		out = append(out, map[string]claudeMCPServer{name: defs[name]})
	}
	return out
}

// DelegateSettingsFrontmatter returns the frontmatter lines that give a
// Claude Code subagent its model and reasoning effort: its "model" and
// "effort" fields (code.claude.com/docs/en/sub-agents). An empty value
// writes no line, leaving the session's own.
func (c *Claude) DelegateSettingsFrontmatter(model, effort string) []string {
	var lines []string
	if model != "" {
		lines = append(lines, "model: "+strconv.Quote(model))
	}
	if effort != "" {
		lines = append(lines, "effort: "+strconv.Quote(effort))
	}
	return lines
}

// marshalFlat renders v as single-line JSON, which is also valid YAML, with
// no HTML escaping so a URL or a command reads as written.
func marshalFlat(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// DelegateLaunchAgent is a delegate that declares MCP servers, as a launch
// passes it to the vendor CLI.
//
// Servers keep their ${VAR} references literal. Those named in Wrapped are
// started through the launcher with EnvFile, which holds the values, so the
// command line carries none of them.
type DelegateLaunchAgent struct {
	Name        string
	Description string
	Prompt      string
	Servers     map[string]plugin.MCPServer
	// EnvFile is the path of the secrets file relative to the run directory.
	// The launch file names it with ClaudeRunDirToken, resolved at launch.
	EnvFile string
	Wrapped map[string]bool
	// Model and Effort are the model and reasoning effort the subagent runs
	// with, "" for the session's own.
	Model  string
	Effort string
}

// ClaudeDelegateAgentsFile is the file in a run directory that holds the
// delegates declaring MCP servers, as the JSON `claude --agents` takes.
const ClaudeDelegateAgentsFile = ".ynh-delegate-agents.json"

// ClaudeRunDirToken stands for the run directory in ClaudeDelegateAgentsFile.
// ynh run assembles in a staging folder that is renamed when it is sealed as a
// snapshot, so the file cannot hold the run directory's path as it was at
// assembly (ynh #1186). ClaudeDelegateAgentArgs replaces the token with the
// directory the CLI is launched from, in the two --env-file positions only
// (resolveRunDirToken), which also keeps the file's content,
// and so the snapshot's hash, the same from one staging folder to the next.
const ClaudeRunDirToken = "{{ynh:run-dir}}"

// DelegateLaunchFile returns ClaudeDelegateAgentsFile and its content. Claude
// Code ignores "mcpServers" in a plugin's subagents, and ynh run loads the
// assembled directory as a plugin, so the delegates that declare servers are
// passed with --agents, which honours them and outranks the plugin's agent of
// the same name. --strict-mcp-config does not filter servers given this way
// (code.claude.com/docs/en/sub-agents).
//
// Claude does not expand ${VAR} in those servers, and the argument is visible
// to every local process, so a server that references a variable is started
// through `ynh mcp-exec` (stdio) or gets its headers from `ynh mcp-headers`
// (remote), both of which read the values from the delegate's env file.
func (c *Claude) DelegateLaunchFile(agents []DelegateLaunchAgent) (string, []byte, error) {
	defs := make(map[string]map[string]any, len(agents))
	for _, a := range agents {
		def := map[string]any{
			"description": a.Description,
			"prompt":      a.Prompt,
			"mcpServers":  claudeLaunchMCP(a),
		}
		if a.Model != "" {
			def["model"] = a.Model
		}
		if a.Effort != "" {
			def["effort"] = a.Effort
		}
		defs[a.Name] = def
	}
	data, err := marshalFlat(defs)
	if err != nil {
		return "", nil, fmt.Errorf("marshalling delegate agents: %w", err)
	}
	return ClaudeDelegateAgentsFile, []byte(data), nil
}

// claudeLaunchMCP is claudeSubagentMCP for a launch, routing the servers in
// a.Wrapped through the launcher.
func claudeLaunchMCP(a DelegateLaunchAgent) []map[string]claudeMCPServer {
	envFile := ClaudeRunDirToken + "/" + filepath.ToSlash(a.EnvFile)
	out := make([]map[string]claudeMCPServer, 0, len(a.Servers))
	for _, name := range slices.Sorted(maps.Keys(a.Servers)) {
		s := a.Servers[name]
		var helper string
		if a.Wrapped[name] {
			if s.Transport() == plugin.MCPTypeStdio {
				s = mcpexec.WrapStdio(s, envFile)
			} else {
				var templated map[string]string
				templated, s.Headers = mcpexec.SplitHeaders(s.Headers)
				helper = mcpexec.HeadersCommand(templated, envFile)
			}
		}
		cs := claudeMCPServers(map[string]plugin.MCPServer{name: s})[name]
		cs.HeadersHelper = helper
		out = append(out, map[string]claudeMCPServer{name: cs})
	}
	return out
}

// ClaudeDelegateAgentArgs returns the --agents argument for the delegates an
// assembly left in configPath, or nil when it left none. ClaudeRunDirToken in
// the two places ynh writes it (see resolveRunDirToken) becomes configPath's
// absolute path; the same text anywhere else in the file is the delegate's own
// and is left as written.
func ClaudeDelegateAgentArgs(configPath string) []string {
	data, err := os.ReadFile(filepath.Join(configPath, ClaudeDelegateAgentsFile))
	if err != nil || len(data) == 0 {
		return nil
	}
	if bytes.Contains(data, []byte(ClaudeRunDirToken)) {
		abs, err := filepath.Abs(configPath)
		if err != nil {
			abs = configPath
		}
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil
		}
		if resolveRunDirToken(doc, abs) {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(doc); err != nil {
				return nil
			}
			data = bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
		}
	}
	return []string{"--agents", string(data)}
}

// resolveRunDirToken replaces a leading ClaudeRunDirToken with dir in the two
// places claudeLaunchMCP writes an env-file path, and nowhere else: the operand
// of --env-file in the args of the launcher's mcp-exec, and the quoted operand
// of --env-file in a headersHelper that runs the launcher's mcp-headers. A
// delegate's description, prompt, other server fields and the arguments it
// passes through are its own text and may hold the token literally. It
// reports whether it changed anything.
func resolveRunDirToken(doc map[string]any, dir string) bool {
	changed := false
	for _, def := range doc {
		agent, _ := def.(map[string]any)
		servers, _ := agent["mcpServers"].([]any)
		for _, entry := range servers {
			byName, _ := entry.(map[string]any)
			for _, sv := range byName {
				server, _ := sv.(map[string]any)
				if cmd, _ := server["command"].(string); cmd == mcpexec.Launcher {
					args, _ := server["args"].([]any)
					if len(args) >= 3 && args[0] == "mcp-exec" && args[1] == mcpexec.EnvFileFlag {
						if v, ok := args[2].(string); ok && strings.HasPrefix(v, ClaudeRunDirToken) {
							args[2] = dir + strings.TrimPrefix(v, ClaudeRunDirToken)
							changed = true
						}
					}
				}
				helper, _ := server["headersHelper"].(string)
				// The path is single-quoted for the shell there, so a quote in dir is escaped.
				prefix := mcpexec.Launcher + " mcp-headers " + mcpexec.EnvFileFlag + " '"
				if strings.HasPrefix(helper, prefix+ClaudeRunDirToken) {
					quoted := strings.ReplaceAll(dir, "'", `'\''`)
					server["headersHelper"] = prefix + quoted + strings.TrimPrefix(helper, prefix+ClaudeRunDirToken)
					changed = true
				}
			}
		}
	}
	return changed
}

// claudeMCPDocument renders MCP servers under Claude's "mcpServers" key, in
// Claude's spelling, or nil when there are none.
func claudeMCPDocument(servers map[string]plugin.MCPServer) ([]byte, error) {
	if len(servers) == 0 {
		return nil, nil
	}
	data, err := json.MarshalIndent(map[string]any{"mcpServers": claudeMCPServers(servers)}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling MCP config: %w", err)
	}
	return append(data, '\n'), nil
}

func launchClaude(configPath string, initialPrompt string, extraArgs []string) error {
	claudeBin, err := exec.LookPath(claudeCLI)
	if err != nil {
		return err
	}

	args := buildClaudeArgs(configPath, initialPrompt, extraArgs)
	env := os.Environ()
	extra, warnings := ClaudeSessionEndEnv(configPath, os.LookupEnv)
	warn.Print(os.Stderr, warnings...)
	return execVendor(claudeBin, args, append(env, extra...))
}

// Workspace folders: the flag that grants a directory beside the project
// (code.claude.com/docs/en/cli-reference, "--add-dir": "Add additional working
// directories for Claude to read and edit files"). It is variadic and repeats;
// ynh emits one flag per folder. Claude Code does not discover most .claude/
// configuration from an added directory, so this grants file access only.
var claudeWorkspaceFlag = "--add-dir"
var claudeWorkspaceUnsupported = ""

// GeneratePluginHookConfigForCopilot writes the plugin hook file for a package
// that also targets Copilot, which loads hooks/claude.json there and, without a
// "cwd", runs each hook in the plugin folder. Each handler carries "cwd": ".",
// which puts Copilot in the repository root like the other vendors. Claude Code
// tolerates the extra field and runs hooks in its current directory regardless
// (CONFIRMED live, Claude Code, 2026-10-30).
func (c *Claude) GeneratePluginHookConfigForCopilot(hooks map[string][]plugin.HookEntry) (map[string][]byte, error) {
	data, err := claudeHookDocument(hooks, pluginRootCommand("CLAUDE_PLUGIN_ROOT"), ".", sessionContextBoth)
	if err != nil || data == nil {
		return nil, err
	}
	files := map[string][]byte{pluginHookFile(c.Name()): data}
	sessionContextFiles(files, SessionContextScript, sessionContextBoth, hooks)
	return files, nil
}

// ClaudeRunDirReadArgs returns the argument that lets Claude Code read the run
// directory without asking: an allow rule for the directory, and for what it
// resolves to when it is a link. Not --add-dir, which makes Claude Code ask to
// trust a folder it has not seen (a snapshot's path changes with its content)
// and load the folder's own agents (ynh #898). An absolute path in a rule
// starts with a second slash, so the path is made absolute first.
func ClaudeRunDirReadArgs(configPath string) []string {
	if abs, err := filepath.Abs(configPath); err == nil {
		configPath = abs
	}
	paths := []string{configPath}
	if abs, err := filepath.EvalSymlinks(configPath); err == nil && abs != configPath {
		paths = append(paths, abs)
	}
	rules := make([]string, 0, len(paths))
	for _, p := range paths {
		rules = append(rules, "Read(/"+filepath.ToSlash(p)+"/**)")
	}
	return []string{"--allowedTools=" + strings.Join(rules, ",")}
}
