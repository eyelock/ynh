package vendor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

func codexInlineRunDir(t *testing.T, instructions string, withHook bool) string {
	t.Helper()
	dir := t.TempDir()
	if instructions != "" {
		if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(instructions), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if withHook {
		files, err := (&Codex{}).GenerateHookConfig(map[string][]plugin.HookEntry{"on_session_start": {{Command: "echo s"}}})
		if err != nil {
			t.Fatal(err)
		}
		for rel, data := range files {
			p := filepath.Join(dir, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

func TestCodexInlineArgs(t *testing.T) {
	dir := codexInlineRunDir(t, "harness codeword\n", true)

	args := strings.Join(CodexInlineArgs(dir, true, ""), "\x00")
	if !strings.Contains(args, "developer_instructions=harness codeword") {
		t.Errorf("instructions are not inline: %q", args)
	}
	if !strings.Contains(args, "hooks") {
		t.Errorf("an accepted harness's hooks are not inline: %q", args)
	}
	// Never a trusted-project override for any folder (ynh #1110).
	for _, trusted := range []bool{true, false} {
		if got := strings.Join(CodexInlineArgs(dir, trusted, "x"), "\x00"); strings.Contains(got, "projects=") || strings.Contains(got, "trust_level") {
			t.Errorf("trusted=%v: args hold a projects trust override: %q", trusted, got)
		}
	}
	if got := strings.Join(CodexInlineArgs(dir, false, ""), "\x00"); strings.Contains(got, "hooks") {
		t.Errorf("an unaccepted harness gets hooks: %q", got)
	}
}

func TestCodexInlineArgsMergesExtraInstructionsIntoOneOverride(t *testing.T) {
	dir := codexInlineRunDir(t, "harness text\n", false)
	args := CodexInlineArgs(dir, false, "per-run text")
	n := 0
	for _, a := range args {
		if strings.HasPrefix(a, "developer_instructions=") {
			n++
			if !strings.Contains(a, "harness text") || !strings.Contains(a, "per-run text") {
				t.Errorf("override lacks one of the texts: %q", a)
			}
		}
	}
	if n != 1 {
		t.Errorf("got %d developer_instructions overrides, want 1", n)
	}
	if got := CodexInlineArgs(codexInlineRunDir(t, "", false), true, ""); len(got) != 0 {
		t.Errorf("a harness with nothing inline gets args: %q", got)
	}
}

func TestCodexCommandStartsInWorkDirOrRunDir(t *testing.T) {
	run, folder := t.TempDir(), t.TempDir()
	if got := codexCommand("codex", run, "", nil, nil).Dir; got != run {
		t.Errorf("no WorkDir: Dir = %q, want the run directory %q", got, run)
	}
	if got := codexCommand("codex", run, folder, nil, nil).Dir; got != folder {
		t.Errorf("WorkDir set: Dir = %q, want the folder %q", got, folder)
	}
}
