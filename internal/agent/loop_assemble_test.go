package agent

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

var updateAssembleGolden = flag.Bool("update-assemble-golden", false, "rewrite testdata/assemble")

// TestAssembleHarness_Output pins what `ynh agent run` assembles for each
// backend: every file and its content, for a harness with instructions, a
// skill, an agent with permissions, hooks, MCP with env passthrough and a
// workspace grant. The goldens were written by assembleHarness before it moved
// onto assembler.Build (ynh #918, part 1d) and are unchanged by that move.
func TestAssembleHarness_Output(t *testing.T) {
	for _, backend := range []string{"claude", "codex", "cursor", "opencode"} {
		t.Run(backend, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			t.Setenv("ASM_TOKEN", "asm-s3cret")

			src := t.TempDir()
			write := func(rel, body string) {
				p := filepath.Join(src, rel)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write("instructions.md", "Be careful.\n")
			write("skills/greet/SKILL.md", "---\nname: greet\ndescription: Greets\n---\nSay hello.\n")
			write("agents/helper.md", "---\ndescription: helps\nmode: all\npermissions:\n  - action: read\n    resource: \"*\"\n    effect: allow\n---\nHelp.\n")
			write("hooks/start.sh", "#!/bin/sh\necho started\n")
			h := &harness.Harness{
				Name:           "asm",
				Version:        "1.2.3",
				Description:    "assembly fixture",
				Dir:            src,
				EnvPassthrough: []string{"ASM_TOKEN"},
				MCPServers: map[string]plugin.MCPServer{
					"docs": {Command: "docs-mcp", Env: map[string]string{"ASM_TOKEN": "${ASM_TOKEN}"}},
				},
				Hooks: map[string][]plugin.HookEntry{
					"on_session_start": {{Command: "echo started"}},
					"before_tool":      {{Matcher: "Bash", Command: "hooks/start.sh"}},
				},
			}
			ws := t.TempDir()
			dir, _, err := assembleHarness(h, backend, harness.Selection{}, []string{ws}, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })

			var lines []string
			err = filepath.Walk(dir, func(p string, info os.FileInfo, werr error) error {
				if werr != nil || info.IsDir() {
					return werr
				}
				rel, _ := filepath.Rel(dir, p)
				body, _ := os.ReadFile(p)
				text := strings.NewReplacer(dir, "<run>", src, "<src>", home, "<home>", ws, "<ws>").Replace(string(body))
				lines = append(lines, fmt.Sprintf("== %s (%o)\n%s", rel, info.Mode().Perm(), text))
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			sort.Strings(lines)
			got := strings.Join(lines, "\n")

			golden := filepath.Join("testdata", "assemble", backend+".txt")
			if *updateAssembleGolden {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("assembled tree for %s differs from %s:\n--- got\n%s\n--- want\n%s", backend, golden, got, want)
			}
		})
	}
}
