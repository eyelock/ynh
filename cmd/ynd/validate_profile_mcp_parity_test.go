package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// `ynh profile mcp add` accepts a block exactly when `ynd validate` accepts the
// manifest that holds it, and a refused add writes nothing.
func TestProfileMCPAddAgreesWithValidate(t *testing.T) {
	const manifest = `{"$schema":"https://eyelock.github.io/ynh/schema/plugin.schema.json","name":"h","version":"0.1.0",` +
		`"env_passthrough":["ALLOWED"],` +
		`"mcp_servers":{"local":{"command":"srv"},"remote":{"url":"https://example.com/mcp"},"gone":null},` +
		`"profiles":{"ci":{}}}`
	cases := []struct {
		name   string
		server string
		opts   harness.ProfileMCPAddOptions
		ok     bool
	}{
		{"empty block over a declared server", "local", harness.ProfileMCPAddOptions{}, true},
		{"env only", "local", harness.ProfileMCPAddOptions{Env: map[string]string{"A": "1"}}, true},
		{"args only", "local", harness.ProfileMCPAddOptions{Args: []string{"-v"}}, true},
		{"headers only", "remote", harness.ProfileMCPAddOptions{Headers: map[string]string{"H": "1"}}, true},
		{"agreeing type only", "local", harness.ProfileMCPAddOptions{Type: plugin.MCPTypeStdio}, true},
		{"disagreeing type only", "local", harness.ProfileMCPAddOptions{Type: plugin.MCPTypeSSE}, false},
		{"unknown type", "local", harness.ProfileMCPAddOptions{Type: "carrier-pigeon"}, false},
		{"url over a command server", "local", harness.ProfileMCPAddOptions{URL: "https://x"}, false},
		{"command over a url server", "remote", harness.ProfileMCPAddOptions{Command: "x"}, false},
		{"command over a command server", "local", harness.ProfileMCPAddOptions{Command: "other"}, true},
		{"command and url", "new", harness.ProfileMCPAddOptions{Command: "x", URL: "https://x"}, false},
		{"complete new server", "new", harness.ProfileMCPAddOptions{Command: "x"}, true},
		{"partial new server", "new", harness.ProfileMCPAddOptions{Env: map[string]string{"A": "1"}}, false},
		{"partial over a removed server", "gone", harness.ProfileMCPAddOptions{}, false},
		{"allowed env reference", "local", harness.ProfileMCPAddOptions{Env: map[string]string{"A": "${ALLOWED}"}}, true},
		{"undeclared env reference", "local", harness.ProfileMCPAddOptions{Env: map[string]string{"A": "${NOPE}"}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, plugin.PluginDir, plugin.PluginFile)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}

			err := harness.AddProfileMCP(dir, "ci", tc.server, tc.opts)
			if (err == nil) != tc.ok {
				t.Fatalf("add: want accepted=%v, got %v", tc.ok, err)
			}
			after, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if err != nil {
				if !bytes.Equal(after, []byte(manifest)) {
					t.Errorf("refused add changed the manifest: %s", after)
				}
				// Write the refused block by hand, for validate to judge.
				hj, loadErr := plugin.LoadPluginJSON(dir)
				if loadErr != nil {
					t.Fatal(loadErr)
				}
				p := hj.Profiles["ci"]
				p.MCPServers = map[string]*plugin.MCPServer{tc.server: {
					Type: tc.opts.Type, Command: tc.opts.Command, URL: tc.opts.URL,
					Args: tc.opts.Args, Env: tc.opts.Env, Headers: tc.opts.Headers,
				}}
				hj.Profiles["ci"] = p
				if saveErr := plugin.SavePluginJSON(dir, hj); saveErr != nil {
					t.Fatal(saveErr)
				}
			}
			if verr := validateHarness(dir); (verr == nil) != tc.ok {
				t.Errorf("validate: want accepted=%v, got %v", tc.ok, verr)
			}
		})
	}
}
