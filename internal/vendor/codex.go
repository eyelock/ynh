package vendor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eyelock/ynh/internal/modeltier"

	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/warn"
)

// codexPluginJSON is the Codex plugin.json schema: identity fields plus path pointers.
// Codex manifests require path pointers (skills, mcpServers, hooks) so the plugin system
// knows where to find components within the plugin directory.
type codexPluginJSON struct {
	Name        string             `json:"name"`
	Version     string             `json:"version"`
	Description string             `json:"description,omitempty"`
	Author      *plugin.AuthorInfo `json:"author,omitempty"`
	Keywords    []string           `json:"keywords,omitempty"`
	Skills      string             `json:"skills,omitempty"`
	MCPServers  string             `json:"mcpServers,omitempty"`
	Hooks       string             `json:"hooks,omitempty"`
}

func init() {
	Register(&Codex{})
}

// codexCLI is OpenAI Codex's binary: see CLIName in adapter.go.
const codexCLI = "codex"

// Codex implements the Adapter interface for OpenAI Codex CLI.
type Codex struct {
	// WorkDir, when set, is the folder Codex starts in instead of the run
	// directory: a delegate session works in its parent's folder and reads
	// its harness from the run directory through inline -c overrides
	// (CodexInlineArgs), writing nothing into the folder (ynh #1110).
	WorkDir string
	// SessionHome, when set, is the per-session CODEX_HOME (CodexSessionHome).
	// It is put in the environment of the Codex process this adapter starts and
	// nowhere else: never in ynh's own environment, which a delegate launched
	// from this session would copy. UserHome is the user's real Codex home,
	// passed alongside as YNH_CODEX_USER_HOME so a nested ynh run, in a shell
	// Codex started, still finds it (CodexUserHome).
	SessionHome string
	UserHome    string
	// Marker, when set, is the line a person's own run in the project puts in
	// the session's developer instructions (CodexHarnessMarker), so a later
	// --resume can tell this harness's sessions from any other Codex session
	// started in the same folder (ynh #1116).
	Marker string
}

func (c *Codex) Name() string        { return "codex" }
func (c *Codex) DisplayName() string { return "OpenAI Codex" }
func (c *Codex) CLIName() string     { return codexCLI }

// ModelTiers is the built-in row of the model tier table (see Adapter.ModelTiers).
// Each cell is held to the vendor's own description in `codex debug models`
// (codex-cli 0.177.1): gpt-6-luna is "Fast and affordable model for easier
// tasks" and gpt-5.6-terra is "Legacy balanced model for agentic coding".
// No model there is described as a deep one (gpt-reserve is "Fast and
// affordable agentic coding model"), so deep is left unset: a deep tier word
// is refused on Codex with a reason until the harness's model_tiers or the
// user's config sets codex.deep.
func (c *Codex) ModelTiers() map[string]string {
	return map[string]string{modeltier.Fast: "gpt-6-luna", modeltier.Balanced: "gpt-5.6-terra"}
}

func (c *Codex) ConfigDir() string {
	return ".codex"
}

func (c *Codex) InstructionsFile() string { return "AGENTS.md" }

func (c *Codex) ArtifactDirs() map[string]string { return DefaultArtifactDirs() }

func (c *Codex) GenerateSystemPrompt(content []byte) map[string][]byte {
	// AGENTS.md: Codex natively reads this
	return map[string][]byte{
		"AGENTS.md": content,
	}
}

// FoldsRulesIntoInstructions: Codex does not read the rules ynh stages in the
// config dir, so the assembler appends them to the instructions file it does
// read (assembler.RuleFolder).
func (c *Codex) FoldsRulesIntoInstructions() bool { return true }

func (c *Codex) NeedsSymlinks() bool { return true }

func (c *Codex) Install(stagingDir string, projectDir string) ([]SymlinkEntry, error) {
	return installSymlinks(stagingDir, projectDir, c.ConfigDir(), c.ArtifactDirs())
}

func (c *Codex) Clean(entries []SymlinkEntry) error {
	return cleanSymlinks(entries)
}

