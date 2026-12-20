package assembler

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/vendor"
)

// layoutSource writes one source tree holding a skill, an agent, a rule and
// a command, either at the root or under .agents/.
func layoutSource(t *testing.T, under string) string {
	t.Helper()
	base := t.TempDir()
	files := map[string]string{
		"skills/x/SKILL.md":  "---\nname: x\ndescription: X.\n---\nSkill body\n",
		"skills/x/notes.txt": "extra\n",
		"agents/y.md":        "---\nname: y\ndescription: Y.\n---\nAgent body\n",
		"rules/r.md":         "Rule body\n",
		"commands/c.md":      "Command body\n",
	}
	for rel, body := range files {
		p := filepath.Join(base, under, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return base
}

func treeOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The source layout is read-side only: staging a tree gives the same output
// whether it keeps its artifacts at the root or under .agents/.
func TestAssemble_OutputSameForBothLayouts(t *testing.T) {
	for _, vendorName := range []string{"claude", "cursor", "codex"} {
		for _, picks := range [][]string{nil, {"skills/x", "agents/y.md"}} {
			name := vendorName + "/all"
			if picks != nil {
				name = vendorName + "/picked"
			}
			t.Run(name, func(t *testing.T) {
				adapter, err := vendor.Get(vendorName)
				if err != nil {
					t.Fatal(err)
				}
				var trees []map[string]string
				for _, under := range []string{"", ".agents"} {
					base := layoutSource(t, under)
					staged, err := Assemble(adapter, []resolver.ResolvedContent{{BasePath: base, Paths: picks}})
					if err != nil {
						t.Fatalf("under %q: %v", under, err)
					}
					defer Cleanup(staged)
					trees = append(trees, treeOf(t, staged))
				}
				if len(trees[0]) == 0 {
					t.Fatal("nothing staged")
				}
				if !reflect.DeepEqual(trees[0], trees[1]) {
					t.Errorf("root layout staged\n%v\n.agents layout staged\n%v", trees[0], trees[1])
				}
			})
		}
	}
}

// The root layout's Claude output, written out: the golden both layouts match.
func TestAssemble_ClaudeGolden(t *testing.T) {
	adapter, err := vendor.Get("claude")
	if err != nil {
		t.Fatal(err)
	}
	for _, under := range []string{"", ".agents"} {
		staged, err := Assemble(adapter, []resolver.ResolvedContent{{BasePath: layoutSource(t, under)}})
		if err != nil {
			t.Fatal(err)
		}
		defer Cleanup(staged)
		tree := treeOf(t, staged)
		want := map[string]string{
			".claude/skills/x/SKILL.md":  "---\nname: x\ndescription: X.\n---\nSkill body\n",
			".claude/skills/x/notes.txt": "extra\n",
			".claude/agents/y.md":        "---\nname: y\ndescription: Y.\n---\nAgent body\n",
		}
		for k, v := range want {
			if got, ok := tree[k]; !ok || got != v {
				t.Errorf("under %q: %s = %q (present %v), want %q", under, k, got, ok, v)
			}
		}
	}
}

func TestCopyPicked_RefusesPhysicalAgentsPick(t *testing.T) {
	base := layoutSource(t, ".agents")
	err := CopyPicked(base, ".agents/skills/x", t.TempDir(), map[string]string{"skills": "skills"}, nil)
	if err == nil || !strings.Contains(err.Error(), `write "skills/x"`) {
		t.Fatalf("err = %v, want the pick hint", err)
	}
}

func TestCopyPicked_LogicalPickResolvesInAgentsLayout(t *testing.T) {
	base := layoutSource(t, ".agents")
	out := t.TempDir()
	if err := CopyPicked(base, "skills/x", out, map[string]string{"skills": "skills"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "skills", "x", "SKILL.md")); err != nil {
		t.Error(err)
	}
}

func TestDelegateReadersFollowArtifactRoot(t *testing.T) {
	for _, under := range []string{"", ".agents"} {
		base := layoutSource(t, under)
		if got := listSkillsFrom(base); !reflect.DeepEqual(got, []string{"x"}) {
			t.Errorf("under %q: skills = %v", under, got)
		}
		if got := readRulesFrom(base); !reflect.DeepEqual(got, map[string]string{"r": "Rule body"}) {
			t.Errorf("under %q: rules = %v", under, got)
		}
	}
}
