package assembler

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/warn"
)

// EmptyIncludeWarnings returns one warning for each include that loads none of
// what its author pointed it at (ynh #1435). An include with a pick either
// copies what it names or fails, and one whose directory holds a harness
// manifest may bring hooks, MCP servers or sensors, so neither is looked at.
//
// The rest warn when they hold no skill, agent, rule or command and no
// instructions. A skill folder itself warns even with instructions beside its
// SKILL.md, since the skill is what is not loaded.
func EmptyIncludeWarnings(resolved []resolver.ResolveResult) []warn.Warning {
	var out []warn.Warning
	for _, r := range resolved {
		dir := r.Content.BasePath
		if len(r.Content.Paths) > 0 || harness.IsHarnessDir(dir) {
			continue
		}
		// A tree holding artifacts in both layouts is reported by assembly.
		arts, err := harness.ScanArtifacts(dir)
		if err != nil || arts.Total() > 0 {
			continue
		}
		name := r.Chain
		if isFile(filepath.Join(dir, "SKILL.md")) {
			out = append(out, warn.Warning{
				Message: fmt.Sprintf("include %q loads no skill: it points at a skill folder itself", name),
				Fix:     skillFolderFix(r),
			})
			continue
		}
		if !r.Content.NoInstructions && hasInstructions(dir) {
			continue
		}
		fix := `point its "path" at a folder that holds skills/, agents/, rules/ or commands/`
		if skills, err := harness.ScanArtifactsDir(filepath.Dir(dir)); err == nil && filepath.Base(dir) == "skills" && len(skills.Skills) > 0 {
			fix = `point the include at the folder that holds skills/, not at skills/ itself`
		}
		out = append(out, warn.Warning{
			Message: fmt.Sprintf("include %q loads nothing: no skills, agents, rules, commands or instructions are there", name),
			Fix:     fix,
		})
	}
	return out
}

// skillFolderFix words the include that loads the skill folder r points at:
// the folder above it, with the skill picked. When what the include writes
// is long enough to cut down, the new value is given.
func skillFolderFix(r resolver.ResolveResult) string {
	dir := r.Content.BasePath
	skill := filepath.Base(dir)
	pick, depth := skill, 1
	if parent := filepath.Dir(dir); filepath.Base(parent) == "skills" {
		pick, depth = "skills/"+skill, 2
		if filepath.Base(filepath.Dir(parent)) == harness.AgentsDirName {
			depth = 3
		}
	}

	field, written := "path", r.Path
	if written == "" && r.IsLocal() {
		field, written = "local", r.Source
	}
	written = path.Clean(filepath.ToSlash(written))
	if written != "." && len(strings.Split(written, "/")) >= depth {
		above := written
		for range depth {
			above = path.Dir(above)
		}
		if above != "." {
			return fmt.Sprintf(`set %q: %q and "pick": [%q]`, field, above, pick)
		}
		if field == "path" {
			return fmt.Sprintf(`remove "path" and set "pick": [%q]`, pick)
		}
	}
	return fmt.Sprintf(`point the include at a folder above it and set "pick": [%q]`, pick)
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// hasInstructions reports whether dir brings instructions of its own.
func hasInstructions(dir string) bool {
	src := FindInstructionsFile(dir)
	if src == "" {
		return false
	}
	data, err := os.ReadFile(src)
	return err == nil && strings.TrimSpace(string(data)) != ""
}