// A launch runs Codex in configPath, ynh's run directory, unless it is given a
// folder to work in (a delegate's parent folder, or the project for a person's
// own run of a harness with no skills), and either way registers the harness's
// agents and delegates written there (CodexAgentArgs).

func (c *Codex) LaunchInteractive(configPath string, extraArgs []string) error {
	return c.launch(configPath, codexInteractiveArgs(configPath, extraArgs, os.Stderr))
}

func (c *Codex) LaunchNonInteractive(configPath string, prompt string, extraArgs []string) error {
	return c.launch(configPath, codexExecArgs(configPath, prompt, extraArgs, os.Stderr))
}

func (c *Codex) LaunchWithInitialPrompt(configPath, prompt string, extraArgs []string) error {
	// Positional arg without exec starts an interactive session with the prompt
	// pre-loaded as the first user message (documented: codex "query").
	args := append(codexInteractiveArgs(configPath, extraArgs, os.Stderr), prompt)
	return c.launch(configPath, args)
}

// codexAgentArgsWarned is CodexAgentArgs and CodexMCPArgs, printing their
// warnings on w.
func codexAgentArgsWarned(runDir string, w io.Writer) []string {
	args, warnings := CodexAgentArgs(runDir)
	mcp := CodexMCP(runDir)
	args = append(args, mcp.Args...)
	warn.Print(w, append(warnings, mcp.Warnings...)...)
	return args
}

// codexInteractiveArgs is an interactive launch's arguments: the agents'
// registration, then the caller's.
func codexInteractiveArgs(runDir string, extraArgs []string, w io.Writer) []string {
	return append(codexAgentArgsWarned(runDir, w), extraArgs...)
}

// codexExecArgs is a one-shot launch's arguments: exec,
// --skip-git-repo-check (the run directory is not a git repository), the
// agents' registration, the caller's, and the prompt last.
func codexExecArgs(runDir, prompt string, extraArgs []string, w io.Writer) []string {
	args := append([]string{"exec", codexSkipGitRepoCheck}, codexAgentArgsWarned(runDir, w)...)
	args = append(args, extraArgs...)
	return append(args, prompt)
}

func (c *Codex) SupportsInitialPrompt() bool { return true }

func (c *Codex) SupportsResume() bool { return true }

// LaunchResume continues a prior Codex session. `resume` is a subcommand rather
// than a flag, so it is prepended the same way LaunchNonInteractive prepends
// `exec`. A bare `resume` is never emitted: Codex documents it as
// "picker by default; use --last to continue the most recent".
//
// A prompt is sent only one-shot, through `codex exec resume`, whose PROMPT is
// documented as an "optional follow-up instruction sent immediately after
// resuming" (learn.chatgpt.com/docs/developer-commands). The interactive
// `codex resume` documents no prompt argument, so that combination is refused
// rather than guessed at.
func (c *Codex) LaunchResume(configPath, sessionID, prompt string, interactive bool, extraArgs []string) error {
	args, err := codexResumeArgs(sessionID, prompt, interactive, extraArgs, os.Stderr)
	if err != nil {
		return err
	}
	args = withCodexRunArgs(args, codexAgentArgsWarned(configPath, os.Stderr))
	return c.launch(configPath, args)
}

// withCodexRunArgs puts the agents' registration right after the resume
// subcommand, and --skip-git-repo-check too when it is `codex exec resume`.
func withCodexRunArgs(resumeArgs, agentArgs []string) []string {
	n := 1 // "resume"
	head := []string{}
	if len(resumeArgs) > 0 && resumeArgs[0] == "exec" {
		n = 2 // "exec", "resume"
		head = append(head, codexSkipGitRepoCheck)
	}
	out := append([]string{}, resumeArgs[:n]...)
	out = append(out, head...)
	out = append(out, agentArgs...)
	return append(out, resumeArgs[n:]...)
}

