package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/sources"
)

// isLocalPath determines if a source string refers to a local filesystem path.
func isLocalPath(source string) bool {
	if strings.HasPrefix(source, ".") || strings.HasPrefix(source, "/") {
		return true
	}
	if _, err := os.Stat(source); err == nil {
		return true
	}
	return false
}

// loadOrSynthesizeHarness loads a harness from a directory. The format chain
// runs first and refuses a manifest ynh no longer reads. If no manifest
// exists but AGENTS.md or instructions.md does, a minimal plugin.json is
// synthesized so the install flow works unchanged.
func loadOrSynthesizeHarness(dir string) (*harness.Harness, error) {
	return loadOrSynthesizeHarnessAs(dir, "")
}

// loadOrSynthesizeHarnessAs is loadOrSynthesizeHarness, naming a source that
// has no manifest name rather than after its folder ("" keeps the folder's).
func loadOrSynthesizeHarnessAs(dir, name string) (*harness.Harness, error) {
	// Before anything else, so absence is reported as absence rather than
	// falling through to the manifest message below.
	if err := checkSourceDir(dir); err != nil {
		return nil, err
	}

	if _, err := migration.FormatChain().Run(dir); err != nil {
		return nil, err
	}

	// A ynh harness, or an Agent Plugins package, which LoadDir derives a
	// harness from in memory: the package is never written to.
	if harness.IsHarnessDir(dir) {
		return harness.LoadDir(dir)
	}

	// No manifest: try to synthesize from AGENTS.md or instructions.md
	if assembler.FindInstructionsFile(dir) == "" {
		return nil, fmt.Errorf("directory %q has no harness manifest or AGENTS.md", dir)
	}

	if name == "" {
		name = filepath.Base(dir)
	}
	// Never write the manifest through a link the source ships.
	if err := plugin.CheckMetadataDir(dir); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(plugin.PluginPath(dir)); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return nil, fmt.Errorf("%s must not be a symbolic link", plugin.PluginPath(dir))
	}
	hj := &plugin.HarnessJSON{
		Name:    name,
		Version: "0.0.0",
	}
	if err := plugin.SavePluginJSON(dir, hj); err != nil {
		return nil, fmt.Errorf("writing synthesized plugin.json: %w", err)
	}

	return harness.LoadDir(dir)
}

// verifyResolvedSHA checks that the working tree at repoDir is at the declared
// commit SHA. The marketplace schema says: when both ref and sha are present,
// ref controls what is fetched; sha is verified against the fetched commit.
// An empty wantSHA is a no-op. Short SHAs are matched as a prefix of HEAD.
func verifyResolvedSHA(repoDir, wantSHA string) error {
	if wantSHA == "" {
		return nil
	}
	out, err := exec.Command("git", "-C", repoDir, "rev-parse", "HEAD").Output()
	if err != nil {
		return fmt.Errorf("verifying sha: reading HEAD of %s: %w", repoDir, err)
	}
	got := strings.TrimSpace(string(out))
	if !strings.HasPrefix(got, wantSHA) {
		return fmt.Errorf("sha mismatch: registry entry declared %s but fetched commit is %s", wantSHA, got)
	}
	return nil
}

// checkSourceDir reports why a path cannot be a harness source, distinguishing
// "not there" from "there but not a harness".
//
// Both were reported as "has no harness manifest or AGENTS.md", which asserts
// the second, so a caller who mistyped a path went looking for a missing
// manifest instead of a missing directory. That cost real diagnosis time when
// a downstream tool built a path that had never existed and the error read as
// "your harness is malformed" (#334).
//
// `--path` already got this right, which is what made the inconsistency
// visible: it stats the joined directory and says plainly that it is not
// found.
func checkSourceDir(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("directory %q not found", dir)
		}
		return fmt.Errorf("reading %q: %w", dir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("%q is not a directory", dir)
	}
	return nil
}

// refuseBareRepoRoot refuses a remote install that named only a repository
// when its root is not a harness (no manifest, no plugin package). The root's
// AGENTS.md is then the repository's own guide, not a harness, so nothing is
// synthesized: the harnesses the repository holds are listed with the command
// to install each, and the install exits non-zero. A root that is a harness
// returns nil and installs as before.
//
// The format chain runs first, as loadOrSynthesizeHarness would, so a root in
// the legacy layout is converted and is then a harness; the chain also refuses
// a manifest ynh no longer reads. It is meant to run inside
// resolver.EnsureRepoChecked, which removes a clone this install just made
// when it returns an error, while the cache entry's lock is still held.
func refuseBareRepoRoot(source, repoDir string) error {
	if _, err := migration.FormatChain().Run(repoDir); err != nil {
		return err
	}
	if harness.IsHarnessDir(repoDir) {
		return nil
	}
	found, _ := sources.Discover(repoDir, 4)
	var lines strings.Builder
	for _, h := range found {
		rel, err := filepath.Rel(repoDir, h.Path)
		if err != nil || rel == "." {
			continue
		}
		fmt.Fprintf(&lines, "  ynh install %s --path %s    # %s\n", source, filepath.ToSlash(rel), h.Name)
	}
	msg := fmt.Sprintf("%s has no harness at its root, so nothing was installed.", source)
	if lines.Len() == 0 {
		return fmt.Errorf("%s", msg+" No harnesses were found in it either.")
	}
	return fmt.Errorf("%s It holds these harnesses; install one with:\n%s", msg, strings.TrimRight(lines.String(), "\n"))
}
