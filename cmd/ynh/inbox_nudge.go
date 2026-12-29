package main

import (
	"fmt"
	"io"
	"slices"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/presence"
	"github.com/eyelock/ynh/internal/vendor"
)

// The typed nudge (docs/delegate-sessions.md, "The typed nudge"): with the
// nudge on (idle_nudge, or by default for a harness with A2A delegates), `ynh
// run` types the inbox's line into an interactive session that takes tasks,
// when the vendor has reported the session idle (the inbox's on_stop hook) and
// a task or a delegate's notice waits that the model has not been told of. A
// permission prompt is raised within a turn, when the session is not idle.
// The vendor-side rules (a person typing, unsent text, output quiet, one line)
// live in internal/vendor; this file decides what is due.

// nudgeNotice is what a run says when idle_nudge is set and nothing will be
// typed, "" when the nudge will run. why is the inbox's refusal, "" when the
// session takes tasks.
func nudgeNotice(want, wired bool, why string) string {
	switch {
	case !want:
		return ""
	case !vendor.NudgeSupported:
		return "idle_nudge is set, but typing a nudge is not supported on this platform: ynh leaves the terminal to the vendor"
	case !wired && why != "":
		return "idle_nudge is set, but this session takes no tasks, so no nudge is typed: " + why
	case !wired:
		return "idle_nudge is set, but this session takes no tasks, so no nudge is typed"
	}
	return ""
}

// questionOutstanding reports whether a delegate of this session (a delegation
// of parent started from folder, the pair the session's delegate_* tools
// use) has a question open and is not finished. Such a question may be on
// screen as a client dialog (an elicitation put to this session's client) or
// waiting for the model's delegate_reply: either way a typed line could land
// in it or answer it, so the nudge is held until it is answered or lapses.
func questionOutstanding(parent, folder string) bool {
	if parent == "" || folder == "" {
		return false
	}
	recs, err := delegation.List(parent, folder)
	if err != nil {
		return false
	}
	for _, r := range recs {
		if r.Status.Final() {
			continue
		}
		for _, q := range r.Questions {
			if q.Open() {
				return true
			}
		}
	}
	return false
}

// nudgeSource is the nudge for session of the installed harness run, whose
// delegates are those of parent started from folder. holdOnQuestion holds it
// while a delegate's question is open, for a session whose questions may be a
// client dialog (delegate_questions: client). A task is
// due once: the handles the on_stop hook announced and the ones already typed
// share the session's announced file, so a model that declined a task is not
// asked again. A delegate notice is dropped once typed.
func nudgeSource(run, session, parent, folder string, holdOnQuestion bool) vendor.NudgeSource {
	var typed []delegation.Notice // what the line last returned names
	return vendor.NudgeSource{
		Pending: func() string {
			if !presence.IsIdle(session) {
				return ""
			}
			// Held while a delegate's question is outstanding: the idle
			// marker is still set then, and the question may be a dialog.
			if holdOnQuestion && questionOutstanding(parent, folder) {
				return ""
			}
			es, err := delegation.Inbox(run)
			if err != nil {
				es = nil
			}
			announced := readAnnounced(session)
			var fresh []delegation.InboxEntry
			for _, e := range es {
				if !announced[e.Handle] {
					fresh = append(fresh, e)
				}
			}
			typed = delegation.Notices(session)
			var tasks, notices string
			if len(fresh) > 0 {
				tasks = waitingLine(fresh)
			}
			if len(typed) > 0 {
				notices = noticeLine(typed)
			}
			return joinLines(tasks, notices)
		},
		Sent: func(string) {
			// The model is busy now; the before_prompt hook will say so too.
			presence.SetIdle(session, false)
			delegation.DropNotices(typed)
			es, err := delegation.Inbox(run)
			if err != nil {
				return
			}
			announced := readAnnounced(session)
			var handles []string
			for _, e := range es {
				if !announced[e.Handle] {
					handles = append(handles, e.Handle)
				}
			}
			slices.Sort(handles)
			if len(handles) > 0 {
				writeAnnounced(session, announced, handles)
			}
		},
	}
}

// nudgeForVendor is whether this run types the nudge at all. An OpenCode session
// that takes tasks is told by ynh's plugin instead: a typed line could land in a
// dialog ynh cannot see, such as the command palette (spike ynh #1320). A harness
// that asked for the nudge is told so.
func nudgeForVendor(w io.Writer, vendorName string, want, asked, wired bool) bool {
	if vendorName != "opencode" || !wired {
		return want
	}
	if want && asked {
		_, _ = fmt.Fprintln(w, "nudge: idle_nudge is set, but no nudge is typed on OpenCode: ynh's plugin tells the session, and a typed line could land in an open dialog")
	}
	return false
}

// startNudge registers the nudge for this run when it is wanted and the
// session can take it, saying why not when the harness asked for it itself
// (asked) and saying nothing for the default. It returns the function that
// removes the registration.
func startNudge(w io.Writer, want, asked, wired bool, why, run, session, parent, folder string, holdOnQuestion bool) func() {
	if msg := nudgeNotice(want, wired, why); msg != "" {
		if asked {
			_, _ = fmt.Fprintln(w, "nudge: "+msg)
		}
		return func() {}
	}
	if !want {
		return func() {}
	}
	return vendor.OnChildNudge(nudgeSource(run, session, parent, folder, holdOnQuestion))
}