func codexResumeArgs(sessionID, prompt string, interactive bool, extraArgs []string, w io.Writer) ([]string, error) {
	if prompt != "" && interactive {
		return nil, ErrResumePromptNotSupported
	}
	args := []string{"resume"}
	if prompt != "" {
		args = []string{"exec", "resume"}
	}
	if sessionID != "" {
		args = append(args, sessionID)
	} else {
		args = append(args, "--last")
	}
	if prompt != "" {
		extraArgs = codexExecResumeExtraArgs(extraArgs, codexUserConfigPath(), w)
	}
	args = append(args, extraArgs...)
	if prompt != "" {
		args = append(args, prompt)
	}
	return args, nil
}

// IsolateMCP keeps the user's configured servers out of a launch. Codex has no
// "only these servers" switch, but it lists the servers it would load
// (`codex mcp list --json`) and takes `-c mcp_servers.<name>.enabled=false`
// per launch, so every listed server the harness does not compose is turned
// off. Nothing is written to the user's config. Verified live on codex-cli
// 0.166.0 (docs/vendor-parity.md, L6). `codex exec --ignore-user-config`
// would also do it, but only for a one-shot run, and it drops the rest of the
// user config (model, approvals) with it.
func (c *Codex) IsolateMCP(configPath string) ([]string, []warn.Warning) {
	return c.IsolateMCPIn(configPath, nil, "")
}

// IsolateMCPIn is IsolateMCP for a launch whose environment is env, not ynh's
// own (a `ynh agent run` worker gets a smaller one, without CODEX_HOME unless
// the harness passes it): Codex is asked which servers it would load under
// that environment, so a name is never disabled that the launch would not
// see, in dir (the project's directory; empty is the current one). A nil env is ynh's.
func (c *Codex) IsolateMCPIn(configPath string, env []string, dir string) ([]string, []warn.Warning) {
	const fail = "MCP isolation could not be applied on Codex (%v): servers in your Codex config will still load"
	bin, err := exec.LookPath(c.CLIName())
	if err != nil {
		return nil, []warn.Warning{{
			Message: fmt.Sprintf(fail, err),
			Fix:     "install the codex CLI, or put it on PATH",
		}}
	}
	listed, err := codexMCPListNames(bin, env, dir)
	if err != nil {
		return nil, []warn.Warning{{
			Message: fmt.Sprintf(fail, err),
			Fix:     "run `codex mcp list --json` and fix the error it reports",
		}}
	}
	args, skipped := codexIsolationArgs(listed, harnessMCPNames(filepath.Join(configPath, ".mcp.json"), false))
	if len(skipped) > 0 {
		return args, []warn.Warning{{
			Message: fmt.Sprintf("MCP isolation is partial on Codex: %s cannot be turned off, since a name with a '.' cannot be passed with -c", strings.Join(skipped, ", ")),
			Fix:     "rename those servers in your Codex config to use only letters, digits, '-' and '_'",
		}}
	}
	return args, nil
}

func (c *Codex) ApplyRuntimeInstructions(runDir, text string) ([]string, error) {
	return []string{"-c", "developer_instructions=" + text}, nil
}

// codexHookEventMap maps canonical event names to Codex hook events
// (learn.chatgpt.com/docs/hooks; developers.openai.com/codex/hooks redirects
// there). SessionEnd runs for the main thread only and defaults to a 1 s
// timeout, at most 3 s.
// SessionStart entries can filter on source (startup|resume) via the
// existing generic HookEntry.Matcher field — authors set it themselves,
// no special-casing needed here.
var codexHookEventMap = map[string]string{
	"before_tool":      "PreToolUse",
	"after_tool":       "PostToolUse",
	"before_prompt":    "UserPromptSubmit",
	"on_stop":          "Stop",
	"on_session_start": "SessionStart",
	"on_session_end":   "SessionEnd",
}

// How on_session_start output reaches the model: Per
// learn.chatgpt.com/docs/hooks: "Plain text on stdout is added as extra
// developer context." Verified live (codex-cli 0.166.0) once the hook is
// trusted, which ynh grants per run (CodexHookTrustArgs).
var codexSessionStartContext = "plain"

// codexUnsupportedHookEvents names the canonical events Codex cannot express,
// each with the reason. Empty: every canonical event maps (Codex documents 12
// events, learn.chatgpt.com/docs/hooks).
var codexUnsupportedHookEvents = map[string]string{}

