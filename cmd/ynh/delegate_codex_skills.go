package main

import (
	"errors"
	"strings"

	"fmt"
	"path/filepath"

	"github.com/eyelock/ynh/internal/vendor"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

// codexVendor is the vendor name a Codex delegate runs on.
const codexVendor = "codex"

// delegateSkillNames lists the skills a run of h carries: its own and those
// its includes bring, as a run assembles them (a pick narrows an include to
// the names it lists). Includes are read from the cache, never fetched.
func delegateSkillNames(h *harness.Harness) ([]string, error) {
	var names []string
	if arts, err := harness.ScanArtifactsDir(h.Dir); err == nil {
		names = append(names, arts.Skills...)
	}
	if len(h.Includes) == 0 {
		return names, nil
	}
	resolved, err := resolver.ResolveIncludesLocal(h, harness.Selection{})
	if err != nil {
		return nil, fmt.Errorf("includes: %w", err)
	}
	for _, r := range resolved {
		arts, _ := harness.ScanArtifactsDir(r.Content.BasePath)
		picked := map[string]bool{}
		for _, p := range r.Content.Paths {
			picked[p] = true
		}
		if arts != nil {
			for _, s := range arts.Skills {
				if len(picked) == 0 || picked["skills/"+s] {
					names = append(names, s)
				}
			}
		}
		for _, p := range r.Content.Paths {
			if harness.TopLevelSkill(r.Content.BasePath, p) {
				name, ok := harness.PickedSkillName(r.Content.BasePath, p)
				if !ok {
					name = filepath.Base(p)
				}
				names = append(names, name)
			}
		}
	}
	return names, nil
}

// codexSkillsRefusal is why the delegate h cannot run on vendorName as a
// delegate, "" when it can. A delegate runs in its parent's folder, and Codex
// loads skills only from symlinks in <folder>/.codex/skills, which `ynh run`
// plants only with consent at a terminal, and which a delegate, having no
// terminal, cannot give (ynh #1097). The real fix is ynh #1098 (v0.19.0).
// It reads the harness only: nothing is written.
func codexSkillsRefusal(h *harness.Harness, vendorName string) string {
	if vendorName != codexVendor {
		return ""
	}
	skills, err := delegateSkillNames(h)
	if err != nil || len(skills) == 0 {
		return ""
	}
	return fmt.Sprintf("delegate %s runs on Codex and carries %d skill(s): a delegate runs in its parent's folder, "+
		"and Codex loads skills only from symlinks in that folder's .codex/skills, which need consent at a terminal "+
		"and which a delegate, having none, cannot get. Nothing was started or written. "+
		"Run %s on another vendor (set YNH_VENDOR, or its default_vendor), or use a harness without skills as the delegate. "+
		"Codex delegates with skills are planned for v0.19.0 (ynh #1098)",
		h.Name, len(skills), h.Name)
}

// codexSkillsSnapshotLine is the one launch line of a person's own Codex run
// of a harness that carries skills: it stays in its snapshot, not the project,
// because Codex loads skills only from symlinks planted in the folder it
// starts in (ynh #1098, v0.19.0). n is 0 when the harness could not be read.
func codexSkillsSnapshotLine(name string, n int) string {
	what := "skills"
	if n == 1 {
		what = "a skill"
	} else if n > 1 {
		what = fmt.Sprintf("%d skills", n)
	}
	return fmt.Sprintf("ynh: %s carries %s, so Codex runs in its snapshot, not the project: Codex loads skills only from symlinks in the folder it starts in. Running in the project is planned for v0.19.0 (ynh #1098)", name, what)
}

// codexInstructionsWithMarker adds a person's own Codex run's marker line
// (vendor.CodexHarnessMarker) to its runtime instructions; with no marker
// (a delegate, a run in the snapshot) the instructions are unchanged.
func codexInstructionsWithMarker(instructions, marker string) string {
	if marker == "" {
		return instructions
	}
	if strings.TrimSpace(instructions) == "" {
		return marker
	}
	return strings.TrimRight(instructions, "\n") + "\n\n" + marker
}

// resolveProjectCodexSession is --resume for a person's own Codex run in the
// project: the newest session started in this folder by this harness. There is
// no fall back to Codex's own "last session", which could be a session the
// person started without ynh, or another harness's.
func resolveProjectCodexSession(cx *vendor.Codex, harnessKey string) (string, error) {
	folder := cx.WorkDir
	id, err := cx.ResolveProjectSession(folder)
	switch {
	case err == nil:
		return id, nil
	case errors.Is(err, vendor.ErrNoResumableSession):
		return "", fmt.Errorf("no codex session to resume for %s in %s: none started there by this harness; pass --resume=<session-id> to name one", harnessKey, folder)
	default:
		return "", fmt.Errorf("cannot find the codex session to resume for %s in %s (%w); pass --resume=<session-id> to name one", harnessKey, folder, err)
	}
}
