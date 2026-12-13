package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/warn"
)

// ignoredArtifactKinds are the artifact folders ynh reads at the harness root
// and does not yet read under .agents/ (ynh #1201).
var ignoredArtifactKinds = []string{"skills", "agents", "rules", "commands"}

// IgnoredArtifactWarnings reports each non-empty .agents/{skills,agents,rules,
// commands} folder in the harness tree at dir, because ynh reads artifacts
// only from the folders of the same names at the root. It is a warning, not an
// error: a tree that keeps project-only skills in .agents/skills beside root
// skills/ works today. It returns nil when there is nothing to report.
func IgnoredArtifactWarnings(dir string) []warn.Warning {
	var parts []string
	var names []string
	for _, kind := range ignoredArtifactKinds {
		entries, err := os.ReadDir(filepath.Join(dir, ".agents", kind))
		if err != nil {
			continue
		}
		n := 0
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), ".") {
				n++
			}
		}
		if n == 0 {
			continue
		}
		noun := kind
		if n == 1 {
			noun = strings.TrimSuffix(kind, "s")
		}
		parts = append(parts, fmt.Sprintf(".agents/%s (%d %s)", kind, n, noun))
		names = append(names, kind+"/")
	}
	if len(parts) == 0 {
		return nil
	}
	return []warn.Warning{{
		Message: fmt.Sprintf("ynh does not yet read %s; it reads %s at the harness root (ynh #1201)", strings.Join(parts, ", "), strings.Join(names, " and ")),
		Fix:     "move the artifacts to the matching folders at the harness root",
	}}
}
