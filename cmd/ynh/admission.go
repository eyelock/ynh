package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/eyelock/ynh/internal/agent"
	"github.com/eyelock/ynh/internal/harness"
)

// trustPurpose is what an Admission is asked for. It changes the words of a
// refusal ("refusing to run", "refusing to build an image of") and, for the
// same harness and trust record, one check: purposeRun and purposeResume
// (`ynh run` and `ynh agent run`, resumed or not) also refuse an installed
// harness whose digest is not the one YNH_EXPECT_TRUST_DIGEST names, when it
// is set (ynh #1025). No other purpose reads it (ynh #1006).
type trustPurpose string

const (
	purposeRun       trustPurpose = "run"
	purposeCheck     trustPurpose = "check"
	purposeSensors   trustPurpose = "sensors"
	purposeResume    trustPurpose = "resume"
	purposeDelegate  trustPurpose = "delegate"
	purposeImage     trustPurpose = "image"
	purposeImageFrom trustPurpose = "image-from"
)

// Admission is the one answer to "may this harness launch what it declares,
// and what does that unlock?". Only decideTrust and decideTrustIn make one:
// the unexported minted field is the token, so a consumer holding the zero
// Admission knows nobody decided and refuses (see Admission.err).
type Admission struct {
	minted bool

	// ID is the installed id, "" for a folder run.
	ID string
	// Harness is the harness as loaded, before a focus or profile reshapes it:
	// the form a trust record covers.
	Harness *harness.Harness
	// Status is the harness's trust state against the record. Zero for a
	// folder run, whose own commands are not checked.
	Status trustStatus
	// Trusted is true for an installed harness whose current commands match
	// an accepted record, or that has none. A folder run is never trusted:
	// the gate does not check its own commands (ynh #952).
	Trusted bool
	// Refusal is nil when the launch may go ahead, else an *untrustedError
	// (or the error that kept the gate from deciding).
	Refusal error
	// Record is the trust record the harness's id matched, nil when none did.
	Record *trustRecord
	// ContentChanged names the sources whose content differs from the record
	// (ynh #1026, C1): the harness runs, but narrowed to level none with no
	// MCP pre-approval. Empty when the content matches, when nothing is
	// accepted, and for a folder run, which has no record to compare.
	ContentChanged []string
	// ContentNote is why a record that lists no sources reads as changed (C3).
	ContentNote string
}

// contentNarrowed reports whether this launch loses its grants to a content
// change.
func (a Admission) contentNarrowed() bool {
	return a.minted && a.Refusal == nil && len(a.ContentChanged) > 0
}

// contentLine is the one line a launch prints when a content change narrowed
// it: what changed, and what it runs without. requested is a --auto-approve
// (or per-call) level wider than none, which is narrowed, not refused, and
// the line says so. "" when nothing was narrowed.
func (a Admission) contentLine(oneShot bool, requested string) string {
	if !a.contentNarrowed() {
		return ""
	}
	when := ""
	if a.Record != nil && a.Record.AcceptedAt != "" {
		when = " on " + a.Record.AcceptedAt
	}
	what := "its content changed since you accepted it" + when + " (" + strings.Join(a.ContentChanged, ", ") + ")"
	if a.ContentNote != "" {
		what = "its content is not covered by what you accepted" + when + " (accepted before content digests existed)"
	}
	runs := "so it runs without auto-approval"
	if oneShot {
		runs = "so it opens at none, with no MCP pre-approval"
		if requested != "" && requested != "none" {
			runs += " (--auto-approve " + requested + " is narrowed to none)"
		}
	}
	return fmt.Sprintf("%s: %s, %s. ynh trust accept %s restores it.", a.ID, what, runs, a.ID)
}

// err is the Admission's refusal, and a refusal too when nobody decided:
// a zero Admission is never an admission.
func (a Admission) err() error {
	if !a.minted {
		return fmt.Errorf("internal error: a launch path skipped the trust decision (decideTrust)")
	}
	return a.Refusal
}

