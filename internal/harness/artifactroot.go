package harness

import (
	"fmt"
	"path/filepath"
	"strings"
)

// ArtifactLayout names where a source tree keeps its own artifacts.
type ArtifactLayout string

const (
	// LayoutRoot keeps skills/, agents/, rules/ and commands/ at the tree's
	// root. It is the layout of a tree that holds no artifacts at all.
	LayoutRoot ArtifactLayout = "root"
	// LayoutAgents keeps them under <root>/.agents/.
	LayoutAgents ArtifactLayout = ".agents"
)

// AgentsDirName is the folder that can hold a tree's artifact folders.
const AgentsDirName = ".agents"

// ArtifactRoot returns the one directory a source tree's artifacts are read
// from, and which layout that is. Every reader of a tree's own skills,
// agents, rules and commands goes through it, so the four types always come
// from one place and never mix.
//
// The root is <base>/.agents when one of .agents/{skills,agents,rules,commands}
// holds an artifact and the root folders hold none, and <base> otherwise.
//
// A tree holding artifacts in both places keeps reading the root folders,
// as it always has, until the both-present refusal lands (ynh #1201); the
// error result is reserved for that refusal and is nil today.
//
// Only the tree's own artifacts follow this root. The output a vendor is
// given never changes with the source layout.
func ArtifactRoot(base string) (string, ArtifactLayout, error) {
	if holdsArtifacts(base) {
		return base, LayoutRoot, nil
	}
	agents := filepath.Join(base, AgentsDirName)
	if holdsArtifacts(agents) {
		return agents, LayoutAgents, nil
	}
	return base, LayoutRoot, nil
}

// ArtifactDir is the folder of one artifact type ("skills", "agents",
// "rules" or "commands") under the tree's artifact root. A tree whose root
// cannot be resolved falls back to <base>/<artifactType>.
func ArtifactDir(base, artifactType string) string {
	root, _, err := ArtifactRoot(base)
	if err != nil {
		root = base
	}
	return filepath.Join(root, artifactType)
}

// ScanArtifacts discovers a source tree's own artifacts from its artifact
// root, so a tree that keeps them in .agents/ reads the same as one that keeps
// them at its root. ScanArtifactsDir stays the scan of one given folder.
func ScanArtifacts(base string) (*Artifacts, error) {
	root, _, err := ArtifactRoot(base)
	if err != nil {
		return &Artifacts{}, err
	}
	return ScanArtifactsDir(root)
}

// holdsArtifacts reports whether dir has at least one skill, agent, rule or
// command in its own skills/, agents/, rules/ or commands/ folders.
func holdsArtifacts(dir string) bool {
	a, err := ScanArtifactsDir(dir)
	return err == nil && a.Total() > 0
}

// PickLayoutHint is the error text for a pick written against the physical
// .agents/ folder, such as ".agents/skills/x". Picks are logical: they name
// the artifact type and the artifact, and ynh finds the folder. It returns
// "" for any other pick.
func PickLayoutHint(pick string) string {
	p := filepath.ToSlash(filepath.Clean(pick))
	rest, ok := strings.CutPrefix(p, AgentsDirName+"/")
	if !ok {
		return ""
	}
	return fmt.Sprintf("pick %q names the .agents/ folder: write %q; ynh reads it from .agents/ when the harness keeps its artifacts there", pick, rest)
}