// Per-hook timeout, in seconds, written as the hook's "timeout" field
// (learn.chatgpt.com/docs/hooks: "The timeout field is in seconds"; most hooks
// default to 600). SessionEnd defaults to 1 and supports up to 3, so on_session_end
// is clamped to 3 and warned about.
var codexHookTimeoutField = "timeout"
var codexHookTimeoutUnsupported = ""

var codexHookTimeoutCaps = map[string]int{"on_session_end": 3}

// GenerateHookConfig writes the project hook file, .codex/hooks.json, which
// Codex reads from a trusted project's .codex/ layer
// (developers.openai.com/codex/hooks). It serves `ynh run`, `ynd preview` and
// the agent loop. A plugin reads a different path; see
// GeneratePluginHookConfig.
func (c *Codex) GenerateHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error) {
	data, err := codexHookDocument(hooks, keepHookCommand)
	if err != nil || data == nil {
		return nil, err
	}
	return map[string][]byte{filepath.Join(".codex", "hooks.json"): data}, nil
}

// GeneratePluginHookConfig writes the plugin hook file, hooks/codex.json at
// the plugin root, which GeneratePluginManifest names in the manifest's
// "hooks" field. A Codex plugin reads hooks/hooks.json by default, and a
// manifest "hooks" value replaces that discovery
// (developers.openai.com/codex/plugins/build), so Codex reads this file and
// nothing else. .codex/hooks.json inside a plugin is never read (#469). The
// document is the project file's except for "./" commands, which name a script
// shipped in the plugin and are anchored to $PLUGIN_ROOT, which Codex exports
// to plugin hook commands (#483).
func (c *Codex) GeneratePluginHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error) {
	data, err := codexHookDocument(hooks, pluginRootCommand("PLUGIN_ROOT"))
	if err != nil || data == nil {
		return nil, err
	}
	return map[string][]byte{pluginHookFile(c.Name()): data}, nil
}

// codexHookDocument renders canonical hooks in Codex's format, or nil when
// none of them maps to a Codex event. anchor rewrites each command for where
// the file is read.
func codexHookDocument(hooks map[string][]plugin.HookEntry, anchor func(string) string) ([]byte, error) {
	if len(hooks) == 0 {
		return nil, nil
	}

	// Codex three-level format (same structure as Claude Code):
	// { "hooks": { "PreToolUse": [ { "matcher": "Bash", "hooks": [ { "type": "command", "command": "..." } ] } ] } }

	type codexInnerHook struct {
		Type    string `json:"type"`
		Command string `json:"command"`
		Timeout int    `json:"timeout,omitempty"`
	}
	type codexHookGroup struct {
		Matcher string           `json:"matcher,omitempty"`
		Hooks   []codexInnerHook `json:"hooks"`
	}

	allEvents := make(map[string][]codexHookGroup)

	var events []string
	for event := range hooks {
		events = append(events, event)
	}
	sort.Strings(events)

	for _, event := range events {
		entries := hooks[event]
		codexEvent, ok := codexHookEventMap[event]
		if !ok {
			continue
		}

		// Group entries by matcher (same logic as Claude adapter)
		type matcherGroup struct {
			matcher string
			entries []plugin.HookEntry
		}
		var groups []matcherGroup
		groupIdx := make(map[string]int)

		for _, entry := range entries {
			key := entry.Matcher
			if codexMatcherEvents[event] {
				if err := validateCodexMatcher(key); err != nil {
					return nil, errors.New(codexMatcherError(event, key, err))
				}
			}
			if idx, exists := groupIdx[key]; exists {
				groups[idx].entries = append(groups[idx].entries, entry)
			} else {
				groupIdx[key] = len(groups)
				groups = append(groups, matcherGroup{matcher: key, entries: []plugin.HookEntry{entry}})
			}
		}

		var hookGroups []codexHookGroup
		for _, g := range groups {
			var inner []codexInnerHook
			for _, e := range g.entries {
				inner = append(inner, codexInnerHook{Type: "command", Command: anchor(e.Command), Timeout: hookTimeoutValue("codex", event, e.Timeout)})
			}
			hookGroups = append(hookGroups, codexHookGroup{
				Matcher: g.matcher,
				Hooks:   inner,
			})
		}

		allEvents[codexEvent] = hookGroups
	}

	if len(allEvents) == 0 {
		return nil, nil
	}

	config := map[string]any{
		"hooks": allEvents,
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling hook config: %w", err)
	}
	return append(data, '\n'), nil
}

