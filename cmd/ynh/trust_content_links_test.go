package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
)

// link makes root/rel a symlink to target.
func link(t *testing.T, target, root, rel string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

// What is composed through a link counts, wherever the link leads: an edit of
// the target changes the source's digest.
func TestContentDigestFollowsLinks(t *testing.T) {
	const skill = "s/SKILL.md"
	cases := []struct {
		name string
		// setup links root to a file under out, and returns that file.
		setup func(t *testing.T, root, out string) string
		picks []string
	}{
		{name: "linked skills folder", setup: func(t *testing.T, root, out string) string {
			writeTree(t, out, skill, "v1")
			link(t, out, root, "skills")
			return filepath.Join(out, skill)
		}},
		{name: "linked SKILL.md", setup: func(t *testing.T, root, out string) string {
			writeTree(t, out, "SKILL.md", "v1")
			link(t, filepath.Join(out, "SKILL.md"), root, "skills/s/SKILL.md")
			return filepath.Join(out, "SKILL.md")
		}},
		{name: "linked folder inside a skill", setup: func(t *testing.T, root, out string) string {
			writeTree(t, root, "skills/s/SKILL.md", "v1")
			writeTree(t, out, "x.md", "v1")
			link(t, out, root, "skills/s/refs")
			return filepath.Join(out, "x.md")
		}},
		{name: "link to a folder inside the source", setup: func(t *testing.T, root, _ string) string {
			writeTree(t, root, "skills/s/SKILL.md", "v1")
			writeTree(t, root, "shared/x.md", "v1")
			link(t, filepath.Join("..", "..", "shared"), root, "skills/s/refs")
			return filepath.Join(root, "shared", "x.md")
		}},
		{name: "linked instructions", setup: func(t *testing.T, root, out string) string {
			writeTree(t, out, "i.md", "v1")
			link(t, filepath.Join(out, "i.md"), root, "AGENTS.md")
			return filepath.Join(out, "i.md")
		}},
		// ynh composes AGENTS.md when instructions.md leads nowhere.
		{name: "instructions behind a dangling instructions.md", setup: func(t *testing.T, root, out string) string {
			writeTree(t, root, "AGENTS.md", "v1")
			link(t, filepath.Join(out, "missing"), root, "instructions.md")
			return filepath.Join(root, "AGENTS.md")
		}},
		{name: "picked linked skill", picks: []string{"skills/s"}, setup: func(t *testing.T, root, out string) string {
			writeTree(t, out, "SKILL.md", "v1")
			link(t, out, root, "skills/s")
			return filepath.Join(out, "SKILL.md")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			root := t.TempDir()
			target := c.setup(t, root, t.TempDir())
			h := &harness.Harness{Name: "h", Dir: root}
			if c.picks != nil {
				base := t.TempDir()
				h = &harness.Harness{Name: "h", Dir: base, Includes: []harness.Include{{
					GitSource: harness.GitSource{Local: root}, Pick: c.picks,
				}}}
			}
			before := contentMap(t, h)
			if err := os.WriteFile(target, []byte("v2"), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := changedSources(before, contentMap(t, h)); len(got) != 1 {
				t.Errorf("editing what the link leads to: changed %v, want one source", got)
			}
		})
	}
}

// A link that goes round, or leads to no file, is recorded and not followed
// for ever.
func TestContentDigestOfLinkCycleAndDanglingLink(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	writeTree(t, root, "skills/s/SKILL.md", "v1")
	link(t, "..", root, "skills/s/up")
	link(t, "missing", root, "skills/s/gone")
	h := &harness.Harness{Name: "h", Dir: root}
	before := contentMap(t, h)
	writeTree(t, root, "skills/s/missing", "now there")
	if got := changedSources(before, contentMap(t, h)); len(got) != 1 {
		t.Errorf("a dangling link's target appearing: changed %v, want one source", got)
	}
}
