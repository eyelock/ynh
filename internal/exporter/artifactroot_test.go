package exporter

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func exportTree(t *testing.T, dir string) map[string]string {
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

// copyHarness copies the export fixture; with agentsLayout the four artifact
// folders move under .agents/, next to the manifest folder.
func copyHarness(t *testing.T, agentsLayout bool) string {
	t.Helper()
	src := filepath.Join(testdataDir(), "export-harness")
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		out := rel
		if agentsLayout {
			switch strings.SplitN(filepath.ToSlash(rel), "/", 2)[0] {
			case "skills", "agents", "rules", "commands":
				out = filepath.Join(".agents", rel)
			}
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, out)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// The export's output layout never changes with the source layout.
func TestExport_OutputSameForBothLayouts(t *testing.T) {
	for _, mode := range []struct {
		name string
		opts ExportOptions
	}{
		{"per-vendor", ExportOptions{Vendors: []string{"claude", "cursor", "codex"}, Mode: ModePerVendor}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			var trees []map[string]string
			for _, agentsLayout := range []bool{false, true} {
				opts := mode.opts
				opts.SourceDir = copyHarness(t, agentsLayout)
				opts.OutputDir = t.TempDir()
				if _, err := Export(opts); err != nil {
					t.Fatalf("agentsLayout=%v: %v", agentsLayout, err)
				}
				trees = append(trees, exportTree(t, opts.OutputDir))
			}
			if _, ok := trees[0]["claude/skills/dev-project/SKILL.md"]; !ok {
				t.Fatalf("golden lacks claude/skills/dev-project/SKILL.md: %v", trees[0])
			}
			if _, ok := trees[0]["claude/agents/planner.md"]; !ok {
				t.Fatalf("golden lacks claude/agents/planner.md")
			}
			if !reflect.DeepEqual(trees[0], trees[1]) {
				for k := range trees[0] {
					if trees[0][k] != trees[1][k] {
						t.Errorf("differs: %s", k)
					}
				}
				for k := range trees[1] {
					if _, ok := trees[0][k]; !ok {
						t.Errorf("only in .agents layout output: %s", k)
					}
				}
			}
		})
	}
}
