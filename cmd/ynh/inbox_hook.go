package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/presence"
)

// The inbox hooks tell a live interactive session that a task is waiting in
// its harness's mailbox (docs/delegate-sessions.md, "Delegating to a live
// session"), and that a delegate of its own asked a question or finished
// ("Notices to the owning session"). ynh adds a before_prompt and an on_stop
// hook to such a session; each runs `ynh inbox-hook`, which prints those lines
// when there is something to say and nothing otherwise.
//
// How each hook's output reaches the model differs by vendor (spike ynh #907,
// Claude Code 2.1.326, Codex 0.166.0, Copilot CLI 1.0.113):
//
//	before_prompt   Claude Code and Codex: plain stdout.
//	                Copilot CLI: {"additionalContext": "..."} (plain stdout is lost).
//	on_stop         all three: only the block JSON {"decision":"block","reason":...}
//	                reaches the model, and it then continues into inbox_take.
//
// OpenCode's generated plugin drops hook output (spike ynh #1320), so there the
// two hooks only record when a turn starts and ends. The plugin instead runs
// `ynh inbox-hook --event deliver` while the session is open and adds what it
// prints to the session (session.synthetic).

// The hook events the inbox uses, as ynh's canonical names.
const (
	inboxEventBeforePrompt = "before_prompt"
	inboxEventOnStop       = "on_stop"
	// Not a vendor hook: what OpenCode's plugin polls with.
	inboxEventDeliver = "deliver"
)

// inboxHookCommand is the command line of one inbox hook. The session id is
// not in it (the snapshot is shared by every run of the harness): the hook
// reads it from YNH_SESSION_ID.
func inboxHookCommand(exe, runName, vendorName, event string) string {
	return shellQuote(exe) + " inbox-hook --harness " + shellQuote(runName) + " --vendor " + vendorName + " --event " + event
}

// withInboxHooks returns a copy of p whose hooks include the inbox's
// before_prompt and on_stop hooks, after the harness's own. p is not changed.
func withInboxHooks(p *harness.Harness, exe, runName, vendorName string) *harness.Harness {
	cp := *p
	cp.Hooks = make(map[string][]plugin.HookEntry, len(p.Hooks)+2)
	for k, v := range p.Hooks {
		cp.Hooks[k] = slices.Clone(v)
	}
	for _, ev := range []string{inboxEventBeforePrompt, inboxEventOnStop} {
		cp.Hooks[ev] = append(cp.Hooks[ev], plugin.HookEntry{Command: inboxHookCommand(exe, runName, vendorName, ev), Timeout: 10})
	}
	return &cp
}

// waitingLine is the line the model is given: finish what the person asked
// first (D7), say a task is waiting and from whom, then take it.
func waitingLine(es []delegation.InboxEntry) string {
	var from []string
	for _, e := range es {
		if !slices.Contains(from, e.Parent) {
			from = append(from, e.Parent)
		}
	}
	noun := "task"
	if len(es) != 1 {
		noun = "tasks"
	}
	return fmt.Sprintf("ynh inbox: %d %s waiting in your inbox from %s. Finish what the person asked first, tell them a task is waiting and from whom, then call inbox_take.",
		len(es), noun, strings.Join(from, ", "))
}

// noticeLine is the line the model is given about its delegates: which
// delegate and handle, and whether it asks or has finished. It carries none of
// the delegate's own words, which the model reads with delegate_status: the
// line is also typed into the terminal.
func noticeLine(ns []delegation.Notice) string {
	var said []string
	for _, n := range ns {
		what := "asks a question"
		if n.Kind == delegation.NoticeFinished {
			what = "has finished (" + noticeState(n.Status) + ")"
		}
		said = append(said, fmt.Sprintf("%s (%s) %s", n.Delegate, n.Handle, what))
	}
	return "ynh delegates: " + strings.Join(said, "; ") + ". Finish what the person asked first, then call delegate_status with each task_id; answer a question with delegate_reply."
}

