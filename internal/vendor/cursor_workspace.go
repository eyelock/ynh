package vendor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// CheckCursorWorkspaceName refuses a --workspace value that cursor-agent would
// read as a saved workspace's name. cursor-agent looks the value up in
// ~/.cursor/cli-workspaces.json before it reads it as a path, and opens the
// folders saved there, so asking about the path would ask about the wrong
// folder (cursor-agent 2026.12.23). A file ynh cannot read refuses too.
func CheckCursorWorkspaceName(value string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("cannot tell whether --workspace %q is a saved Cursor workspace: %w", value, err)
	}
	file := filepath.Join(home, ".cursor", "cli-workspaces.json")
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var saved map[string]json.RawMessage
	if err == nil {
		err = json.Unmarshal(data, &saved)
	}
	if err != nil {
		return fmt.Errorf("cannot tell whether --workspace %q is a saved Cursor workspace in %s: %w", value, file, err)
	}
	// cursor-agent trims the value as JavaScript does before the lookup.
	name := strings.TrimFunc(value, func(r rune) bool {
		return r == '\uFEFF' || (r != '\u0085' && unicode.IsSpace(r))
	})
	if _, ok := saved[name]; ok {
		return fmt.Errorf("--workspace %q is a saved Cursor workspace in %s: Cursor would open the folders saved there, which ynh has not asked it about; pass a folder path (./name for a folder of the same name), and each other folder with --add-dir", value, file)
	}
	return nil
}
