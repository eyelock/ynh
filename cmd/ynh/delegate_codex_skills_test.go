package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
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

func TestCodexSkillsRefusalOnlyForCodexWithSkills(t *testing.T) {
	root := t.TempDir()
	writeIncludedHarness(t, root, "plain", mcpFields("p"))
	writeIncludedHarness(t, root, "skilled", mcpFields("p"))
	addSkill(t, filepath.Join(root, "skilled"), "review")
	plain := &harness.Harness{Name: "plain", Dir: filepath.Join(root, "plain")}
	skilled := &harness.Harness{Name: "skilled", Dir: filepath.Join(root, "skilled")}

	why := codexSkillsRefusal(skilled, "codex")
	for _, want := range []string{"Codex", "parent's folder", ".codex/skills", "terminal", "another vendor", "#1098"} {
		if !strings.Contains(why, want) {
			t.Errorf("refusal %q does not say %q", why, want)
		}
	}
	if got := codexSkillsRefusal(plain, "codex"); got != "" {
		t.Errorf("a Codex harness with no skills was refused: %s", got)
	}
	for _, v := range []string{"claude", "copilot", "opencode"} {
		if got := codexSkillsRefusal(skilled, v); got != "" {
			t.Errorf("%s with skills was refused: %s", v, got)
		}
	}
}

func TestCodexSkillsRefusalCountsIncludedSkillsAndHonoursPick(t *testing.T) {
	root := t.TempDir()
	writeIncludedHarness(t, root, "up", "")
	addSkill(t, filepath.Join(root, "up"), "one")
	h := &harness.Harness{Name: "consumer", Dir: root, Includes: []harness.Include{{GitSource: harness.GitSource{Local: "up"}}}}
	if codexSkillsRefusal(h, "codex") == "" {
		t.Error("a skill brought by an include was not counted")
	}
	h.Includes[0].Pick = []string{"agents/none.md"}
	if got := codexSkillsRefusal(h, "codex"); got != "" {
		t.Errorf("a pick that leaves the skill out still refused: %s", got)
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

func TestDelegateRunStartRefusesACodexDelegateWithSkillsAndWritesNothing(t *testing.T) {
	delegateRunSetup(t, true)
	folder := t.TempDir()
	var out bytes.Buffer
	err := cmdDelegateRunTo([]string{"start", "--parent", "local/parent", "--entry", "0", "--task", "go", "--folder", folder}, &out)
	if err == nil || !strings.Contains(err.Error(), "carries 1 skill") || !strings.Contains(err.Error(), "another vendor") {
		t.Fatalf("want the Codex skills refusal, got %v", err)
	}
	if es, _ := os.ReadDir(folder); len(es) != 0 {
		t.Errorf("the parent's folder was written to: %v", es)
	}
	if es, _ := os.ReadDir(delegation.Dir()); len(es) != 0 {
		t.Errorf("a refused start left records behind: %v", es)
	}
	if out.Len() != 0 {
		t.Errorf("a refused start printed a handle: %s", out.String())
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

func TestEndpointLaunchSaysACodexDelegateWithSkillsIsRefused(t *testing.T) {
	parent, store := endpointSetup(t, "a2a")
	t.Setenv("YNH_VENDOR", "codex")
	addSkill(t, filepath.Join(filepath.Dir(parent.Dir), "reviewer"), "review")
	var stderr bytes.Buffer
	closeFn, err := openDelegateEndpointsWith(parent, "local/parent", t.TempDir(), &store, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	if !strings.Contains(stderr.String(), "Refused: delegate reviewer runs on Codex") {
		t.Errorf("the launch line does not say it: %q", stderr.String())
	}
}

func TestTrustShowListsACodexDelegateWithSkillsAsRefused(t *testing.T) {
	parent, _ := endpointSetup(t, "a2a")
	t.Setenv("YNH_VENDOR", "codex")
	addSkill(t, filepath.Join(filepath.Dir(parent.Dir), "reviewer"), "review")
	reports := a2aDelegateReports(parent, trustStore{Harnesses: map[string]trustRecord{}})
	if len(reports) != 1 || reports[0].Refusal == "" {
		t.Fatalf("want one delegate with a refusal, got %+v", reports)
	}
	var b bytes.Buffer
	printA2ADelegates(&b, trustStatus{Harness: "local/parent", A2ADelegates: reports})
	if !strings.Contains(b.String(), "REFUSED as a delegate") {
		t.Errorf("trust show text does not say it:\n%s", b.String())
	}
}