// decideTrust is the only place that decides whether a harness may launch
// what it declares. id is the install id, "" for a folder run; p is the
// harness as loaded. It reads the operator's trust record.
func decideTrust(id string, p *harness.Harness, purpose trustPurpose, stderr io.Writer) Admission {
	store, err := loadTrustStore()
	if err != nil {
		name := id
		if p != nil {
			name = gateName(id, p)
		}
		return Admission{minted: true, ID: id, Harness: p, Refusal: untrustedf("refusing to %s: the trust record could not be read: %v", purposeVerb(purpose, name), err)}
	}
	return decideTrustIn(store, id, p, purpose, stderr)
}

// decideTrustIn is decideTrust against a trust store the caller already has,
// or builds (an image built --from has none: nothing is installed to look up).
func decideTrustIn(store trustStore, id string, p *harness.Harness, purpose trustPurpose, stderr io.Writer) Admission {
	adm := Admission{minted: true, ID: id, Harness: p}
	if p == nil {
		return adm
	}
	if id == "" {
		adm.Refusal = folderGate(p, store, stderr)
		return adm
	}
	adm.Status = trustStatusFor(id, p, store, nil)
	if rec, ok := store.Harnesses[id]; ok {
		adm.Record = &rec
	}
	if err := installedGate(id, p, store); err != nil {
		adm.Refusal = rewordRefusal(err, purpose, id)
		return adm
	}
	if purpose == purposeRun || purpose == purposeResume {
		if err := expectedDigestRefusal(adm.Status.Digest, id); err != nil {
			adm.Refusal = err
			return adm
		}
	}
	adm.Trusted = true
	// Admission never refuses a run for a content change (D5): it narrows what
	// the run is granted (C1). Only the launch may refuse, on Cursor, which
	// cannot hold none. Only a record that exists can be compared with.
	if c := adm.Status.Content; c != nil && adm.Record != nil && c.State == contentChanged {
		adm.ContentChanged = c.changedSources()
		if len(adm.ContentChanged) == 0 {
			adm.ContentChanged = []string{"no content digests recorded"}
		}
		adm.ContentNote = c.Note
	}
	return adm
}

// expectTrustDigestEnv is the operator's demand on the image it runs (ynh
// #1025, D1): `docker run -e YNH_EXPECT_TRUST_DIGEST=sha256:<64 hex>`.
const expectTrustDigestEnv = "YNH_EXPECT_TRUST_DIGEST"

var fullTrustDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// expectedDigestRefusal checks the trust digest this start computes against
// the one the operator expects, when they set one. It is checked in addition
// to the baked record, never instead of it, and only for the harness a run
// starts (a delegate's own digest is not the one the operator pinned). A value
// that is not a full sha256 digest, or one that differs, is a refusal: an
// expectation the operator set is a demand, not a grant. Unset changes nothing.
func expectedDigestRefusal(actual, id string) error {
	want, set := os.LookupEnv(expectTrustDigestEnv)
	if !set || want == "" {
		return nil
	}
	if !fullTrustDigest.MatchString(want) {
		return untrustedf("refusing to run %s: %s is %q, which is not a full trust digest (sha256: and 64 lowercase hex digits).\n"+
			"  Fix: pass the digest 'ynh image' printed or 'ynh trust show --image <ref>' lists, in full", id, expectTrustDigestEnv, want)
	}
	if want != actual {
		return untrustedf("refusing to run %s: its trust digest is not the one you expect.\n  expected: %s\n  actual:   %s\n"+
			"  Fix: review what it executes with 'ynh trust show %s', then expect the digest you accept, or unset %s", id, want, actual, id, expectTrustDigestEnv)
	}
	return nil
}

// purposeVerb is what a refusal says the launch was: "run <name>" or "build an
// image of <name>".
func purposeVerb(purpose trustPurpose, name string) string {
	if purpose == purposeImage || purpose == purposeImageFrom {
		return "build an image of " + name
	}
	return "run " + name
}

