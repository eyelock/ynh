package assembler

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

func TestEmptyIncludeWarnings(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"dev/skills/sec/SKILL.md":          "skill",
		"dev/skills/sec/AGENTS.md":         "beside the skill",
		"dot/.agents/skills/sec/SKILL.md":  "skill",
		"flat/sec/SKILL.md":                "skill",
		"words/AGENTS.md":                  "instructions",
		"blank/AGENTS.md":                  "  \n",
		"rules/rules/a.md":                 "rule",
		"plug/.agents/harness/plugin.json": `{"name":"plug","version":"0.1.0"}`,
		"other/docs/readme.txt":            "nothing ynh reads",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name    string
		inc     harness.Include
		wantFix string // "" means no warning
	}{
		{"skill folder by path", localInclude("dev", "skills/sec"), `remove "path" and set "pick": ["skills/sec"]`},
		{"skill folder by local", localInclude("dev/skills/sec", ""), `set "local": "dev" and "pick": ["skills/sec"]`},
		{"skill under .agents", localInclude("dot", ".agents/skills/sec"), `remove "path" and set "pick": ["skills/sec"]`},
		{"top-level skill folder", localInclude("flat", "sec"), `remove "path" and set "pick": ["sec"]`},
		{"written path too short", localInclude("dev/skills", "sec"), `point the include at a folder above it and set "pick": ["skills/sec"]`},
		{"skills folder", localInclude("dev", "skills"), `point the include at the folder that holds skills/, not at skills/ itself`},
		{"nothing to load", localInclude("other", ""), `point its "path" at a folder that holds skills/, agents/, rules/ or commands/`},
		{"blank instructions", localInclude("blank", ""), `point its "path" at a folder that holds skills/, agents/, rules/ or commands/`},
		{"instructions only", localInclude("words", ""), ""},
		{"instructions only, switched off", noInstructions(localInclude("words", "")), `point its "path" at a folder that holds skills/, agents/, rules/ or commands/`},
		{"artifacts", localInclude("dev", ""), ""},
		{"rules", localInclude("rules", ""), ""},
		{"harness manifest", localInclude("plug", ""), ""},
		{"pick", picked(localInclude("dev", ""), "skills/sec"), ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := resolver.LookupInclude(root, tt.inc)
			if err != nil {
				t.Fatal(err)
			}
			got := EmptyIncludeWarnings([]resolver.ResolveResult{res})
			if tt.wantFix == "" {
				if len(got) != 0 {
					t.Fatalf("unexpected warning: %+v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("got %d warnings, want 1: %+v", len(got), got)
			}
			if got[0].Fix != tt.wantFix {
				t.Errorf("fix = %q, want %q", got[0].Fix, tt.wantFix)
			}
			if !strings.Contains(got[0].Message, strconv.Quote(res.Chain)) {
				t.Errorf("message %q does not name the include %q", got[0].Message, res.Chain)
			}
		})
	}
}

func localInclude(local, path string) harness.Include {
	return harness.Include{GitSource: harness.GitSource{Local: local, Path: path}}
}

func noInstructions(inc harness.Include) harness.Include {
	off := false
	inc.Instructions = &off
	return inc
}

func picked(inc harness.Include, pick ...string) harness.Include {
	inc.Pick = pick
	return inc
}
