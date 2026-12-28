//go:build unix

// Package scripts_test tests the shell scripts in this directory.
package scripts_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestEvalsExitStatus runs evals.sh with a stand-in claude that prints one
// verdict line.
func TestEvalsExitStatus(t *testing.T) {
	for _, tool := range []string{"bash", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	script, err := filepath.Abs("evals.sh")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		verdict string
		want    int
	}{
		{"consistent pass", "EVALS: PASS (28 tutorials: 28 executed, 0 structure-checked, 0 failures)", 0},
		{"pass with none executed", "EVALS: PASS (28 tutorials: 0 executed, 28 structure-checked, 0 failures)", 2},
		{"pass with one not executed", "EVALS: PASS (28 tutorials: 27 executed, 1 structure-checked, 0 failures)", 2},
		{"fail with some not executed", "EVALS: FAIL (28 tutorials: 2 executed, 26 structure-checked, 1 failure)", 1},
		{"fail", "EVALS: FAIL (28 tutorials: 28 executed, 0 structure-checked, 3 failures)", 1},
		{"fail with one failure", "EVALS: FAIL (1 tutorials: 1 executed, 0 structure-checked, 1 failure)", 1},
		{"pass with failures", "EVALS: PASS (28 tutorials: 28 executed, 0 structure-checked, 3 failures)", 2},
		{"pass with one failure", "EVALS: PASS (28 tutorials: 28 executed, 0 structure-checked, 1 failure)", 2},
		{"pass for no tutorials", "EVALS: PASS (0 tutorials: 0 executed, 0 structure-checked, 0 failures)", 2},
		{"pass short of the tutorials on disk", "EVALS: PASS (27 tutorials: 27 executed, 0 structure-checked, 0 failures)", 2},
		{"pass over the tutorials on disk", "EVALS: PASS (29 tutorials: 29 executed, 0 structure-checked, 0 failures)", 2},
		{"counts do not add up", "EVALS: PASS (28 tutorials: 2 executed, 0 structure-checked, 0 failures)", 2},
		{"no verdict line", "the agent stopped early", 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			// The script works from the repository root of its working directory.
			if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
				t.Fatalf("git init: %v\n%s", err, out)
			}
			agents := filepath.Join(dir, ".agents", "agents")
			if err := os.MkdirAll(agents, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(agents, "evals.md"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			// 28 tutorials, plus the files that are not counted: README.md and
			// anything in a subdirectory.
			tutorials := filepath.Join(dir, "docs", "tutorial")
			if err := os.MkdirAll(filepath.Join(tutorials, "harnesses"), 0o755); err != nil {
				t.Fatal(err)
			}
			files := []string{"README.md", filepath.Join("harnesses", "README.md"), filepath.Join("harnesses", "notes.md")}
			for i := range 28 {
				files = append(files, fmt.Sprintf("tutorial-%02d.md", i))
			}
			for _, name := range files {
				if err := os.WriteFile(filepath.Join(tutorials, name), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			claude := filepath.Join(dir, "claude")
			// Claude Code runs a plain session when it cannot find --agent, so the
			// stand-in gives a verdict only when it is told where the agent is.
			stub := "#!/bin/sh\ncase \"$*\" in *\"--plugin-dir \"*\"/.agents --agent ynh-dev:evals \"*) ;; *) exit 9 ;; esac\n" +
				"cat <<'EOF'\n" + tc.verdict + "\nEOF\n"
			if err := os.WriteFile(claude, []byte(stub), 0o755); err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command("bash", script)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"EVALS_CLAUDE="+claude,
				"EVALS_REPORT="+filepath.Join(dir, "report.txt"),
				"GITHUB_STEP_SUMMARY=",
			)
			out, err := cmd.CombinedOutput()
			got := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				got = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("exit status = %d, want %d\n%s", got, tc.want, out)
			}
		})
	}
}

// TestEvalsAgentExists ties the name evals.sh passes to Claude Code to the
// plugin and agent that carry it.
func TestEvalsAgentExists(t *testing.T) {
	agent, err := os.ReadFile("../.agents/agents/evals.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agent), "\nname: evals\n") {
		t.Error(".agents/agents/evals.md is not named evals")
	}
	manifest, err := os.ReadFile("../.agents/.claude-plugin/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var plugin struct{ Name string }
	if err := json.Unmarshal(manifest, &plugin); err != nil {
		t.Fatal(err)
	}
	if plugin.Name != "ynh-dev" {
		t.Errorf("plugin in .agents is named %q, want ynh-dev", plugin.Name)
	}
}
