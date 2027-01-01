package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/warn"
)

func TestLoadDir_MCPJSONWarning(t *testing.T) {
	const inline = `,"mcp_servers":{"mine":{"command":"run-it"}}`
	tests := []struct {
		name     string
		manifest string
		mcpJSON  string
		want     string // in the warning; empty means no warning
	}{
		{name: "not JSON", mcpJSON: `{"mcpServers": {`, want: "unexpected end of JSON input"},
		{name: "unsupported type", mcpJSON: `{"mcpServers":{"s":{"url":"wss://x","type":"ws"}}}`, want: `unsupported type "ws"`},
		{name: "valid", mcpJSON: `{"mcpServers":{"s":{"command":"run-it"}}}`},
		{name: "not read when the manifest declares servers", manifest: inline, mcpJSON: `{`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("YNH_HOME", "")
			dir := t.TempDir()
			writeTestFile(t, filepath.Join(dir, ".agents", "harness", "plugin.json"), `{"name":"h","version":"0.1.0"`+tt.manifest+`}`)
			writeTestFile(t, filepath.Join(dir, plugin.MCPJSONFile), tt.mcpJSON)
			stop := warn.Record()
			defer stop()

			// A command loads the harness more than once; one warning is enough.
			for range 2 {
				if _, err := LoadDir(dir); err != nil {
					t.Fatalf("LoadDir: %v", err)
				}
			}

			got := warn.Messages(warn.Recorded())
			if tt.want == "" {
				if len(got) != 0 {
					t.Fatalf("warnings = %q, want none", got)
				}
				return
			}
			file := filepath.Join(dir, plugin.MCPJSONFile)
			if len(got) != 1 || !strings.Contains(got[0], file) || !strings.Contains(got[0], tt.want) {
				t.Errorf("warnings = %q, want one naming %s with %q", got, file, tt.want)
			}
		})
	}
}

func writeTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}
