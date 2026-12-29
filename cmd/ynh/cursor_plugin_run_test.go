package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writePluginHarness is a harness with each thing a person's own Cursor run
// carries: instructions, an always-applied rule, a rule with globs, a skill,
// hooks and an MCP server.
func writePluginHarness(t *testing.T, dir string) {
	t.Helper()
	files := map[string]string{
		".agents/harness/plugin.json": `{"name":"plug","version":"0.1.0","default_vendor":"cursor",
			"hooks":{"before_tool":[{"command":"./guard.sh","matcher":"Write"}],"on_session_start":[{"command":"echo hi"}]},
			"mcp_servers":{"probe":{"command":"probe-server"}}}`,
		"AGENTS.md":             "INSTRUCTIONS-LINE\n",
		"rules/always.md":       "ALWAYS-LINE\n",
		"rules/scoped.md":       "---\nglobs: \"*.go\"\n---\nSCOPED-LINE\n",
		"skills/hello/SKILL.md": "---\nname: hello\ndescription: A trivial skill.\n---\n\n# hello\n",
		"guard.sh":              "#!/bin/sh\n",
	}
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// stubCursorAgent puts an "agent" on PATH that writes its arguments, one per
// line, to the returned file.
func stubCursorAgent(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	out := filepath.Join(t.TempDir(), "argv")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + out + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "agent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return out
}

func stubArgv(t *testing.T, out string) []string {
	t.Helper()
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(out)
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// A person's own Cursor run passes the harness as a plugin in the snapshot and
// writes nothing into the project; the instructions, the per-run instructions
// and the always-applied rule go in through ynh's own sessionStart hook, first,
// and each harness hook runs in the project (ynh #1295).
func TestCursorOwnRunCarriesTheHarnessAsAPlugin(t *testing.T) {
	isolateRun(t)
	stubCursorTrust(t, nil)
	out := stubCursorAgent(t)
	dir := filepath.Join(t.TempDir(), "plug")
	writePluginHarness(t, dir)
	project := t.TempDir()
	t.Chdir(project)

	if err := cmdRun([]string{dir, "-v", "cursor", "--trust", "--instructions", "PER-RUN-LINE", "--", "hi"}); err != nil {
		t.Fatal(err)
	}
	argv := stubArgv(t, out)
	i := slices.Index(argv, "--plugin-dir")
	if i < 0 || i+1 >= len(argv) {
		t.Fatalf("no --plugin-dir in %q", argv)
	}
	root := argv[i+1]
	if entries, _ := os.ReadDir(project); len(entries) != 0 {
		t.Errorf("the run wrote into the project: %v", entries)
	}

	var manifest struct{ Name, Hooks string }
	readJSONFile(t, filepath.Join(root, ".cursor-plugin", "plugin.json"), &manifest)
	if manifest.Name != "plug" || manifest.Hooks != "./hooks/cursor.json" {
		t.Errorf("manifest = %+v", manifest)
	}

	var doc struct {
		Hooks map[string][]struct{ Command, Matcher string }
	}
	readJSONFile(t, filepath.Join(root, "hooks", "cursor.json"), &doc)
	start := doc.Hooks["sessionStart"]
	if len(start) != 2 || start[0].Command != `cat "${CURSOR_PLUGIN_ROOT}"/hooks/ynh-session-context.json` {
		t.Fatalf("sessionStart = %+v", start)
	}
	if want := `cd "$CURSOR_PROJECT_DIR" && sh "${CURSOR_PLUGIN_ROOT}"/hooks/ynh-session-context.sh additional_context 'echo hi'`; start[1].Command != want {
		t.Errorf("harness sessionStart = %q, want %q", start[1].Command, want)
	}
	pre := doc.Hooks["preToolUse"]
	if len(pre) != 1 || pre[0].Command != `cd "$CURSOR_PROJECT_DIR" && "${CURSOR_PLUGIN_ROOT}"/guard.sh` || pre[0].Matcher != "Write" {
		t.Errorf("preToolUse = %+v", pre)
	}

	var ctx struct {
		Text string `json:"additional_context"`
	}
	readJSONFile(t, filepath.Join(root, "hooks", "ynh-session-context.json"), &ctx)
	for _, want := range []string{"INSTRUCTIONS-LINE", "PER-RUN-LINE", "## Rule: always", "ALWAYS-LINE"} {
		if !strings.Contains(ctx.Text, want) {
			t.Errorf("context lacks %q: %q", want, ctx.Text)
		}
	}
	if strings.Contains(ctx.Text, "SCOPED-LINE") {
		t.Errorf("a rule with globs is in the context: %q", ctx.Text)
	}
	for rel, want := range map[string]bool{
		"rules/always.mdc": false, "rules/scoped.mdc": true, "skills/hello/SKILL.md": true,
		"guard.sh": true, "mcp.json": true, "hooks/ynh-session-context.sh": true,
	} {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		if (err == nil) != want {
			t.Errorf("%s present = %v, want %v", rel, err == nil, want)
		}
	}
}

// No Cursor session in a folder is ever passed --trust or --approve-mcps, not
// even for a harness the person accepted: both are the person's to answer
// (ynh #1295, #1149).
func TestCursorSessionInAFolderNeverTrustsOrApproves(t *testing.T) {
	isolateRun(t)
	stubCursorTrust(t, nil)
	out := stubCursorAgent(t)
	dir := filepath.Join(t.TempDir(), "plug")
	writePluginHarness(t, dir)
	if err := cmdInstall([]string{dir, "--trust"}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())

	for name, args := range map[string][]string{
		"interactive":         nil,
		"one-shot":            {"--", "hi"},
		"one-shot at all":     {"--auto-approve", "all", "--", "hi"},
		"prompt then stay":    {"--interactive", "--", "hi"},
		"resume":              {"--resume=abc"},
		"resume with prompt":  {"--resume=abc", "--", "hi"},
		"folder run, trusted": {"--trust", "--", "hi"},
	} {
		t.Run(name, func(t *testing.T) {
			ref := "local/plug"
			if name == "folder run, trusted" {
				ref = dir
			}
			if err := cmdRun(append([]string{ref, "-v", "cursor"}, args...)); err != nil {
				t.Fatal(err)
			}
			argv := stubArgv(t, out)
			if !slices.Contains(argv, "--plugin-dir") {
				t.Errorf("no --plugin-dir in %q", argv)
			}
			for _, a := range argv {
				if a == "--trust" || a == "--approve-mcps" {
					t.Errorf("%s was passed: %q", a, argv)
				}
			}
		})
	}
}

func readJSONFile(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
