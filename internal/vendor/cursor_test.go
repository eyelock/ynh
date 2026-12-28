package vendor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/eyelock/ynh/internal/plugin"
)

func TestCursorTransformArtifact_RulesRenamedToMdc(t *testing.T) {
	c := &Cursor{}
	newName, newData, _ := c.TransformArtifact("rules", "artifact-authoring.md", []byte("be specific"))

	if newName != "artifact-authoring.mdc" {
		t.Errorf("newName = %q, want artifact-authoring.mdc", newName)
	}
	if !strings.Contains(string(newData), "be specific") {
		t.Errorf("transformed content missing original body: %q", string(newData))
	}
}

func TestCursorTransformArtifact_FrontmatterShape(t *testing.T) {
	c := &Cursor{}
	_, newData, _ := c.TransformArtifact("rules", "artifact-authoring.md", []byte("body text"))

	want := "---\ndescription: \"Artifact Authoring\"\nalwaysApply: true\n---\n\nbody text"
	if string(newData) != want {
		t.Errorf("frontmatter mismatch:\ngot:  %q\nwant: %q", string(newData), want)
	}
}

func TestCursorTransformArtifact_NonRulesPassthrough(t *testing.T) {
	c := &Cursor{}
	data := []byte("skill content")
	newName, newData, _ := c.TransformArtifact("skills", "SKILL.md", data)

	if newName != "SKILL.md" {
		t.Errorf("newName = %q, want unchanged SKILL.md", newName)
	}
	if string(newData) != "skill content" {
		t.Errorf("content should pass through unchanged, got %q", string(newData))
	}
}

func TestCursorTransformArtifact_NonMdRulesPassthrough(t *testing.T) {
	c := &Cursor{}
	newName, newData, _ := c.TransformArtifact("rules", "already.mdc", []byte("body"))

	if newName != "already.mdc" || string(newData) != "body" {
		t.Errorf("expected passthrough for non-.md rule, got name=%q data=%q", newName, newData)
	}
}

func TestCursorGenerateHookConfig_NilHooks(t *testing.T) {
	c := &Cursor{}
	result, err := c.GenerateHookConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != nil {
		t.Error("expected nil for nil hooks")
	}
}

