package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/vendor"
)

// An agent-run worker is given --instructions the way `ynh run` gives them:
// claude as a vendor argument from Build, opencode in the tree, and codex and
// cursor not through Build at all (codex takes the text inline, from the
// worker's StartOptions; cursor reads none from the run folder).
func TestAssembleHarness_RuntimeInstructions(t *testing.T) {
	const text = "RUNTIME-TEXT"
	for _, tc := range []struct {
		backend  string
		wantArgs bool
		wantTree bool
	}{
		{"claude", true, false},
		{"codex", false, false},
		{"cursor", false, false},
		{"opencode", false, true},
	} {
		t.Run(tc.backend, func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			h := &harness.Harness{Name: "h", Dir: t.TempDir()}
			dir, _, _, args, err := assembleHarness(h, tc.backend, harness.Selection{}, nil, text, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			if got := strings.Contains(strings.Join(args, " "), text); got != tc.wantArgs {
				t.Errorf("instructions in the vendor arguments = %v, want %v (%v)", got, tc.wantArgs, args)
			}
			inTree := false
			_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
				if err == nil && !info.IsDir() {
					if data, rErr := os.ReadFile(p); rErr == nil && strings.Contains(string(data), text) {
						inTree = true
					}
				}
				return nil
			})
			if inTree != tc.wantTree {
				t.Errorf("instructions in the tree = %v, want %v", inTree, tc.wantTree)
			}
		})
	}
}

// Cursor has nowhere to put the text, so --instructions is refused there, as
// --effort is, and never dropped without a word.
func TestValidateInstructions(t *testing.T) {
	for _, backend := range []string{"claude", "codex", "opencode"} {
		if err := validateInstructions("text", backend); err != nil {
			t.Errorf("%s refused --instructions: %v", backend, err)
		}
	}
	if err := validateInstructions("", "cursor"); err != nil {
		t.Errorf("cursor with no --instructions refused: %v", err)
	}
	err := validateInstructions("text", "cursor")
	if err == nil || !strings.Contains(err.Error(), "--instructions cannot be honoured") {
		t.Errorf("cursor with --instructions: err = %v, want a refusal naming --instructions", err)
	}
}

func TestAssembleHarness_NoInstructionsAddsNothing(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	h := &harness.Harness{Name: "h", Dir: t.TempDir()}
	dir, _, _, args, err := assembleHarness(h, "claude", harness.Selection{}, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if len(args) != 0 {
		t.Errorf("no --instructions gave vendor arguments %v", args)
	}
}

func TestBuildClaudeStreamArgs_InstructionsArgs(t *testing.T) {
	dir := t.TempDir()
	args := buildClaudeStreamArgs(StartOptions{ConfigPath: dir, InstructionsArgs: []string{"--append-system-prompt", "RUNTIME-TEXT"}})
	if !strings.Contains(strings.Join(args, "\x00"), "--append-system-prompt\x00RUNTIME-TEXT") {
		t.Errorf("claude args lack the runtime instructions: %v", args)
	}
}

func TestBuildCodexArgs_Instructions(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, (&vendor.Codex{}).InstructionsFile()), []byte("HARNESS-TEXT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := buildCodexArgs(StartOptions{ConfigPath: dir, Instructions: "RUNTIME-TEXT"}, "")
	joined := strings.Join(args, "\x00")
	if !strings.Contains(joined, "developer_instructions=HARNESS-TEXT") || !strings.Contains(joined, "RUNTIME-TEXT") {
		t.Errorf("codex args lack the harness's and the run's instructions in one override: %v", args)
	}
	if strings.Count(joined, "developer_instructions=") != 1 {
		t.Errorf("want exactly one developer_instructions override: %v", args)
	}
}

// A delegate whose transport the vendor cannot run is refused before anything
// is assembled, as `ynh run` refuses it.
func TestAssembleHarness_RefusesUnsupportedTransport(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	h := &harness.Harness{
		Name:        "h",
		Dir:         t.TempDir(),
		DelegatesTo: []harness.Delegate{{Transport: harness.TransportNative, GitSource: harness.GitSource{Git: "github.com/o/a"}}},
	}
	for _, b := range []string{"cursor"} {
		if dir, _, _, _, err := assembleHarness(h, b, harness.Selection{}, nil, "", nil); err == nil {
			_ = os.RemoveAll(dir)
			t.Errorf("%s accepted a native delegate", b)
		} else if !strings.Contains(err.Error(), "native") {
			t.Errorf("%s refused for another reason: %v", b, err)
		}
	}
}
