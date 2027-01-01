package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

func TestLoadRefusesMCPTypeMismatch(t *testing.T) {
	tests := []struct {
		name    string
		fields  string // the manifest's fields after name and version
		mcpJSON string
		want    string // "" when the harness loads
	}{
		{name: "sse with command", fields: `"mcp_servers":{"a":{"type":"sse","command":"p"}}`,
			want: "mcp_servers.a: type sse requires url"},
		{name: "streamable-http with command", fields: `"mcp_servers":{"a":{"type":"streamable-http","command":"p"}}`,
			want: "type streamable-http requires url"},
		{name: "stdio with url", fields: `"mcp_servers":{"a":{"type":"stdio","url":"http://x"}}`,
			want: "type stdio requires command"},
		{name: "agreeing", fields: `"mcp_servers":{"a":{"type":"stdio","command":"p"},"b":{"type":"sse","url":"http://x"},"c":{"command":"p"}}`},
		{name: "mcp.json", mcpJSON: `{"mcpServers":{"a":{"type":"http","command":"p"}}}`,
			want: "type streamable-http requires url"},
		{name: "profile retypes a server", fields: `"mcp_servers":{"a":{"command":"p"}},"profiles":{"r":{"mcp_servers":{"a":{"type":"sse"}}}}`,
			want: `profile "r": mcp_servers.a: type sse requires url`},
		{name: "profile's own server", fields: `"profiles":{"r":{"mcp_servers":{"a":{"type":"stdio","url":"http://x"}}}}`,
			want: `profile "r": mcp_servers.a: type stdio requires command`},
		{name: "profile retypes a mcp.json server", fields: `"profiles":{"r":{"mcp_servers":{"a":{"type":"sse"}}}}`,
			mcpJSON: `{"mcpServers":{"a":{"command":"p"}}}`, want: `profile "r"`},
		{name: "profile narrows tools and removes", fields: `"mcp_servers":{"a":{"command":"p"},"b":{"command":"p"}},"profiles":{"r":{"mcp_servers":{"a":{"tools":{"deny":["t"]}},"b":null}}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			manifest := `{"name":"h","version":"1"`
			if tt.fields != "" {
				manifest += "," + tt.fields
			}
			path := plugin.PluginPath(dir)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(manifest+"}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if tt.mcpJSON != "" {
				if err := os.WriteFile(filepath.Join(dir, plugin.MCPJSONFile), []byte(tt.mcpJSON), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			_, err := LoadDir(dir)
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("LoadDir: %v", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Fatalf("LoadDir error = %v, want %q", err, tt.want)
			}

			// --harness-file loads the manifest alone, with no .mcp.json.
			if tt.mcpJSON != "" {
				return
			}
			_, err = LoadFile(path)
			if (err != nil) != (tt.want != "") {
				t.Fatalf("LoadFile error = %v, want %q", err, tt.want)
			}
		})
	}
}
