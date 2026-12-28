// Seat presence: the record each `ynh run` writes while its session lives, and
// `ynh ps`, which lists them (docs/presence.md).

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/presence"
	"github.com/eyelock/ynh/internal/pslist"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

// startPresence records the session this run is about to launch and returns
// the function that ends it. The record is best effort: a failure to write it
// is reported on stderr and never stops the launch.
func startPresence(id, telemetryID, vendorName, harness string, oneShot, isDelegate, acceptsTasks bool, noTasksWhy string, endpoints []presence.Endpoint) func() {
	cwd, _ := os.Getwd()
	rec := presence.Record{SessionID: id, TelemetrySessionID: telemetryID, Harness: harness, Vendor: vendorName, Cwd: cwd, Mode: presence.ModeInteractive, AcceptsTasks: acceptsTasks && !isDelegate && !oneShot, Endpoints: endpoints}
	if !rec.AcceptsTasks && !isDelegate && !oneShot {
		rec.NoTasksReason = noTasksWhy
	}
	switch {
	case isDelegate:
		rec.Mode = presence.ModeDelegate
		rec.OwnerSession = ownerSession(os.Getenv(delegationRecordEnv))
		rec.Bead, rec.Log = recordBeadAndLog(os.Getenv(delegationRecordEnv))
	case oneShot:
		rec.Mode = presence.ModeOneShot
	}
	s, err := presence.Start(rec)
	if err != nil {
		fmt.Fprintf(os.Stderr, "presence: not recorded: %v\n", err)
		return func() {}
	}
	removePID := vendor.OnChildPID(s.SetVendorPID)
	return func() {
		removePID()
		s.End()
	}
}

// presenceEndpoints is what a run records of its open A2A endpoints: each
// delegate's name and card address, never its token.
func presenceEndpoints(o *openedEndpoints) []presence.Endpoint {
	if o == nil {
		return nil
	}
	var out []presence.Endpoint
	for _, e := range o.eps {
		out = append(out, presence.Endpoint{Name: e.Opts.Name, Delegate: e.Opts.Delegate, Card: e.CardURL})
	}
	return out
}

// ownerSession names the session that started a delegate: the one the record
// names, else (a record made before it was recorded) the newest
// non-delegate session of the parent harness in the folder the delegation
// record names. Empty when the record or such a session cannot be found.
func ownerSession(recordPath string) string {
	if recordPath == "" {
		return ""
	}
	rec, err := delegation.Load(recordPath)
	if err != nil {
		return ""
	}
	if rec.OwnerSession != "" {
		return rec.OwnerSession
	}
	// An old record names no owner: guess it.
	live, err := presence.List(false)
	if err != nil {
		return ""
	}
	owner := ""
	for _, e := range live {
		if e.Mode != presence.ModeDelegate && e.Cwd == rec.Folder && pslist.HarnessMatches(e.Harness, rec.Parent) {
			owner = e.SessionID // List is oldest first, so the newest wins
		}
	}
	return owner
}

// recordBeadAndLog are the bead and the output log the delegation record at
// path names; empty when there is none or the record cannot be read.
func recordBeadAndLog(path string) (bead, log string) {
	if path == "" {
		return "", ""
	}
	rec, err := delegation.Load(path)
	if err != nil {
		return "", ""
	}
	return rec.Bead, rec.Log
}

func cmdPs(args []string) error { return cmdPsTo(args, os.Stdout, os.Stderr) }