func (c *Codex) GeneratePluginManifest(hj *plugin.HarnessJSON, outputDir string) (map[string][]byte, error) {
	cpj := &codexPluginJSON{
		Name:        hj.Name,
		Version:     hj.Version,
		Description: hj.Description,
		Author:      hj.Author,
		Keywords:    hj.Keywords,
	}

	// Add path pointers for components that exist in the output directory
	if dirHasContent(filepath.Join(outputDir, "skills")) {
		cpj.Skills = "./skills/"
	}
	cpj.MCPServers = pluginFilePointer(outputDir, ".mcp.json")
	cpj.Hooks = pluginHookPointer(outputDir, c.Name())

	data, err := json.MarshalIndent(cpj, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling plugin.json: %w", err)
	}
	data = append(data, '\n')
	return map[string][]byte{
		filepath.Join(c.PluginManifestDir(), "plugin.json"): data,
	}, nil
}

// dirHasContent returns true if dir exists and contains at least one entry.
func dirHasContent(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// fileExists returns true if path exists and is a regular file.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func (c *Codex) ExportArtifactDirs() map[string]string {
	// Codex only supports skills in its plugin format
	return map[string]string{"skills": "skills"}
}

func (c *Codex) SupportsExportDelegates() bool { return false }

// Claude Code, Codex, Copilot CLI and OpenCode have subagents (each carrying only part of a harness: limit L12 on docs/vendor-parity.md).
func (c *Codex) SupportsNativeSubagents() bool { return true }

// ExportCarriesInstructions: a Codex plugin cannot carry instructions. A
// plugin's AGENTS.md is installed with it but never reaches the session: Codex
// reads AGENTS.md only from the working directory's project and the user's
// ~/.codex (OBSERVED live on codex-cli 0.166.0, 2026-11-05: a plugin installed
// from a `ynd export -v codex` package, whose AGENTS.md held a codeword, never
// returned it, while its skill and MCP server loaded).
func (c *Codex) ExportCarriesInstructions() bool { return false }

func (c *Codex) PluginManifestDir() string { return ".codex-plugin" }

// AgentPluginLayout: Codex loads the format natively and keeps its own
// settings under extensions.com.openai (developers.openai.com/plugins/build/plugins).
// Its hooks pointer replaces the default hooks/hooks.json discovery, so the
// Codex hook file lives in the namespace directory and is named in the
// manifest; that keeps it apart from a Claude Code hook file at the root.
func (c *Codex) AgentPluginLayout() AgentPluginLayout {
	return AgentPluginLayout{
		LoadsFormat:    true,
		Namespace:      "com.openai",
		Hooks:          "com.openai/hooks/hooks.json",
		HooksExtension: true,
	}
}

func (c *Codex) MarketplaceManifestDir() string { return filepath.Join(".agents", "plugins") }