// noticeState is a final status in the words delegate_status uses.
func noticeState(s delegation.Status) string {
	switch s {
	case delegation.StatusSucceeded:
		return "completed"
	case delegation.StatusCancelled:
		return "canceled"
	}
	return string(s)
}

// joinLines joins the lines that have something to say.
func joinLines(lines ...string) string {
	return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return l == "" }), " ")
}

// inboxHookOutput is what the hook prints for vendorName and event, "" when
// nothing is to be said. announced is the set of task handles an on_stop hook
// or a deliver has already woken the model for in this session: a task is announced once,
// so a model that declines it is not woken again in a loop. stopActive is the
// vendor's own sign that this stop is the continuation a block caused. ns are
// the delegate notices not yet told; whenever anything is printed they are in
// it, so the caller drops them.
func inboxHookOutput(vendorName, event string, es []delegation.InboxEntry, ns []delegation.Notice, announced map[string]bool, stopActive bool) (string, []string) {
	if len(es) == 0 && len(ns) == 0 {
		return "", nil
	}
	var tasks, notices string
	if len(es) > 0 {
		tasks = waitingLine(es)
	}
	if len(ns) > 0 {
		notices = noticeLine(ns)
	}
	line := joinLines(tasks, notices)
	switch event {
	case inboxEventBeforePrompt:
		if vendorName == "copilot" {
			b, _ := json.Marshal(map[string]string{"additionalContext": line})
			return string(b), nil
		}
		return line, nil
	case inboxEventOnStop, inboxEventDeliver:
		if stopActive {
			return "", nil
		}
		var fresh []string
		for _, e := range es {
			if !announced[e.Handle] {
				fresh = append(fresh, e.Handle)
			}
		}
		if len(fresh) == 0 && len(ns) == 0 {
			return "", nil
		}
		if len(fresh) == 0 {
			line = notices // the tasks were announced already
		}
		if event == inboxEventDeliver {
			return line, fresh
		}
		b, _ := json.Marshal(map[string]string{"decision": "block", "reason": line})
		return string(b), fresh
	}
	return "", nil
}

// cmdInboxHook is the hook the inbox adds to an interactive session.
//
//	ynh inbox-hook --harness <run name> --vendor <vendor> --event <before_prompt|on_stop|deliver>
//
// It never fails the session: a mailbox it cannot read prints nothing.
func cmdInboxHook(args []string, stdin io.Reader, stdout io.Writer) error {
	var run, vendorName, event string
	for i := 0; i < len(args); i += 2 {
		if i+1 >= len(args) {
			return fmt.Errorf("%s requires a value\nusage: ynh inbox-hook --harness <run name> --vendor <vendor> --event <before_prompt|on_stop|deliver>", args[i])
		}
		switch args[i] {
		case "--harness":
			run = args[i+1]
		case "--vendor":
			vendorName = args[i+1]
		case "--event":
			event = args[i+1]
		default:
			return fmt.Errorf("unknown flag %s\nusage: ynh inbox-hook --harness <run name> --vendor <vendor> --event <before_prompt|on_stop|deliver>", args[i])
		}
	}
	if run == "" || vendorName == "" || (event != inboxEventBeforePrompt && event != inboxEventOnStop && event != inboxEventDeliver) {
		return fmt.Errorf("usage: ynh inbox-hook --harness <run name> --vendor <vendor> --event <before_prompt|on_stop|deliver>")
	}
	session := os.Getenv(inboxSessionEnv)
	if event == inboxEventDeliver {
		return deliverInbox(run, vendorName, session, stdout)
	}
	// The vendor's own idle signal, for the typed nudge: a prompt about to be
	// answered makes the session busy; a stop that is not continued makes it
	// idle. Kept whether or not a task waits, and whether or not idle_nudge is on.
	// The idle notice waits on the same turn edges: it does not ring a session
	// that is in the middle of a turn.
	if event == inboxEventBeforePrompt {
		presence.SetIdle(session, false)
		writeActivity(session, activityBusy)
	} else {
		writeActivity(session, activityIdle)
	}
	// Nothing this prints would reach OpenCode's model, so nothing is told or
	// dropped here: deliver does that.
	if vendorName == "opencode" {
		if event == inboxEventOnStop {
			presence.SetIdle(session, true)
		}
		return nil
	}
	es, err := delegation.Inbox(run)
	if err != nil {
		es = nil
	}
	ns := delegation.Notices(session)
	if len(es) == 0 && len(ns) == 0 {
		if event == inboxEventOnStop {
			presence.SetIdle(session, true)
		}
		return nil
	}
	var in struct {
		StopHookActive bool `json:"stop_hook_active"`
	}
	_ = json.NewDecoder(stdin).Decode(&in)
	announced := readAnnounced(session)
	out, fresh := inboxHookOutput(vendorName, event, es, ns, announced, in.StopHookActive)
	if event == inboxEventOnStop {
		// A block makes the model continue into the task: still busy.
		presence.SetIdle(session, out == "")
	}
	if out == "" {
		return nil
	}
	if len(fresh) > 0 {
		writeAnnounced(session, announced, fresh)
	}
	delegation.DropNotices(ns) // each notice is told once
	if event == inboxEventOnStop {
		// The block that delivers it starts a turn no before_prompt will mark,
		// so the session is busy again, not idle: the idle notice must not ring
		// for what the model already has.
		writeActivity(session, activityBusy)
	}
	_, err = fmt.Fprintln(stdout, out)
	return err
}