func cmdPsTo(args []string, stdout, stderr io.Writer) error {
	structured := detectJSONFormat(args)
	format, all := "text", false
	var name, owner string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--json":
			format = "json"
		case args[i] == "--all":
			all = true
		case args[i] == "--owner":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--owner requires a session")
			}
			i++
			owner = args[i]
		case strings.HasPrefix(args[i], "--owner="):
			owner = strings.TrimPrefix(args[i], "--owner=")
		case args[i] == "--format":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--format requires a value")
			}
			i++
			format = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("unknown flag: %s", args[i]))
			}
			if name != "" {
				return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("unexpected argument: %s", args[i]))
			}
			name = args[i]
		}
	}
	if name != "" && (owner != "" || all) {
		return cliError(stderr, structured, errCodeInvalidInput, "usage: ynh ps [--all] [--owner <session>] | ynh ps <session> (a named session is shown whatever its status, so no --all or --owner)")
	}
	if format != "text" && format != "json" {
		return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("invalid --format value %q (want text or json)", format))
	}
	var ownerID string
	if owner != "" {
		own, err := presence.Find(owner)
		if err != nil {
			return cliError(stderr, structured, errCodeInvalidInput, err.Error())
		}
		ownerID = own.SessionID
	}
	res, err := pslist.List(all || name != "")
	if err != nil {
		return err
	}
	switch {
	case name != "":
		id := strings.TrimPrefix(name, "ynh:")
		kept := []pslist.Session{}
		for _, s := range res.Sessions {
			if s.SessionID == id || s.Address == name {
				kept = append(kept, s)
			}
		}
		if len(kept) == 0 {
			return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("no session %q (see `ynh ps --all`)", name))
		}
		res.Sessions = kept
	case ownerID != "":
		kept := []pslist.Session{}
		for _, s := range res.Sessions {
			if s.OwnerSession == ownerID {
				kept = append(kept, s)
			}
		}
		res.Sessions = kept
	}
	if format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	if len(res.Sessions) == 0 {
		if ownerID != "" {
			if all {
				_, _ = fmt.Fprintf(stdout, "%s owns no session.\n", presence.Address(ownerID))
			} else {
				_, _ = fmt.Fprintf(stdout, "%s owns no live session.\n", presence.Address(ownerID))
			}
			return nil
		}
		_, _ = fmt.Fprintln(stdout, "No live sessions.")
		return nil
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ADDRESS\tHARNESS\tVENDOR\tMODE\tSTATUS\tSTATE\tBEAD\tPARENT\tWRAPPER\tVENDOR PID\tSTARTED\tCWD")
	for _, e := range res.Sessions {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\t%d\t%s\t%s\n", e.Address, e.Harness, e.Vendor, e.Mode,
			e.Status, e.State, dash(e.Bead), dash(e.Parent), e.WrapperPID, e.VendorPID, startedText(e.StartedAt), e.Cwd)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, s := range res.Sessions {
		for _, q := range s.OpenQuestions {
			_, _ = fmt.Fprintf(stdout, "%s: %s asks (waiting %s): %s\n", s.Address, q.Delegate,
				(time.Duration(q.WaitingSeconds) * time.Second).String(), q.Question)
		}
	}
	return nil
}

// liveSessionsOf lists the live sessions recorded for a harness's run name, in
// this YNH_HOME, oldest first. A dead or ended record is not live, so a
// crashed session never blocks a new one.
func liveSessionsOf(runName string) []presence.Entry {
	live, err := presence.List(false)
	if err != nil {
		return nil
	}
	var out []presence.Entry
	for _, e := range live {
		if e.Harness == runName {
			out = append(out, e)
		}
	}
	return out
}

// checkOnLive decides what a run does when a session of its harness is already
// live (docs/presence.md). flag is --on-live and setting the harness's on_live;
// the flag wins. "allow" starts the run quietly, "refuse" returns an error
// naming the live session and the way out, and neither (the default) warns on
// stderr and lets the run start.
func checkOnLive(runName, id, setting, flag string, stderr io.Writer) error {
	mode := setting
	if flag != "" {
		mode = flag
	}
	switch mode {
	case "", "refuse", "allow":
	default:
		return fmt.Errorf("--on-live and on_live take refuse or allow, not %q", mode)
	}
	if mode == "allow" {
		return nil
	}
	live := liveSessionsOf(runName)
	if len(live) == 0 {
		return nil
	}
	first := live[0]
	what := fmt.Sprintf("%s already has a live session: %s (%s, started %s, in %s)",
		id, first.Address, first.Mode, first.StartedAt.Local().Format("15:04:05"), first.Cwd)
	if len(live) > 1 {
		what += fmt.Sprintf(" and %d more", len(live)-1)
	}
	if mode == "refuse" {
		return fmt.Errorf("%s\n  Fix: use that session, end it, or run `ynh run --on-live=allow %s` to start another", what, id)
	}
	warn.Print(stderr, warn.Warning{
		Message: what + ". Starting another.",
		Fix:     "pass --on-live=refuse, or set on_live to refuse in the harness, to stop this",
	})
	return nil
}

// dash is s, or "-" when empty, so an empty table column stays a column.
func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// startedText is a start time for the table, "-" for a delegate known only
// from its endpoint, which has none.
func startedText(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format(time.DateTime)
}
