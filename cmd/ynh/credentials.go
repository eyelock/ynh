// Credentials in a source URL: ynh keeps none, and removes those an earlier
// ynh stored.

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/namespace"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/warn"
)

const credentialHelperFix = "For a private repository, set up a Git credential helper (for GitHub: gh auth setup-git)."

// dropSourceCredentials returns url without its credential, saying so when it
// held one.
func dropSourceCredentials(url string) string {
	clean, credential := namespace.SplitCredentials(url)
	if credential == "" {
		return url
	}
	warn.Print(os.Stderr, warn.Warning{
		Message: "removed the credentials from the source URL: ynh neither stores nor uses them",
		Fix:     credentialHelperFix,
	})
	return clean
}

// scrubStoredCredentials rewrites each install whose record holds a credential,
// as an ynh before 0.19.5 wrote it. A failure is a warning, so that one bad
// install does not stop every command; the next command tries again.
func scrubStoredCredentials() {
	entries, err := os.ReadDir(config.HarnessesDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(config.HarnessesDir(), e.Name())
		ins, err := plugin.LoadInstalledJSON(dir)
		if errors.Is(err, os.ErrNotExist) {
			// An install old enough to keep its record in .ynh-plugin/.
			if _, merr := migration.FormatChain().Run(dir); merr != nil {
				continue
			}
			ins, err = plugin.LoadInstalledJSON(dir)
		}
		if err != nil {
			continue
		}
		clean, credential := namespace.SplitCredentials(ins.Source)
		if credential == "" {
			continue
		}
		// The folder's last segment is the harness name; a name holds no "--".
		name := e.Name()
		if i := strings.LastIndex(name, "--"); i >= 0 {
			name = name[i+len("--"):]
		}
		id := namespace.CanonicalID(clean, name)
		if err := scrubInstall(dir, id, name, clean, credential, ins); err != nil {
			warn.Print(os.Stderr, warn.Warning{
				// An error can quote a path that holds the credential.
				Message: fmt.Sprintf("could not remove the stored credentials of %s: %s", id, strings.ReplaceAll(err.Error(), credential+"@", "")),
				Fix:     "Make ynh's home writable and run the command again, or delete the install under " + config.HarnessesDir() + ".",
			})
			continue
		}
		warn.Print(os.Stderr, warn.Warning{
			Message: fmt.Sprintf("removed the credentials an earlier ynh stored for %s. They were on disk in plain text: replace the token", id),
			Fix:     credentialHelperFix,
		})
	}
}

// scrubInstall moves one install to the id it has without the credential. The
// record is rewritten last, so a run that stops part way is done again.
func scrubInstall(dir, id, name, clean, credential string, ins *plugin.InstalledJSON) error {
	// Every id and URL that held the credential held it as "<credential>@".
	marker := credential + "@"

	newDir := harness.InstalledDirByID(id)
	// The same harness may already be installed without the credential. No
	// command takes an id holding "@", so the old copy is then only a leftover.
	leftover := false
	if newDir != dir {
		if _, err := os.Stat(newDir); err == nil {
			leftover = true
		} else if err := os.Rename(dir, newDir); err != nil {
			return err
		}
	}

	launcher := filepath.Join(config.BinDir(), name)
	if body, err := os.ReadFile(launcher); err == nil && strings.Contains(string(body), marker) {
		if err := generateLauncher(name, id); err != nil {
			return err
		}
	}

	store, err := loadTrustStore()
	if err != nil {
		return err
	}
	changed := false
	for key := range store.Harnesses {
		if strings.Contains(key, marker) {
			delete(store.Harnesses, key)
			changed = true
		}
	}
	if changed {
		if err := saveTrustStore(store); err != nil {
			return err
		}
	}

	if err := resolver.ReplaceCachedOrigin(ins.Source, clean); err != nil {
		return err
	}

	if leftover {
		return os.RemoveAll(dir)
	}
	ins.Source = clean
	ins.Namespace = strings.ReplaceAll(ins.Namespace, marker, "")
	return plugin.SaveInstalledJSON(newDir, ins)
}
