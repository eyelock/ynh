package main

import (
	"fmt"

	"github.com/eyelock/ynh/internal/harness"
)

// cursorVendor is the vendor name a Cursor delegate runs on.
const cursorVendor = "cursor"

// cursorDelegateRefusal is why the delegate h cannot run on vendorName as a
// delegate, "" when it can. A delegate session starts in its parent's folder,
// but cursor-agent would run in ynh's sealed snapshot of the harness: a
// delegate is not yet given the plugin a person's own run gets (ynh #1295),
// and trusting the parent's folder would widen the trust gate (ynh #1110). It
// reads nothing and writes nothing.
func cursorDelegateRefusal(h *harness.Harness, vendorName string) string {
	if vendorName != cursorVendor {
		return ""
	}
	return fmt.Sprintf("delegate %s runs on Cursor: a Cursor delegate would run in ynh's snapshot of the harness, "+
		"not in its parent's folder, so it cannot change the project it was asked to work on, and what it writes "+
		"lands in a snapshot that later runs reuse. Nothing was started or written. "+
		"Run %s on another vendor (set YNH_VENDOR, or its default_vendor). "+
		"Cursor delegates are not available yet",
		h.Name, h.Name)
}

// delegateRefusal is why the delegate h cannot run on vendorName as a
// delegate, "" when it can: the Cursor refusal (ynh #1110). A Codex delegate
// that carries skills is not refused: it runs with a per-session Codex home
// (ynh #1098).
func delegateRefusal(h *harness.Harness, vendorName string) string {
	return cursorDelegateRefusal(h, vendorName)
}