func (c *Codex) GenerateMarketplaceIndex(cfg MarketplaceIndexConfig, plugins []MarketplacePluginInfo) ([]byte, error) {
	type source struct {
		Source string `json:"source"`
		Path   string `json:"path"`
	}
	type policy struct {
		Installation   string `json:"installation,omitempty"`
		Authentication string `json:"authentication,omitempty"`
	}
	type indexPlugin struct {
		Name     string `json:"name"`
		Source   source `json:"source"`
		Policy   policy `json:"policy,omitempty"`
		Category string `json:"category,omitempty"`
	}
	type iface struct {
		DisplayName string `json:"displayName"`
	}
	type indexJSON struct {
		Name      string        `json:"name"`
		Interface iface         `json:"interface"`
		Plugins   []indexPlugin `json:"plugins"`
	}

	idx := indexJSON{
		Name:      cfg.Name,
		Interface: iface{DisplayName: cfg.Name},
	}
	for _, p := range plugins {
		path := "./plugins/" + p.Name
		if p.Source != nil {
			// Codex's marketplace lists local plugins only (docs/vendor-parity.md):
			// an entry published elsewhere cannot be carried.
			if p.Source.Type != "local" {
				return nil, &UnsupportedSourceError{Vendor: "Codex", Entry: p.Name, Type: p.Source.Type}
			}
			path = p.Source.Path
		}
		idx.Plugins = append(idx.Plugins, indexPlugin{
			Name: p.Name,
			Source: source{
				Source: "local",
				Path:   path,
			},
			Policy: policy{
				Installation: "AVAILABLE",
			},
		})
	}

	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	return data, nil
}

func (c *Codex) GenerateMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error) {
	if len(servers) == 0 {
		return nil, nil
	}

	// Codex plugin format uses .mcp.json at plugin root, the same shape as
	// Claude Code including "type": "http" for a remote server.
	// See https://developers.openai.com/codex/mcp
	config := map[string]any{
		"mcpServers": claudeMCPServers(servers),
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling MCP config: %w", err)
	}
	data = append(data, '\n')

	return map[string][]byte{
		".mcp.json": data,
	}, nil
}

func (c *Codex) launch(configPath string, extraArgs []string) error {
	return launchCodex(configPath, c.WorkDir, c.sessionEnv(), extraArgs)
}

// sessionEnv is what the Codex process gets for its home. With a session home:
// that CODEX_HOME and the user's real home. Without one, inside another
// session's home (a nested run from its shell): the user's real home, so the
// parent's skills are not loaded. Otherwise nothing.
func (c *Codex) sessionEnv() []string {
	if c.SessionHome == "" {
		if h := os.Getenv(UserCodexHomeEnv); h != "" {
			return []string{"CODEX_HOME=" + h}
		}
		return nil
	}
	return []string{"CODEX_HOME=" + c.SessionHome, UserCodexHomeEnv + "=" + c.UserHome}
}

func launchCodex(configPath, workDir string, env, extraArgs []string) error {
	codexBin, err := exec.LookPath(codexCLI)
	if err != nil {
		return err
	}
	cmd := codexCommand(codexBin, configPath, workDir, env, extraArgs)
	return runChildProcess(cmd)
}

// codexCommand is the Codex process for a launch: it starts in workDir when
// one is given (a delegate session's parent folder), else in configPath, the
// run directory. Either way the MCP servers' header values are passed in the
// environment, read from configPath.
func codexCommand(codexBin, configPath, workDir string, env, extraArgs []string) *exec.Cmd {
	// Launch as child process so ynh stays alive for signal handling.
	// Use cmd.Dir instead of --cd for CWD control.
	// The hooks ynh wrote run only when Codex trusts them; `ynh run` adds the
	// overrides (CodexHookTrustArgs) to extraArgs when the harness is accepted.
	// A delegate session instead gets CodexInlineArgs, which trusts the hooks
	// inline by hash, and never CodexHookTrustArgs.
	cmd := exec.Command(codexBin, extraArgs...)
	cmd.Dir = configPath
	if workDir != "" {
		cmd.Dir = workDir
	}
	// The values of the servers' headers are passed in the environment, never
	// on the command line (CodexMCP).
	env = append(append([]string(nil), env...), CodexMCP(configPath).Env...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	return cmd
}

// Workspace folders: "--add-dir" is a global flag of the codex command
// ("Grant additional directories write access alongside the main workspace.
// Repeat for multiple paths.", developers.openai.com/codex/cli/reference,
// served from learn.chatgpt.com/docs/developer-commands). The page lists it
// for the top-level command and says most global flags propagate; whether
// `codex exec` and `codex exec resume` accept it is unverified.
var codexWorkspaceFlag = "--add-dir"
var codexWorkspaceUnsupported = ""
