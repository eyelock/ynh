package assembler

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/mcpexec"
	"github.com/eyelock/ynh/internal/runsnap"
	"github.com/eyelock/ynh/internal/vendor"
)

// ynh run assembles in a staging folder that Seal then renames, so a path
// written during assembly names a folder that is gone by launch (ynh #1186).
// A native delegate's --env-file, and the one in its headers command, must
// name the file in the sealed snapshot the CLI is launched from.
func TestAssembleDelegates_EnvFileNamesTheSealedSnapshot(t *testing.T) {
	repo := delegateRepo(t, t.TempDir(), map[string]any{
		"name": "probe", "version": "0.1.0", "description": "Probe agent",
		"env_passthrough": []string{"PROBE_TOKEN"},
		"mcp_servers": map[string]any{
			"local": map[string]any{"command": "python3", "args": []string{"/opt/probe.py"}, "env": map[string]string{"TOKEN": "${PROBE_TOKEN}"}},
			"docs":  map[string]any{"url": "https://docs.example.com/mcp", "headers": map[string]string{"Authorization": "Bearer ${PROBE_TOKEN}"}},
		},
	})
	t.Setenv("YNH_HOME", t.TempDir())
	adapter, err := vendor.Get("claude")
	if err != nil {
		t.Fatal(err)
	}
	runRoot := t.TempDir()
	staging, err := runsnap.Stage(runRoot, "probe-run")
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(k string) (string, bool) { return secretValue, k == "PROBE_TOKEN" }
	var warn strings.Builder
	if _, err := AssembleDelegates(staging, adapter, []harness.Delegate{{Transport: harness.TransportNative, GitSource: harness.GitSource{Git: repo}}}, "", DelegateOptions{Lookup: lookup, Warn: &warn, Launch: true}); err != nil {
		t.Fatal(err)
	}
	snap, err := runsnap.Seal(runRoot, "probe-run", staging, func(hash string) string {
		return filepath.Join(runRoot, "locks", hash+".lock")
	})
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Release()
	if _, err := os.Stat(staging); err == nil {
		t.Fatalf("the staging folder %s should be gone after the seal", staging)
	}

	args := vendor.ClaudeDelegateAgentArgs(snap.Dir)
	if len(args) != 2 || args[0] != "--agents" {
		t.Fatalf("launch args = %v", args)
	}
	if strings.Contains(args[1], staging) {
		t.Errorf("the launch argument names the staging folder %s:\n%s", staging, args[1])
	}
	var defs map[string]struct {
		MCPServers []map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(args[1]), &defs); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(snap.Dir, "delegates", "probe", mcpexec.EnvFileName)
	var paths []string
	for _, e := range defs["probe"].MCPServers {
		for name, s := range e {
			switch name {
			case "local":
				a, _ := s["args"].([]any)
				if len(a) < 3 || a[1] != "--env-file" {
					t.Fatalf("local server is not behind the launcher: %v", s)
				}
				paths = append(paths, a[2].(string))
			case "docs":
				h, _ := s["headersHelper"].(string)
				if !strings.Contains(h, "--env-file '"+want+"'") {
					t.Errorf("headersHelper = %q, want --env-file '%s'", h, want)
				}
				paths = append(paths, want)
			}
		}
	}
	if len(paths) != 2 {
		t.Fatalf("expected the local and docs servers, got %v", paths)
	}
	for _, p := range paths {
		if p != want {
			t.Errorf("--env-file = %s, want %s", p, want)
		}
		if _, err := os.Stat(p); err != nil {
			t.Errorf("the --env-file path does not exist after the seal: %v", err)
		}
	}
}
