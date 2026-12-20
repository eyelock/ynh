package harness

import (
	"fmt"
	"path/filepath"

	"github.com/eyelock/ynh/internal/warn"
)

// BothLayoutsWarnings reports a tree that holds artifacts in both the root
// folders (skills/, agents/, rules/, commands/) and under .agents/. ynh reads
// the root folders for such a tree today; the next release refuses it
// (ynh #1240). A tree with artifacts in only one place gets no warning. It
// returns nil when there is nothing to report.
func BothLayoutsWarnings(dir string) []warn.Warning {
	if !holdsArtifacts(dir) || !holdsArtifacts(filepath.Join(dir, AgentsDirName)) {
		return nil
	}
	return []warn.Warning{{
		Message: fmt.Sprintf("this tree holds artifacts in both the root folders and %s/; ynh reads the root folders now, and the next release will refuse a tree that holds both (ynh #1240)", AgentsDirName),
		Fix:     fmt.Sprintf("keep the artifacts in one place: move them to the root folders, or move them all under %s/", AgentsDirName),
	}}
}