// rewordRefusal puts a refusal in the words of the purpose. The gate words
// everything as a run; an image build says so.
func rewordRefusal(err error, purpose trustPurpose, id string) error {
	if purpose != purposeImage && purpose != purposeImageFrom {
		return err
	}
	msg := strings.Replace(err.Error(), "refusing to run "+id, "refusing to build an image of "+id, 1)
	if isUntrusted(err) {
		return &untrustedError{msg: msg}
	}
	return err
}

// grants is everything an acceptance unlocks for one launch.
type grants struct {
	// MCPApprove: the tools of the harness's own MCP servers are approved on a
	// one-shot run (Claude Code's allow rule, Codex's approval mode, and
	// Copilot's one-shot approval of every tool, which covers them).
	MCPApprove bool
	// CopilotOneShot: a one-shot Copilot run may approve every tool.
	CopilotOneShot bool
	// AutoApprove: `ynh agent run --auto-approve` is accepted.
	AutoApprove bool
	// Workspace: the harness's requested workspace folders are granted.
	Workspace bool
	// CodexHooks: Codex trusts the run directory and the hooks written there.
	CodexHooks bool
	// CursorTrust: cursor-agent is passed --trust on an `ynh agent run` worker
	// (never on a person's own `ynh run`).
	CursorTrust bool
}

// grantsFor is the one table of what an acceptance unlocks, for the vendor
// the launch runs on. Every pre-approval in ynh reads it: no other site tests
// trust itself. Nothing is granted without an Admission that is trusted (an
// installed harness accepted and current, or with nothing to accept), and a
// one-shot run's MCP approval is never given to a harness that sets
// mcp_manual_approval. A grant a vendor has no mechanism for is false.
func grantsFor(adm Admission, vendorName string, oneShot, manualApproval bool) grants {
	if !adm.minted || !adm.Trusted || adm.Refusal != nil {
		return grants{}
	}
	return grants{
		MCPApprove:     oneShot && !manualApproval && !adm.contentNarrowed() && (vendorName == "claude" || vendorName == "codex" || vendorName == "copilot"),
		CopilotOneShot: oneShot && vendorName == "copilot",
		AutoApprove:    true,
		Workspace:      true,
		CodexHooks:     vendorName == "codex",
		CursorTrust:    vendorName == "cursor",
	}
}

// grantRows names each grant as docs/trust.md's per-vendor table does, in its
// order; a test holds the table to grantsFor.
var grantRows = []struct {
	Label string
	Get   func(grants) bool
}{
	{"Own MCP tools on a one-shot run", func(g grants) bool { return g.MCPApprove }},
	{"One-shot run approves every tool", func(g grants) bool { return g.CopilotOneShot }},
	{"`ynh agent run --auto-approve`", func(g grants) bool { return g.AutoApprove }},
	{"Workspace folders", func(g grants) bool { return g.Workspace }},
	{"Codex hooks and project trust", func(g grants) bool { return g.CodexHooks }},
	{"Cursor `--trust`, on the workers of `ynh agent run` only (a person's own `ynh run` never passes it)", func(g grants) bool { return g.CursorTrust }},
}

// agentAdmission is what `ynh agent run` hands the loop: the refusal, or the
// grants of a one-shot run on the backend the loop resolved.
func agentAdmission(adm Admission, backend string, manualApproval bool, requested string, folderTrusted bool) agent.Admission {
	if err := adm.err(); err != nil {
		return agent.Admission{Refusal: err}
	}
	// An agent worker is always one-shot (ynh #1058, N2).
	if err := oneShotRefusal(adm, folderTrusted); err != nil {
		return agent.Admission{Refusal: err}
	}
	g := grantsFor(adm, backend, true, manualApproval)
	return agent.Admission{MCPApprove: g.MCPApprove, AutoApprove: g.AutoApprove, ContentLine: adm.contentLine(true, requested), ContentNarrowed: adm.contentNarrowed()}
}
