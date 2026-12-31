package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/vendor"
)

// cursorVendor is Cursor's vendor name.
const cursorVendor = "cursor"

// checkCursorTrustFn is vendor.CheckCursorTrust; a variable so tests that
// stand in for the launch need no cursor-agent.
var checkCursorTrustFn = vendor.CheckCursorTrust

// cursorRoots is every folder cursor-agent will load as a workspace root: the
// work folder, then each --add-dir passed through to it. Cursor trims an added
// path, expands a leading ~ and reads a relative one from cwd, not from
// --workspace, so ynh asks about the same folder.
func cursorRoots(cwd string, vendorArgs []string) []string {
	roots := []string{cursorWorkFolder(cwd, vendorArgs)}
	for i, a := range vendorArgs {
		value, ok := strings.CutPrefix(a, "--add-dir=")
		if a == "--add-dir" && i+1 < len(vendorArgs) {
			value, ok = vendorArgs[i+1], true
		}
		value = strings.TrimSpace(value)
		if !ok || value == "" {
			continue
		}
		if value == "~" || strings.HasPrefix(value, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				value = filepath.Join(home, value[1:])
			}
		}
		if !filepath.IsAbs(value) {
			value = filepath.Join(cwd, value)
		}
		if value = filepath.Clean(value); !slices.Contains(roots, value) {
			roots = append(roots, value)
		}
	}
	return roots
}

// cursorWorkFolder is the folder cursor-agent will work in: the last
// --workspace passed through to it, else cwd, the folder ynh starts it in. A
// saved workspace's name is read as a path too, so it is refused unless such a
// folder exists and is trusted.
func cursorWorkFolder(cwd string, vendorArgs []string) string {
	folder := cwd
	for i, a := range vendorArgs {
		value, ok := strings.CutPrefix(a, "--workspace=")
		if a == "--workspace" && i+1 < len(vendorArgs) {
			value, ok = vendorArgs[i+1], true
		}
		if !ok {
			continue
		}
		if filepath.IsAbs(value) {
			folder = value
		} else {
			folder = filepath.Join(cwd, value)
		}
	}
	return folder
}

// resolveProjectCursorSession is --resume for a person's own Cursor run in the
// project: the newest chat this harness started in this folder, by the launch
// log. No fall back to Cursor's own "last session", which could be one the
// person started without ynh.
func resolveProjectCursorSession(cu *vendor.Cursor, harnessKey string) (string, error) {
	folder := cu.WorkDir
	id, err := cu.ResolveProjectSession(folder)
	switch {
	case err == nil:
		return id, nil
	case errors.Is(err, vendor.ErrNoResumableSession):
		return "", fmt.Errorf("no cursor session to resume for %s in %s: none started there by this harness; pass --resume=<session-id> to name one", harnessKey, folder)
	default:
		return "", fmt.Errorf("cannot find the cursor session to resume for %s in %s (%w); pass --resume=<session-id> to name one", harnessKey, folder, err)
	}
}
