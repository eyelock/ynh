package vendor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

func TestBuildClaudeArgs_WithInstructions(t *testing.T) {
	configPath := t.TempDir()

	claudeDir := filepath.Join(configPath, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}

	instructions := "You are a helpful harness."
	if err := os.WriteFile(filepath.Join(configPath, "CLAUDE.md"), []byte(instructions), 0o644); err != nil {
		t.Fatal(err)
	}

	args := buildClaudeArgs(configPath, "", []string{"--model", "opus"})

	expected := []string{
		"claude",
		"--plugin-dir", claudeDir,
		ClaudeRunDirReadArgs(configPath)[0],
		"--append-system-prompt", instructions,
		"--model", "opus",
	}

	if len(args) != len(expected) {
		t.Fatalf("args length = %d, want %d\ngot:  %v\nwant: %v", len(args), len(expected), args, expected)
	}
	for i := range expected {
		if args[i] != expected[i] {
			t.Errorf("args[%d] = %q, want %q", i, args[i], expected[i])
		}
	}
}

func TestBuildClaudeArgs_NoInstructions(t *testing.T) {
	configPath := t.TempDir()

	claudeDir := filepath.Join(configPath, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}

	args := buildClaudeArgs(configPath, "", nil)

	expected := []string{
		"claude",
		"--plugin-dir", claudeDir,
		ClaudeRunDirReadArgs(configPath)[0],
	}

	if len(args) != len(expected) {
		t.Fatalf("args length = %d, want %d\ngot:  %v\nwant: %v", len(args), len(expected), args, expected)
	}
	for i := range expected {
		if args[i] != expected[i] {
			t.Errorf("args[%d] = %q, want %q", i, args[i], expected[i])
		}
	}
}

