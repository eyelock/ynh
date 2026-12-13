package vendor

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

func TestToolDenyArgs(t *testing.T) {
	cases := []struct {
		vendor string
		deny   []string
		args   []string
		env    string
		gaps   int
	}{
		{"claude", []string{"Agent", "Bash(git push:*)"}, []string{"--disallowedTools=Agent,Bash(git push:*)"}, "", 0},
		{"copilot", []string{"Bash", "mcp__srv__t", "Agent"}, []string{"--deny-tool", "shell", "--deny-tool", "srv(t)"}, "", 1},
		{"opencode", []string{"Agent", "Task", "Edit"}, []string{"--standalone"}, `OPENCODE_CONFIG_CONTENT={"permission":{"edit":"deny","task":"deny"}}`, 0},
		{"opencode", []string{"mcp__s__t"}, nil, "", 1},
		{"codex", []string{"Agent"}, nil, "", 1},
		{"codex", []string{"Bash", "Bash(git push:*)", "Agent"}, []string{"--disable", "shell_tool"}, "", 1},
		{"cursor", []string{"Agent"}, nil, "", 1},
	}
	for _, c := range cases {
		d, err := ToolDenyArgs(c.vendor, c.deny)
		if err != nil {
			t.Fatalf("%s: %v", c.vendor, err)
		}
		if !reflect.DeepEqual(d.Args, c.args) {
			t.Errorf("%s args = %q, want %q", c.vendor, d.Args, c.args)
		}
		if got := strings.Join(d.Env, ""); got != c.env {
			t.Errorf("%s env = %q, want %q", c.vendor, got, c.env)
		}
		if len(d.Unsupported) != c.gaps {
			t.Errorf("%s gaps = %v, want %d", c.vendor, d.Unsupported, c.gaps)
		}
	}
}

func TestToolDenyArgs_EveryVendorDecides(t *testing.T) {
	for name := range registry {
		if _, err := ToolDenyArgs(name, []string{"Agent"}); err != nil {
			t.Errorf("%s: no tool deny declaration: %v", name, err)
		}
	}
	if _, err := ToolDenyArgs("nope", []string{"Agent"}); !errors.Is(err, ErrUnknownVendor) {
		t.Errorf("unknown vendor: %v", err)
	}
	if d, err := ToolDenyArgs("nope", nil); err != nil || len(d.Args) != 0 {
		t.Errorf("empty deny must be a no-op, got %v %v", d, err)
	}
}

func TestCopilotMCPDocument_ToolAllow(t *testing.T) {
	doc, err := copilotMCPDocument(map[string]plugin.MCPServer{
		"gh": {URL: "https://x.invalid", Tools: &plugin.MCPToolFilter{Allow: []string{"get_issue"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `"get_issue"`) || strings.Contains(string(doc), `"*"`) {
		t.Errorf("doc = %s", doc)
	}
}
