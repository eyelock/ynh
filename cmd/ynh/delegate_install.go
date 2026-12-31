// What installing an a2a delegate may not touch.

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
)

// A delegate is installed because another harness named it, not because the
// operator did, so it takes nothing from an install they already have: not the
// install under the same id, when that came from somewhere else or would move
// back to an older commit, and not a launcher that runs another id.

// refuseReplacement refuses a delegate install that would replace the install
// under id when it came from another source than next, when its source cannot
// be read, or when next's commit does not come after the installed one. It
// changes nothing.
func refuseReplacement(id string, next *plugin.InstalledJSON) error {
	have, err := installRecordOf(id)
	if errors.Is(err, fs.ErrNotExist) && have == nil {
		if _, serr := os.Lstat(harness.InstalledDirByID(id)); errors.Is(serr, fs.ErrNotExist) {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("%s is already installed and its source cannot be read (%w), so a delegate from %s does not replace it: run 'ynh uninstall %s' first",
			id, err, installSource(next), id)
	}
	if installSource(have) != installSource(next) {
		return fmt.Errorf("%s is already installed from %s, and this delegate comes from %s: a delegate never replaces an install from another source. Rename the delegate, or run 'ynh uninstall %s' first",
			id, installSource(have), installSource(next), id)
	}
	return refuseRollback(id, have, next)
}

// refuseRollback refuses a delegate install of one source that would move the
// install under id to a commit that does not descend from the installed one:
// an older commit, one on another line of history, or one whose history cannot
// be told. Commit dates are not used, since a commit may claim any date. A
// folder has no commit: the install points at the folder itself.
func refuseRollback(id string, have, next *plugin.InstalledJSON) error {
	switch next.SourceType {
	case "local", "source":
		return nil
	}
	if have.SHA == "" {
		return fmt.Errorf("%s is installed from %s with no recorded commit, so a delegate at commit %s does not replace it: run 'ynh uninstall %s' first",
			id, installSource(have), shortSHA(next.SHA), id)
	}
	if strings.EqualFold(have.SHA, next.SHA) {
		return nil
	}
	newer, err := resolver.DescendsFrom(next.Source, next.SHA, have.SHA)
	if err != nil {
		return fmt.Errorf("%s is installed at commit %s from %s, and whether commit %s comes after it cannot be told (%w): run 'ynh uninstall %s' first",
			id, shortSHA(have.SHA), installSource(have), shortSHA(next.SHA), err, id)
	}
	if !newer {
		return fmt.Errorf("%s is installed at commit %s from %s, and commit %s does not come after it: a delegate never moves an install back. Pin the delegate to a newer commit, or run 'ynh uninstall %s' first",
			id, shortSHA(have.SHA), installSource(have), shortSHA(next.SHA), id)
	}
	return nil
}

// installRecordOf reads the recorded source of the install under id, from
// where harness.LoadByID would take it, without loading the harness: a folder
// that has since gone is still where it came from. An error that is
// fs.ErrNotExist with no install directory means nothing is installed.
func installRecordOf(id string) (*plugin.InstalledJSON, error) {
	ptr, err := harness.LoadPointerByID(id)
	if err != nil {
		return nil, err
	}
	if name, ok := strings.CutPrefix(id, "local/"); ok && ptr == nil {
		if ptr, err = harness.LoadPointer(name); err != nil {
			return nil, err
		}
	}
	if ptr != nil {
		return &ptr.InstalledJSON, nil
	}
	return plugin.LoadInstalledJSON(harness.InstalledDirByID(id))
}

// installSource is where an install record says its harness came from, in a
// form equal for two spellings of one source: a folder, or a repository and
// the path in it. The ref is not part of it, so one source at another commit
// is the same source (refuseRollback judges the commit).
func installSource(ins *plugin.InstalledJSON) string {
	switch ins.SourceType {
	case "local", "source":
		return "folder " + realDir(filepath.Join(ins.Source, ins.Path))
	}
	s := "repository " + normalizeSourceURL(ins.Source)
	if p := cleanSubpath(ins.Path); p != "" {
		s += " (path " + p + ")"
	}
	return s
}

// launcherTaken reports whether the launcher called name is there and does not
// run id, so a delegate install leaves it as it is.
func launcherTaken(name, id string) bool {
	body, err := os.ReadFile(filepath.Join(config.BinDir(), name))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	return err != nil || !strings.Contains(string(body), fmt.Sprintf("ynh run %q", id))
}