func TestBuildClaudeArgs_EmptyInstructions(t *testing.T) {
	configPath := t.TempDir()

	if err := os.MkdirAll(filepath.Join(configPath, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(configPath, "CLAUDE.md"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	args := buildClaudeArgs(configPath, "", nil)

	for _, arg := range args {
		if arg == "--append-system-prompt" {
			t.Error("empty instructions should not produce --append-system-prompt")
		}
	}
}

func TestBuildClaudeArgs_ExtraArgsLast(t *testing.T) {
	configPath := t.TempDir()
	if err := os.MkdirAll(filepath.Join(configPath, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}

	extra := []string{"--verbose", "--model", "sonnet"}
	args := buildClaudeArgs(configPath, "", extra)

	tail := args[len(args)-3:]
	for i, want := range extra {
		if tail[i] != want {
			t.Errorf("tail[%d] = %q, want %q", i, tail[i], want)
		}
	}
}

func TestBuildClaudeArgs_NonInteractive(t *testing.T) {
	configPath := t.TempDir()
	if err := os.MkdirAll(filepath.Join(configPath, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configPath, "CLAUDE.md"), []byte("instructions"), 0o644); err != nil {
		t.Fatal(err)
	}

	args := buildClaudeArgs(configPath, "", []string{"-p", "fix the bug"})

	foundPlugin := false
	foundAddDir := false
	foundPrompt := false
	for i, arg := range args {
		if arg == "--plugin-dir" {
			foundPlugin = true
		}
		if strings.HasPrefix(arg, "--allowedTools=Read(/") {
			foundAddDir = true
		}
		if arg == "-p" && i+1 < len(args) && args[i+1] == "fix the bug" {
			foundPrompt = true
		}
	}
	if !foundPlugin {
		t.Error("missing --plugin-dir")
	}
	if !foundAddDir {
		t.Error("missing run dir read rule")
	}
	if !foundPrompt {
		t.Error("missing -p prompt")
	}
}

func TestBuildClaudeArgs_InitialPromptBeforeAddDir(t *testing.T) {
	configPath := t.TempDir()
	if err := os.MkdirAll(filepath.Join(configPath, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}

	args := buildClaudeArgs(configPath, "do the thing", nil)

	// Prompt must appear before --add-dir
	promptIdx := -1
	addDirIdx := -1
	for i, arg := range args {
		if arg == "do the thing" {
			promptIdx = i
		}
		if strings.HasPrefix(arg, "--allowedTools=Read(/") {
			addDirIdx = i
		}
	}
	if promptIdx == -1 {
		t.Fatal("initial prompt not found in args")
	}
	if addDirIdx == -1 {
		t.Fatal("run dir read rule not found in args")
	}
	if promptIdx > addDirIdx {
		t.Errorf("prompt at index %d comes after --add-dir at index %d; --add-dir suppresses positional args that follow it", promptIdx, addDirIdx)
	}
}

func TestClaudeGenerateHookConfig_NilHooks(t *testing.T) {
	c := &Claude{}
	result, err := c.GenerateHookConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != nil {
		t.Error("expected nil for nil hooks")
	}
}

func TestClaudeGenerateHookConfig_EmptyHooks(t *testing.T) {
	c := &Claude{}
	result, err := c.GenerateHookConfig(map[string][]plugin.HookEntry{})
	if err != nil {
		t.Fatal(err)
	}
	if result != nil {
		t.Error("expected nil for empty hooks")
	}
}

func TestClaudeGenerateHookConfig_ThreeLevelNesting(t *testing.T) {
	c := &Claude{}
	hooks := map[string][]plugin.HookEntry{
		"before_tool": {
			{Matcher: "Bash", Command: "echo before bash"},
			{Matcher: "Bash", Command: "echo also before bash"},
			{Command: "echo before all"},
		},
		"on_stop": {
			{Command: "echo done"},
		},
	}

	result, err := c.GenerateHookConfig(hooks)
	if err != nil {
		t.Fatal(err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}

	data, ok := result[filepath.Join(".claude", "hooks", "hooks.json")]
	if !ok {
		t.Fatal("expected .claude/hooks/hooks.json key")
	}

	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	hooksObj, ok := settings["hooks"].(map[string]any)
	if !ok {
		t.Fatal("expected hooks object")
	}

	// Check PreToolUse
	preToolUse, ok := hooksObj["PreToolUse"].([]any)
	if !ok {
		t.Fatal("expected PreToolUse array")
	}
	// Two groups: one for "Bash" matcher, one for no matcher
	if len(preToolUse) != 2 {
		t.Fatalf("PreToolUse groups = %d, want 2", len(preToolUse))
	}

	// First group: Bash matcher with 2 hooks
	group0 := preToolUse[0].(map[string]any)
	if group0["matcher"] != "Bash" {
		t.Errorf("first group matcher = %v, want Bash", group0["matcher"])
	}
	innerHooks0 := group0["hooks"].([]any)
	if len(innerHooks0) != 2 {
		t.Errorf("Bash group has %d hooks, want 2", len(innerHooks0))
	}
	hook0 := innerHooks0[0].(map[string]any)
	if hook0["type"] != "command" {
		t.Errorf("hook type = %v, want command", hook0["type"])
	}

	// Second group: no matcher with 1 hook
	group1 := preToolUse[1].(map[string]any)
	if _, hasMatcher := group1["matcher"]; hasMatcher {
		// matcher should be omitted (empty string)
		if group1["matcher"] != "" {
			t.Errorf("second group should have no matcher, got %v", group1["matcher"])
		}
	}

	// Check Stop
	stop, ok := hooksObj["Stop"].([]any)
	if !ok {
		t.Fatal("expected Stop array")
	}
	if len(stop) != 1 {
		t.Fatalf("Stop groups = %d, want 1", len(stop))
	}
}

func TestAnchorHookCommand(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"relative dot-slash", "./tools/hooks/x.sh", "$CLAUDE_PROJECT_DIR/tools/hooks/x.sh"},
		{"relative with args", "./tools/hooks/x.sh --flag a", "$CLAUDE_PROJECT_DIR/tools/hooks/x.sh --flag a"},
		{"absolute path untouched", "/usr/local/bin/x.sh", "/usr/local/bin/x.sh"},
		{"already anchored untouched", "$CLAUDE_PROJECT_DIR/x.sh", "$CLAUDE_PROJECT_DIR/x.sh"},
		{"path-style command untouched", "make build", "make build"},
		{"bare relative untouched", "tools/hooks/x.sh", "tools/hooks/x.sh"},
		{"parent relative untouched", "../x.sh", "../x.sh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := anchorHookCommand(tt.in); got != tt.want {
				t.Errorf("anchorHookCommand(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestClaudeHookAnchors: the same "./" command reaches a different root in
// each Claude hook file. The session file is read from the --plugin-dir
// plugin, where session assembly copies the script, so it anchors to
// ${CLAUDE_PLUGIN_ROOT} (#495). The settings file `ynh hook export` writes
// belongs to the project, so it anchors to $CLAUDE_PROJECT_DIR.
func TestClaudeHookAnchors(t *testing.T) {
	hooks := map[string][]plugin.HookEntry{
		"before_tool": {
			{Matcher: "Bash", Command: "./tools/hooks/guard.sh"},
		},
		"on_stop": {
			{Command: "make check"},
		},
	}
	session, err := (&Claude{}).GenerateHookConfig(hooks)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := ClaudeSettingsHooks(hooks)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"session", session[filepath.Join(".claude", "hooks", "hooks.json")], `"${CLAUDE_PLUGIN_ROOT}"/tools/hooks/guard.sh`},
		{"settings", settings, "$CLAUDE_PROJECT_DIR/tools/hooks/guard.sh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc struct {
				Hooks map[string][]struct {
					Hooks []struct {
						Command string `json:"command"`
					} `json:"hooks"`
				} `json:"hooks"`
			}
			if err := json.Unmarshal(tt.data, &doc); err != nil {
				t.Fatalf("invalid JSON: %v", err)
			}
			if got := doc.Hooks["PreToolUse"][0].Hooks[0].Command; got != tt.want {
				t.Errorf("relative command = %q, want %q", got, tt.want)
			}
			if got := doc.Hooks["Stop"][0].Hooks[0].Command; got != "make check" {
				t.Errorf("path-style command should be untouched: got %q", got)
			}
		})
	}
}

func TestClaudeSettingsHooks_NoClaudeEvents(t *testing.T) {
	data, err := ClaudeSettingsHooks(nil)
	if err != nil || data != nil {
		t.Errorf("ClaudeSettingsHooks(nil) = %q, %v; want nil, nil", data, err)
	}
}

func TestClaudeGenerateMCPConfig_NilServers(t *testing.T) {
	c := &Claude{}
	result, err := c.GenerateMCPConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != nil {
		t.Error("expected nil for nil servers")
	}
}

func TestClaudeGenerateMCPConfig_EmptyServers(t *testing.T) {
	c := &Claude{}
	result, err := c.GenerateMCPConfig(map[string]plugin.MCPServer{})
	if err != nil {
		t.Fatal(err)
	}
	if result != nil {
		t.Error("expected nil for empty servers")
	}
}

func TestClaudeGenerateMCPConfig_Passthrough(t *testing.T) {
	c := &Claude{}
	servers := map[string]plugin.MCPServer{
		"github": {
			Command: "npx",
			Args:    []string{"-y", "@modelcontextprotocol/server-github"},
			Env:     map[string]string{"GITHUB_TOKEN": "${GITHUB_TOKEN}"},
		},
	}

	result, err := c.GenerateMCPConfig(servers)
	if err != nil {
		t.Fatal(err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}

	data, ok := result[filepath.Join(".claude", ".mcp.json")]
	if !ok {
		t.Fatal("expected .claude/.mcp.json key")
	}

	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	mcpServers, ok := config["mcpServers"].(map[string]any)
	if !ok {
		t.Fatal("expected mcpServers object")
	}

	github, ok := mcpServers["github"].(map[string]any)
	if !ok {
		t.Fatal("expected github server object")
	}

	if github["command"] != "npx" {
		t.Errorf("command = %v, want npx", github["command"])
	}

	args, ok := github["args"].([]any)
	if !ok || len(args) != 2 {
		t.Errorf("args = %v, want [-y @modelcontextprotocol/server-github]", github["args"])
	}
}

func TestClaudeGenerateHookConfig_EventTranslation(t *testing.T) {
	c := &Claude{}
	hooks := map[string][]plugin.HookEntry{
		"before_tool":      {{Command: "cmd1"}},
		"after_tool":       {{Command: "cmd2"}},
		"before_prompt":    {{Command: "cmd3"}},
		"on_stop":          {{Command: "cmd4"}},
		"on_session_start": {{Command: "cmd5"}},
		"on_session_end":   {{Command: "cmd6"}},
	}

	result, err := c.GenerateHookConfig(hooks)
	if err != nil {
		t.Fatal(err)
	}
	data := result[filepath.Join(".claude", "hooks", "hooks.json")]

	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}

	hooksObj := settings["hooks"].(map[string]any)
	expectedEvents := []string{"PreToolUse", "PostToolUse", "UserPromptSubmit", "Stop", "SessionStart", "SessionEnd"}
	for _, event := range expectedEvents {
		if _, ok := hooksObj[event]; !ok {
			t.Errorf("missing event %s", event)
		}
	}
}

func TestClaudeApplyRuntimeInstructions(t *testing.T) {
	c := &Claude{}
	args, err := c.ApplyRuntimeInstructions(t.TempDir(), "PR #22 in eyelock/assistants")
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 2 {
		t.Fatalf("args = %v, want 2 elements", args)
	}
	if args[0] != "--append-system-prompt" {
		t.Errorf("args[0] = %q, want --append-system-prompt", args[0])
	}
	if args[1] != "PR #22 in eyelock/assistants" {
		t.Errorf("args[1] = %q, want PR #22 in eyelock/assistants", args[1])
	}
}

func TestClaudeIsolateMCP(t *testing.T) {
	withServers := t.TempDir()
	if err := os.MkdirAll(filepath.Join(withServers, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	mcpPath := filepath.Join(withServers, ".claude", ".mcp.json")
	if err := os.WriteFile(mcpPath, []byte(`{"mcpServers":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	noServers := t.TempDir()

	tests := []struct {
		name string
		dir  string
		want []string
	}{
		{"with servers", withServers, []string{"--strict-mcp-config", "--mcp-config=" + mcpPath}},
		{"without servers", noServers, []string{"--strict-mcp-config"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args, warnings := (&Claude{}).IsolateMCP(tt.dir)
			warning := firstMessage(warnings)
			if warning != "" {
				t.Errorf("unexpected warning %q", warning)
			}
			if !reflect.DeepEqual(args, tt.want) {
				t.Errorf("args = %v, want %v", args, tt.want)
			}
		})
	}
}

func TestClaudeSessionExists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := t.TempDir()
	dir := filepath.Join(home, ".claude", "projects", claudeProjectSlug(cwd))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "abc.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Claude{}
	for id, want := range map[string]bool{"abc": true, "nope": false, "": false, "..": false, "../abc": false} {
		if got := c.SessionExists(cwd, id); got != want {
			t.Errorf("SessionExists(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestClaudeSessionIDArgs(t *testing.T) {
	tests := []struct {
		name        string
		prompt      string
		interactive bool
		wantInitial string
		wantArgs    []string
	}{
		{"no prompt", "", false, "", []string{"--session-id", "u", "--x"}},
		{"one-shot", "hi", false, "", []string{"-p", "hi", "--session-id", "u", "--x"}},
		{"interactive", "hi", true, "hi", []string{"--session-id", "u", "--x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			initial, args := claudeSessionIDArgs("u", tt.prompt, tt.interactive, []string{"--x"})
			if initial != tt.wantInitial || !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("got %q %q", initial, args)
			}
		})
	}
}

// Isolation arguments ride after a positional prompt and a non-interactive -p
// prompt: the "=" spelling keeps variadic --mcp-config from swallowing them,
// and without isolation the argv is unchanged.
func TestBuildClaudeArgs_Isolation(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	mcpPath := filepath.Join(dir, ".claude", ".mcp.json")
	if err := os.WriteFile(mcpPath, []byte(`{"mcpServers":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	pluginDir := filepath.Join(dir, ".claude")

	plain := buildClaudeArgs(dir, "hello", nil)
	wantPlain := []string{"claude", "hello", "--plugin-dir", pluginDir}
	wantPlain = append(wantPlain, ClaudeRunDirReadArgs(dir)...)
	if !reflect.DeepEqual(plain, wantPlain) {
		t.Errorf("plain argv = %v, want %v", plain, wantPlain)
	}

	iso, _ := (&Claude{}).IsolateMCP(dir)
	got := buildClaudeArgs(dir, "hello", iso)
	wantIso := []string{"claude", "hello", "--plugin-dir", pluginDir}
	wantIso = append(wantIso, ClaudeRunDirReadArgs(dir)...)
	wantIso = append(wantIso, "--strict-mcp-config", "--mcp-config="+mcpPath)
	if !reflect.DeepEqual(got, wantIso) {
		t.Errorf("isolated argv = %v, want %v", got, wantIso)
	}
}

// Delegates that declare MCP servers reach the CLI as --agents, because Claude
// ignores the field in a plugin's agents.
func TestBuildClaudeArgs_DelegateAgents(t *testing.T) {
	dir := t.TempDir()
	if args := buildClaudeArgs(dir, "", nil); slices.Contains(args, "--agents") {
		t.Errorf("no launch file, no --agents: %v", args)
	}
	if err := os.WriteFile(filepath.Join(dir, ClaudeDelegateAgentsFile), []byte(`{"probe":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	args := buildClaudeArgs(dir, "", nil)
	i := slices.Index(args, "--agents")
	if i < 0 || args[i+1] != `{"probe":{}}` {
		t.Errorf("--agents missing or wrong: %v", args)
	}
}

// The plugin ynh hands to --plugin-dir is <run>/.claude, so its manifest must
// be inside it: a plugin with none is named after the directory, and every MCP
// tool came out as plugin:.claude:<server>.
func TestClaudeGenerateSessionPluginManifest(t *testing.T) {
	run := t.TempDir()
	files, err := (&Claude{}).GenerateSessionPluginManifest(&plugin.HarnessJSON{Name: "myharness", Version: "1.0.0"}, run)
	if err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join(".claude", ".claude-plugin", "plugin.json")
	data, ok := files[rel]
	if !ok || len(files) != 1 {
		t.Fatalf("files = %v, want only %s", files, rel)
	}
	var got struct {
		Name       string `json:"name"`
		Hooks      string `json:"hooks"`
		MCPServers string `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "myharness" || got.Hooks != "" || got.MCPServers != "" {
		t.Errorf("manifest = %+v", got)
	}
	var _ SessionPluginNamer = &Claude{}
}

func TestClaudeRunDirReadArgs(t *testing.T) {
	dir := t.TempDir()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "run")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("symlinks unavailable")
	}
	got := ClaudeRunDirReadArgs(link)
	want := "--allowedTools=Read(/" + link + "/**),Read(/" + real + "/**)"
	if len(got) != 1 || got[0] != want {
		t.Errorf("got %v, want [%s]", got, want)
	}
	for _, a := range buildClaudeArgs(link, "", nil) {
		if a == "--add-dir" {
			t.Error("the run dir must not be passed with --add-dir (ynh #898)")
		}
	}
}

func TestClaudeRunDirReadArgs_RelativePathIsMadeAbsolute(t *testing.T) {
	got := ClaudeRunDirReadArgs("rel/dir")[0]
	if !strings.HasPrefix(got, "--allowedTools=Read(//") || strings.Contains(got, "Read(/rel") {
		t.Errorf("relative path not made absolute: %s", got)
	}
}

// The launch file names the run directory by a token, which the --agents
// argument resolves to the directory the CLI is launched from (ynh #1186). In a
// headersHelper, which quotes the path in single quotes, a quote in the path
// is escaped for the shell.
func TestClaudeDelegateAgentArgs_ResolvesRunDirToken(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "it's <run>")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := ClaudeRunDirToken + "/delegates/probe/.env.ynh"
	launch := `{"probe":{"mcpServers":[{"local":{"command":"ynh","args":["mcp-exec","--env-file","` + file + `","--","x"]}},` +
		`{"docs":{"headersHelper":"ynh mcp-headers --env-file '` + file + `' -- 'A: b'"}}]}}`
	if err := os.WriteFile(filepath.Join(dir, ClaudeDelegateAgentsFile), []byte(launch), 0o600); err != nil {
		t.Fatal(err)
	}
	args := ClaudeDelegateAgentArgs(dir)
	if len(args) != 2 || args[0] != "--agents" {
		t.Fatalf("args = %v", args)
	}
	var defs map[string]struct {
		MCPServers []map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(args[1]), &defs); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(dir, "delegates", "probe", ".env.ynh")
	servers := defs["probe"].MCPServers
	if got := servers[0]["local"]["args"].([]any)[2]; got != abs {
		t.Errorf("--env-file = %v, want %s", got, abs)
	}
	wantHelper := "ynh mcp-headers --env-file '" + strings.ReplaceAll(filepath.Join(dir, "delegates", "probe"), "'", `'\''`) + "/.env.ynh' -- 'A: b'"
	if got := servers[1]["docs"]["headersHelper"]; got != wantHelper {
		t.Errorf("headersHelper = %v, want %s", got, wantHelper)
	}
	if strings.Contains(args[1], ClaudeRunDirToken) || strings.Contains(args[1], "\\"+"u003c") {
		t.Errorf("token left or '<' escaped: %s", args[1])
	}
}

// Only the two --env-file positions ynh writes resolve. The same text in a
// delegate's description or prompt, or in a server's own command, args, env,
// url or headers, is the delegate's and reaches --agents as written.
func TestClaudeDelegateAgentArgs_LeavesDelegateTextWithTheTokenAlone(t *testing.T) {
	dir := t.TempDir()
	tok := ClaudeRunDirToken
	file := tok + "/delegates/probe/.env.ynh"
	launch := map[string]any{"probe": map[string]any{
		"description": "documents " + tok,
		"prompt":      "ynh writes " + tok + "/x into the launch file",
		"mcpServers": []any{
			map[string]any{"local": map[string]any{"command": "ynh", "args": []any{"mcp-exec", "--env-file", file, "--", "run", "--cfg", tok + "/own.json"}}},
			map[string]any{"plain": map[string]any{
				"command": tok + "/bin/server", "args": []any{"--root", tok},
				"env": map[string]any{"HOME": tok},
			}},
			map[string]any{"docs": map[string]any{
				"url": "https://example.test/" + tok, "headers": map[string]any{"X": tok},
				"headersHelper": "ynh mcp-headers --env-file '" + file + "' -- 'A: " + tok + "'",
			}},
		},
	}}
	data, err := json.Marshal(launch)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ClaudeDelegateAgentsFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	args := ClaudeDelegateAgentArgs(dir)
	if len(args) != 2 {
		t.Fatalf("args = %v", args)
	}
	var defs map[string]struct {
		Description string                      `json:"description"`
		Prompt      string                      `json:"prompt"`
		MCPServers  []map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(args[1]), &defs); err != nil {
		t.Fatal(err)
	}
	d := defs["probe"]
	if d.Description != "documents "+tok || d.Prompt != "ynh writes "+tok+"/x into the launch file" {
		t.Errorf("description or prompt rewritten: %q, %q", d.Description, d.Prompt)
	}
	abs := filepath.Join(dir, "delegates", "probe", ".env.ynh")
	local := d.MCPServers[0]["local"]["args"].([]any)
	if local[2] != abs || local[6] != tok+"/own.json" {
		t.Errorf("only the --env-file operand resolves: %v", local)
	}
	plain := d.MCPServers[1]["plain"]
	if plain["command"] != tok+"/bin/server" || plain["args"].([]any)[1] != tok || plain["env"].(map[string]any)["HOME"] != tok {
		t.Errorf("an unwrapped server is rewritten: %v", plain)
	}
	docs := d.MCPServers[2]["docs"]
	if docs["url"] != "https://example.test/"+tok || docs["headers"].(map[string]any)["X"] != tok {
		t.Errorf("a server's url or headers are rewritten: %v", docs)
	}
	if want := "ynh mcp-headers --env-file '" + abs + "' -- 'A: " + tok + "'"; docs["headersHelper"] != want {
		t.Errorf("headersHelper = %v, want %s", docs["headersHelper"], want)
	}
}

// A launch file whose only token is the delegate's own is passed through as
// it is, byte for byte.
func TestClaudeDelegateAgentArgs_NoRunDirPositionPassesTheFileThrough(t *testing.T) {
	dir := t.TempDir()
	launch := `{"probe":{"description":"d","prompt":"` + ClaudeRunDirToken + `"}}`
	if err := os.WriteFile(filepath.Join(dir, ClaudeDelegateAgentsFile), []byte(launch), 0o600); err != nil {
		t.Fatal(err)
	}
	if args := ClaudeDelegateAgentArgs(dir); len(args) != 2 || args[1] != launch {
		t.Errorf("args = %v", args)
	}
}
