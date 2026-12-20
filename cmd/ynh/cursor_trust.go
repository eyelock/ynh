package main

import (
	"errors"
	"fmt"

	"github.com/eyelock/ynh/internal/vendor"
)

// cursorTrustLaunchArgs is --trust ("Trust the current workspace without
// prompting", cursor-agent 2026.11.05), or nil. It is passed only when the
// installed harness is accepted and current in `ynh trust`, the same rule as
// codexHookTrustLaunchArgs, all reading grantsFor: an unreviewed, changed or
// path-run harness gets no grant, and Cursor asks as it always did.
func cursorTrustLaunchArgs(adm Admission, vendorName string) []string {
	if !grantsFor(adm, vendorName, false, false).CursorTrust {
		return nil
	}
	return []string{"--trust"}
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
