//go:build unix

// Package scripts_test tests the shell scripts in this directory.
package scripts_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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
			claude := filepath.Join(dir, "claude")
			stub := "#!/bin/sh\ncat <<'EOF'\n" + tc.verdict + "\nEOF\n"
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