func TestCursorGenerateHookConfig_FlatFormat(t *testing.T) {
	c := &Cursor{}
	hooks := map[string][]plugin.HookEntry{
		"before_tool": {
			{Matcher: "Bash", Command: "echo before bash"},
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

	data, ok := result[filepath.Join(".cursor", "hooks.json")]
	if !ok {
		t.Fatal("expected .cursor/hooks.json key")
	}

	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	// Check version field
	version, ok := config["version"].(float64)
	if !ok || version != 1 {
		t.Errorf("version = %v, want 1", config["version"])
	}

	hooksObj, ok := config["hooks"].(map[string]any)
	if !ok {
		t.Fatal("expected hooks object")
	}

	// Check preToolUse (flat, no nesting; matcher kept, tool events only)
	beforeShell, ok := hooksObj["preToolUse"].([]any)
	if !ok {
		t.Fatal("expected preToolUse array")
	}
	if len(beforeShell) != 2 {
		t.Fatalf("preToolUse entries = %d, want 2", len(beforeShell))
	}

	entry0 := beforeShell[0].(map[string]any)
	if entry0["matcher"] != "Bash" {
		t.Errorf("matcher = %v, want Bash (preToolUse takes a matcher)", entry0["matcher"])
	}
	if _, hasMatcher := beforeShell[1].(map[string]any)["matcher"]; hasMatcher {
		t.Error("an entry without a matcher must not carry one")
	}
	if entry0["command"] != "echo before bash" {
		t.Errorf("command = %v, want 'echo before bash'", entry0["command"])
	}

	// Check stop
	stop, ok := hooksObj["stop"].([]any)
	if !ok {
		t.Fatal("expected stop array")
	}
	if len(stop) != 1 {
		t.Fatalf("stop entries = %d, want 1", len(stop))
	}
}

func TestCursorGenerateMCPConfig_NilServers(t *testing.T) {
	c := &Cursor{}
	result, err := c.GenerateMCPConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != nil {
		t.Error("expected nil for nil servers")
	}
}

func TestCursorGenerateMCPConfig_Format(t *testing.T) {
	c := &Cursor{}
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

	data, ok := result[filepath.Join(".cursor", "mcp.json")]
	if !ok {
		t.Fatal("expected .cursor/mcp.json key")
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
}

// TestCursorMCPConfigPaths locks which file each Cursor MCP generator writes
// (#470). A project session reads only .cursor/mcp.json
// (cursor.com/docs/context/mcp), so the assembly for `ynh run` and
// `ynd preview` must not also carry a root mcp.json that nothing reads. A
// Cursor plugin discovers mcp.json at its root
// (cursor.com/docs/reference/plugins), so an export carries that one alone.
func TestCursorMCPConfigPaths(t *testing.T) {
	servers := map[string]plugin.MCPServer{"github": {Command: "npx"}}
	c := &Cursor{}
	tests := []struct {
		name string
		gen  func(map[string]plugin.MCPServer) (map[string][]byte, error)
		want string
	}{
		{name: "project assembly", gen: c.GenerateMCPConfig, want: filepath.Join(".cursor", "mcp.json")},
		{name: "plugin export", gen: c.GeneratePluginMCPConfig, want: "mcp.json"},
	}
	docs := map[string]string{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := tt.gen(servers)
			if err != nil {
				t.Fatal(err)
			}
			if len(result) != 1 {
				t.Fatalf("expected exactly one file %s, got %v", tt.want, keysOf(result))
			}
			data, ok := result[tt.want]
			if !ok {
				t.Fatalf("expected %s, got %v", tt.want, keysOf(result))
			}
			if !strings.Contains(string(data), `"mcpServers"`) || !strings.Contains(string(data), `"npx"`) {
				t.Errorf("unexpected %s content:\n%s", tt.want, data)
			}
			docs[tt.name] = string(data)
		})
	}
	// Only the path differs, and the session variable a session ynh starts
	// names for its servers (ynr ADR-006).
	ref := `"YNR_RESOURCE_ATTRIBUTES": "${env:YNR_RESOURCE_ATTRIBUTES}"`
	if !strings.Contains(docs["project assembly"], ref) || strings.Contains(docs["plugin export"], "YNR_") {
		t.Errorf("session variable:\n%s\n---\n%s", docs["project assembly"], docs["plugin export"])
	}
	var project, export map[string]map[string]map[string]any
	for doc, into := range map[string]*map[string]map[string]map[string]any{"project assembly": &project, "plugin export": &export} {
		if err := json.Unmarshal([]byte(docs[doc]), into); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range project["mcpServers"] {
		delete(s, "env")
	}
	for _, s := range export["mcpServers"] {
		delete(s, "env")
	}
	if !reflect.DeepEqual(project, export) {
		t.Errorf("project and plugin MCP documents differ:\n%s\n---\n%s", docs["project assembly"], docs["plugin export"])
	}
}

func TestCursorGeneratePluginMCPConfig_NoServers(t *testing.T) {
	c := &Cursor{}
	for _, servers := range []map[string]plugin.MCPServer{nil, {}} {
		result, err := c.GeneratePluginMCPConfig(servers)
		if err != nil {
			t.Fatal(err)
		}
		if result != nil {
			t.Errorf("expected nil, got %v", keysOf(result))
		}
	}
}

func TestCursorGenerateHookConfig_EventTranslation(t *testing.T) {
	c := &Cursor{}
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
	data := result[filepath.Join(".cursor", "hooks.json")]

	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}

	hooksObj := config["hooks"].(map[string]any)
	expectedEvents := []string{"preToolUse", "postToolUse", "beforeSubmitPrompt", "stop", "sessionStart", "sessionEnd"}
	for _, event := range expectedEvents {
		if _, ok := hooksObj[event]; !ok {
			t.Errorf("missing event %s", event)
		}
	}
}

func TestCursorApplyRuntimeInstructions(t *testing.T) {
	runDir := t.TempDir()
	existing := "harness instructions"
	if err := os.WriteFile(filepath.Join(runDir, ".cursorrules"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	c := &Cursor{}
	args, err := c.ApplyRuntimeInstructions(runDir, "PR #22 in eyelock/assistants")
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 0 {
		t.Errorf("args = %v, want empty (Cursor uses file injection)", args)
	}

	data, err := os.ReadFile(filepath.Join(runDir, ".cursorrules"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.HasPrefix(content, existing) {
		t.Errorf(".cursorrules does not start with original content")
	}
	if !strings.Contains(content, "PR #22 in eyelock/assistants") {
		t.Errorf(".cursorrules missing injected instructions: %q", content)
	}
}

func TestCursorApplyRuntimeInstructions_NoExistingFile(t *testing.T) {
	runDir := t.TempDir()

	c := &Cursor{}
	args, err := c.ApplyRuntimeInstructions(runDir, "PR #22")
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 0 {
		t.Errorf("args = %v, want empty", args)
	}

	data, err := os.ReadFile(filepath.Join(runDir, ".cursorrules"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "PR #22") {
		t.Errorf(".cursorrules missing injected instructions")
	}
}

// A source rule that carries its own frontmatter must come out with exactly
// one block: Cursor's fields merged from the source's, never two (#532).
func TestCursorTransformArtifact_MergesSourceFrontmatter(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "no frontmatter keeps the defaults",
			src:  "Never deploy on Friday.\n",
			want: "---\ndescription: \"Safety\"\nalwaysApply: true\n---\n\nNever deploy on Friday.\n",
		},
		{
			name: "description replaces the humanised name, name is dropped",
			src:  "---\nname: safety\ndescription: Production safety rules\n---\n\nNever deploy on Friday.\n",
			want: "---\ndescription: \"Production safety rules\"\nalwaysApply: true\n---\n\nNever deploy on Friday.\n",
		},
		{
			name: "quoted description is unquoted",
			src:  "---\ndescription: \"Safety: production\"\n---\nbody\n",
			want: "---\ndescription: \"Safety: production\"\nalwaysApply: true\n---\n\nbody\n",
		},
		{
			name: "folded description becomes one line",
			src:  "---\ndescription: >\n  Production\n  safety rules\n---\nbody\n",
			want: "---\ndescription: \"Production safety rules\"\nalwaysApply: true\n---\n\nbody\n",
		},
		{
			name: "empty frontmatter keeps the defaults and is removed",
			src:  "---\n---\nbody\n",
			want: "---\ndescription: \"Safety\"\nalwaysApply: true\n---\n\nbody\n",
		},
		{
			name: "Claude paths block list becomes scoped globs",
			src:  "---\npaths:\n  - \"src/**/*.ts\"\n  - lib/**\n---\nbody\n",
			want: "---\ndescription: \"Safety\"\nglobs: \"src/**/*.ts,lib/**\"\nalwaysApply: false\n---\n\nbody\n",
		},
		{
			name: "paths flow list keeps braces whole",
			src:  "---\npaths: [\"src/**/*.{ts,tsx}\", docs/**]\n---\nbody\n",
			want: "---\ndescription: \"Safety\"\nglobs: \"src/**/*.{ts,tsx},docs/**\"\nalwaysApply: false\n---\n\nbody\n",
		},
		{
			name: "Cursor globs scalar passes through verbatim and wins over paths",
			src:  "---\npaths:\n  - other/**\nglobs: src/**/*.{ts,tsx},lib/**\n---\nbody\n",
			want: "---\ndescription: \"Safety\"\nglobs: \"src/**/*.{ts,tsx},lib/**\"\nalwaysApply: false\n---\n\nbody\n",
		},
		{
			name: "explicit alwaysApply is honoured",
			src:  "---\nglobs: \"src/**\"\nalwaysApply: true\n---\nbody\n",
			want: "---\ndescription: \"Safety\"\nglobs: \"src/**\"\nalwaysApply: true\n---\n\nbody\n",
		},
		{
			name: "explicit alwaysApply false without globs",
			src:  "---\ndescription: Use when deploying\nalwaysApply: false\n---\nbody\n",
			want: "---\ndescription: \"Use when deploying\"\nalwaysApply: false\n---\n\nbody\n",
		},
		{
			name: "unparseable alwaysApply falls back to the default",
			src:  "---\nalwaysApply: sometimes\n---\nbody\n",
			want: "---\ndescription: \"Safety\"\nalwaysApply: true\n---\n\nbody\n",
		},
		{
			name: "malformed lines inside a closed block are skipped",
			src:  "---\nnot yaml at all\n: no key\ndescription: Kept\n---\nbody\n",
			want: "---\ndescription: \"Kept\"\nalwaysApply: true\n---\n\nbody\n",
		},
		{
			name: "unclosed block is body, not frontmatter",
			src:  "---\ndescription: never closed\nbody\n",
			want: "---\ndescription: \"Safety\"\nalwaysApply: true\n---\n\n---\ndescription: never closed\nbody\n",
		},
		{
			name: "CRLF and BOM are recognised",
			src:  "\ufeff---\r\ndescription: Windows rule\r\n---\r\nbody\r\n",
			want: "---\ndescription: \"Windows rule\"\nalwaysApply: true\n---\n\nbody\r\n",
		},
		{
			name: "a thematic break later in the body is left alone",
			src:  "intro\n\n---\n\nmore\n",
			want: "---\ndescription: \"Safety\"\nalwaysApply: true\n---\n\nintro\n\n---\n\nmore\n",
		},
	}
	c := &Cursor{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, got, _ := c.TransformArtifact("rules", "safety.md", []byte(tt.src))
			if name != "safety.mdc" {
				t.Errorf("name = %q, want safety.mdc", name)
			}
			if string(got) != tt.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tt.want)
			}
			if n := strings.Count(string(got), "alwaysApply:"); n != 1 {
				t.Errorf("want exactly one frontmatter block, alwaysApply appears %d times:\n%s", n, got)
			}
		})
	}
}

