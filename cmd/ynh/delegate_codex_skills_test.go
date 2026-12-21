package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/delegation"
)

// addSkill gives the harness at dir a skill of its own.
func addSkill(t *testing.T, dir, name string) {
	t.Helper()
	d := filepath.Join(dir, "skills", name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: x\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// delegateRunSetup installs a trusted reviewer, with a skill when skills is
// set, and a parent that delegates to it, all running on Codex.
func delegateRunSetup(t *testing.T, skills bool) {
	t.Helper()
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("YNH_VENDOR", "codex")
	root := t.TempDir()
	writeIncludedHarness(t, root, "reviewer", mcpFields("r"))
	if skills {
		addSkill(t, filepath.Join(root, "reviewer"), "review")
	}
	id := installLocalHarness(t, filepath.Join(root, "reviewer"), "reviewer")
	writeIncludedHarness(t, root, "parent", `,"delegates_to":[{"git":"..","path":"reviewer"}]`)
	installLocalHarness(t, filepath.Join(root, "parent"), "parent")
	if err := saveTrustStore(accepted(t, id)); err != nil {
		t.Fatal(err)
	}
}

func TestDelegateRunStartDoesNotRefuseACodexDelegateWithNoSkills(t *testing.T) {
	delegateRunSetup(t, false)
	t.Setenv("YNH_DELEGATE_TEST_SUPERVISOR", "")
	var out bytes.Buffer
	err := cmdDelegateRunTo([]string{"start", "--parent", "local/parent", "--entry", "0", "--task", "go", "--folder", t.TempDir()}, &out)
	if err != nil && strings.Contains(err.Error(), "skill") {
		t.Fatalf("a Codex delegate with no skills was refused: %v", err)
	}
	// Whatever it started is stopped before the temp folders go.
	t.Cleanup(func() {
		if es, _ := filepath.Glob(filepath.Join(delegation.Dir(), "*", "*", "*.json")); len(es) > 0 {
			for _, p := range es {
				_, _ = delegation.Cancel(p)
			}
		}
	})
}

func TestEndpointLaunchDoesNotRefuseACodexDelegateWithSkills(t *testing.T) {
	parent, store := endpointSetup(t, "a2a")
	t.Setenv("YNH_VENDOR", "codex")
	addSkill(t, filepath.Join(filepath.Dir(parent.Dir), "reviewer"), "review")
	var stderr bytes.Buffer
	closeFn, err := openDelegateEndpointsWith(parent, "local/parent", t.TempDir(), &store, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	if strings.Contains(stderr.String(), "Refused") {
		t.Errorf("a Codex delegate with skills was refused: %q", stderr.String())
	}
}

func TestTrustShowDoesNotListACodexDelegateWithSkillsAsRefused(t *testing.T) {
	parent, _ := endpointSetup(t, "a2a")
	t.Setenv("YNH_VENDOR", "codex")
	addSkill(t, filepath.Join(filepath.Dir(parent.Dir), "reviewer"), "review")
	reports := a2aDelegateReports(parent, trustStore{Harnesses: map[string]trustRecord{}})
	if len(reports) != 1 || reports[0].Refusal != "" {
		t.Fatalf("want one delegate with no refusal, got %+v", reports)
	}
}
