package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/eyelock/ynh/internal/harness"
)

// unlockVendors are the vendors an acceptance is reported against, in the
// order docs/trust.md's grants table lists them.
var unlockVendors = []struct{ Name, Heading string }{
	{"claude", "Claude Code"},
	{"codex", "Codex"},
	{"copilot", "Copilot"},
	{"cursor", "Cursor"},
	{"opencode", "OpenCode"},
}

// vendorUnlock is what an acceptance unlocks on one vendor: the grants of a
// one-shot run, by name.
type vendorUnlock struct {
	Vendor  string   `json:"vendor"`
	Unlocks []string `json:"unlocks"`
}

// unlocksFor reads grantsFor for every vendor, for an accepted (trusted)
// harness. manualApproval is the harness's mcp_manual_approval.
func unlocksFor(manualApproval bool) []vendorUnlock {
	trusted := Admission{minted: true, Trusted: true}
	out := make([]vendorUnlock, 0, len(unlockVendors))
	for _, v := range unlockVendors {
		g := grantsFor(trusted, v.Name, true, manualApproval)
		u := vendorUnlock{Vendor: v.Name, Unlocks: []string{}}
		for _, row := range grantRows {
			if row.Get(g) {
				u.Unlocks = append(u.Unlocks, row.Label)
			}
		}
		out = append(out, u)
	}
	return out
}

// printUnlocks says, after an acceptance, what it unlocks on each vendor.
func printUnlocks(w io.Writer, manualApproval bool) {
	_, _ = fmt.Fprint(w, formatUnlocks(unlocksFor(manualApproval)))
}

func formatUnlocks(us []vendorUnlock) string {
	var b strings.Builder
	b.WriteString("  What this acceptance unlocks, by vendor (a one-shot run; see docs/trust.md#what-follows-trust):\n")
	for _, u := range us {
		heading := u.Vendor
		for _, v := range unlockVendors {
			if v.Name == u.Vendor {
				heading = v.Heading
			}
		}
		fmt.Fprintf(&b, "    %-13s %s\n", heading+":", strings.Join(u.Unlocks, "; "))
	}
	return b.String()
}

// printNoUnlocks is the folder-run counterpart: a run from a folder is never
// trusted, so accepting its remote includes unlocks none of the above.
func printNoUnlocks(w io.Writer) {
	_, _ = fmt.Fprintln(w, "  This unlocks none of the per-vendor approvals: a run from a folder is never trusted (install it and run 'ynh trust accept' for those; see docs/trust.md#what-follows-trust).")
}

// manualApprovalOf is the harness's own mcp_manual_approval. A profile that
// sets it differently changes the MCP row for runs of that profile only.
func manualApprovalOf(p *harness.Harness) bool { return p != nil && p.MCPManualApproval }