// TestCursorRule_DescriptionRoundTrips guards #756: a rule description with
// YAML syntax in it must survive as the same string through a YAML parser.
func TestCursorRule_DescriptionRoundTrips(t *testing.T) {
	for _, desc := range []string{
		"Use when reviewing: one PR at a time",
		"Fast # not a comment",
		`"Quoted" at the start`,
		"plain description",
	} {
		t.Run(desc, func(t *testing.T) {
			src := "---\ndescription: " + strconv.Quote(desc) + "\n---\n\nBody.\n"
			out := string(cursorRule("my-rule", []byte(src)))
			rest, _ := strings.CutPrefix(out, "---\n")
			block, _, ok := strings.Cut(rest, "\n---\n")
			if !ok {
				t.Fatalf("unclosed frontmatter: %q", out)
			}
			var fm map[string]any
			if err := yaml.Unmarshal([]byte(block), &fm); err != nil {
				t.Fatalf("frontmatter does not parse: %v\n%s", err, block)
			}
			if fm["description"] != desc {
				t.Errorf("description = %#v, want %q", fm["description"], desc)
			}
		})
	}
}

// TestCursorRuleGlobsParseAsYAML pins #769: globs that start with `*` or `{`
// are not valid unquoted YAML, so the frontmatter must parse and give the
// comma-joined globs back as one string.
func TestCursorRuleGlobsParseAsYAML(t *testing.T) {
	for _, globs := range []string{"**/*.ts,lib/**", "*.md", "{a,b}/*.ts", "src/**/*.ts"} {
		out := string(cursorRule("safety", []byte("---\nglobs: "+strconv.Quote(globs)+"\n---\nbody\n")))
		block := strings.TrimPrefix(out, "---\n")
		block = block[:strings.Index(block, "\n---\n")]
		var fm map[string]any
		if err := yaml.Unmarshal([]byte(block), &fm); err != nil {
			t.Fatalf("globs %q: frontmatter does not parse as YAML: %v\n%s", globs, err, out)
		}
		if fm["globs"] != globs {
			t.Errorf("globs %q: parsed back as %#v", globs, fm["globs"])
		}
	}
}