// deliverInbox prints the line for what the session has not been told of yet,
// nothing when there is none, and records it as told. The plugin may poll twice
// at once (OpenCode can set a plugin up more than once), so a lock makes each
// task and notice one delivery.
func deliverInbox(run, vendorName, session string, stdout io.Writer) error {
	p := announcedPath(session)
	if p == "" {
		return nil
	}
	es, err := delegation.Inbox(run)
	if err != nil {
		es = nil
	}
	// Looked at before the lock too, so a poll with nothing waiting writes nothing.
	if len(es) == 0 && len(delegation.Notices(session)) == 0 {
		return nil
	}
	unlock, err := assembler.LockRunDir(p + ".lock")
	if err != nil {
		return nil
	}
	defer unlock()
	ns := delegation.Notices(session)
	announced := readAnnounced(session)
	out, fresh := inboxHookOutput(vendorName, inboxEventDeliver, es, ns, announced, false)
	if out == "" {
		return nil
	}
	if _, err := fmt.Fprintln(stdout, out); err != nil {
		return err
	}
	if len(fresh) > 0 {
		writeAnnounced(session, announced, fresh)
	}
	delegation.DropNotices(ns)
	// The line starts a turn no before_prompt marks.
	presence.SetIdle(session, false)
	writeActivity(session, activityBusy)
	return nil
}

func announcedPath(session string) string {
	if session == "" || strings.ContainsAny(session, `/\`) {
		return ""
	}
	return filepath.Join(presence.Dir(), session+".announced")
}

func readAnnounced(session string) map[string]bool {
	out := map[string]bool{}
	p := announcedPath(session)
	if p == "" {
		return out
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return out
	}
	for _, h := range strings.Fields(string(data)) {
		out[h] = true
	}
	return out
}

func writeAnnounced(session string, announced map[string]bool, fresh []string) {
	p := announcedPath(session)
	if p == "" {
		return
	}
	for _, h := range fresh {
		announced[h] = true
	}
	var all []string
	for h := range announced {
		all = append(all, h)
	}
	slices.Sort(all)
	_ = os.WriteFile(p, []byte(strings.Join(all, "\n")+"\n"), 0o644)
}
