package main

import (
	"fmt"

	"github.com/eyelock/ynh/internal/harness"
)

// cursorVendor is the vendor name a Cursor delegate runs on.
const cursorVendor = "cursor"

// cursorDelegateRefusal is why the delegate h cannot run on vendorName as a
// delegate, "" when it can. A delegate session starts in its parent's folder,
// but cursor-agent runs in ynh's sealed snapshot of the harness, the only
// place the harness's instructions, rules, skills, agents and MCP servers
// reach it as files. Started in the parent's folder it would run without them,
// and trusting that folder would widen the trust gate (ynh #1110). The real
// fix is ynh #1098 (v0.19.0). It reads nothing and writes nothing.
func cursorDelegateRefusal(h *harness.Harness, vendorName string) string {
	if vendorName != cursorVendor {
		return ""
	}
	return fmt.Sprintf("delegate %s runs on Cursor: a Cursor delegate would run in ynh's snapshot of the harness, "+
		"not in its parent's folder, so it cannot change the project it was asked to work on, and what it writes "+
		"lands in a snapshot that later runs reuse. Nothing was started or written. "+
		"Run %s on another vendor (set YNH_VENDOR, or its default_vendor). "+
		"Cursor delegates are planned for v0.19.0 (ynh #1098)",
		h.Name, h.Name)
}

// delegateRefusal is why the delegate h cannot run on vendorName as a
// delegate, "" when it can: the Codex skills refusal (ynh #1097) or the
// Cursor refusal (ynh #1110).
func delegateRefusal(h *harness.Harness, vendorName string) string {
	if why := codexSkillsRefusal(h, vendorName); why != "" {
		return why
	}
	return cursorDelegateRefusal(h, vendorName)
}
