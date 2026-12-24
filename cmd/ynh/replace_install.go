// Replacing an installed copy with its source as it is now. An update must not
// copy over the old files: what upstream deleted would stay installed.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/pathutil"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/warn"
)

// refuseToReplace says why dir must not be replaced, or "" if it is an
// installed copy under harnessesDir. It only reads: replacing deletes the old
// copy, so a user's own tree, however it is reached, is refused here.
func refuseToReplace(harnessesDir, dir string) string {
	info, err := os.Lstat(dir)
	if err != nil {
		return err.Error()
	}
	if !info.IsDir() {
		return "it is not a directory of its own"
	}
	// Links are resolved, so that a linked parent cannot lead outside.
	root, err := filepath.EvalSymlinks(harnessesDir)
	if err != nil {
		return err.Error()
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err.Error()
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "it is not inside " + harnessesDir
	}
	if _, err := os.Lstat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		return "it is a Git working copy, which an install never is"
	}
	return ""
}

// fetchedSubdir returns the folder sub of the fetched repository at repo. The
// repository's owner chooses what is in it, so a sub that links outside is
// refused: it would otherwise be read, written to and installed from the
// user's own filesystem. A link that stays inside the repository is followed.
func fetchedSubdir(repo, sub string) (string, error) {
	if err := pathutil.CheckSubpath(sub); err != nil {
		return "", fmt.Errorf("invalid --path: %w", err)
	}
	dir := filepath.Join(repo, sub)
	real, err := filepath.EvalSymlinks(dir)
	if os.IsNotExist(err) {
		return "", fmt.Errorf("path %q not found in source", sub)
	}
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q links outside the source repository", sub)
	}
	return dir, nil
}

// cacheFolderName matches the name of a cache entry, which is what an earlier
// ynh named a harness it made from a repository with no manifest.
var cacheFolderName = regexp.MustCompile(`--[0-9a-f]{8}$`)

// synthesizedName is the name an update gives a source with no manifest: the
// installed one if it came from a cache folder, whose name differs from one
// fetch to another, and otherwise "", the source folder's own name.
func synthesizedName(installed string) string {
	if cacheFolderName.MatchString(installed) {
		return installed
	}
	return ""
}

// renameInstall is os.Rename, replaced by the test that fails a swap.
var renameInstall = os.Rename

// replaceInstalledCopy makes the installed copy at dir match the harness source
// at src, with ins as its install record. The new copy is built beside the
// install and swapped in, so a failure leaves the old one as it was.
func replaceInstalledCopy(dir, src string, ins *plugin.InstalledJSON) error {
	if reason := refuseToReplace(config.HarnessesDir(), dir); reason != "" {
		return fmt.Errorf("refusing to replace %s: %s", dir, reason)
	}
	// The "." name without "--" is never listed as a harness.
	stage, err := os.MkdirTemp(config.HarnessesDir(), ".update-")
	if err != nil {
		return fmt.Errorf("creating staging directory: %w", err)
	}
	// Set when the stage holds the only copy of the old install.
	keepStage := false
	defer func() {
		if keepStage {
			return
		}
		if err := os.RemoveAll(stage); err != nil {
			warn.Print(os.Stderr, warn.Warning{Message: fmt.Sprintf("could not remove %s: %v", stage, err)})
		}
	}()
	fresh, old := filepath.Join(stage, "new"), filepath.Join(stage, "old")
	if err := assembler.CopyInstall(src, fresh); err != nil {
		return fmt.Errorf("copying harness: %w", err)
	}
	if _, err := migration.FormatChain().Run(fresh); err != nil {
		return fmt.Errorf("migrating installed harness format: %w", err)
	}
	if err := plugin.SaveInstalledJSON(fresh, ins); err != nil {
		return err
	}
	if err := renameInstall(dir, old); err != nil {
		return fmt.Errorf("moving the old copy aside: %w", err)
	}
	if err := renameInstall(fresh, dir); err != nil {
		if back := renameInstall(old, dir); back != nil {
			keepStage = true
			return fmt.Errorf("installing the new copy: %w (and restoring the old one: %w); the old copy is at %s", err, back, old)
		}
		return fmt.Errorf("installing the new copy: %w", err)
	}
	return nil
}
