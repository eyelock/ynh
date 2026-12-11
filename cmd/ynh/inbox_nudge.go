package main

import (
	"fmt"
	"io"
	"slices"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/presence"
	"github.com/eyelock/ynh/internal/vendor"
)

// The typed nudge (docs/delegate-sessions.md, "The typed nudge"): with
// idle_nudge on, `ynh run` types the inbox's waiting line into an interactive
// session that takes tasks, when the vendor has reported the session idle (the
// inbox's on_stop hook) and a task waits that the model has not been told of.
// The vendor-side rules (a person typing, unsent text, output quiet, one line)
// live in internal/vendor; this file decides what is due.

// nudgeNotice is what a run says when idle_nudge is on and nothing will be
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

// nudgeSource is the nudge for session of the installed harness run. A task is
// due once: the handles the on_stop hook announced and the ones already typed
// share the session's announced file, so a model that declined a task is not
// asked again.
func nudgeSource(run, session string) vendor.NudgeSource {
	return vendor.NudgeSource{
		Pending: func() string {
			if !presence.IsIdle(session) {
				return ""
			}
			es, err := delegation.Inbox(run)
			if err != nil || len(es) == 0 {
				return ""
			}
			announced := readAnnounced(session)
			var fresh []delegation.InboxEntry
			for _, e := range es {
				if !announced[e.Handle] {
					fresh = append(fresh, e)
				}
			}
			if len(fresh) == 0 {
				return ""
			}
			return waitingLine(fresh)
		},
		Sent: func(string) {
			// The model is busy now; the before_prompt hook will say so too.
			presence.SetIdle(session, false)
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

// startNudge registers the nudge for this run when idle_nudge asks for it and
// the session can take it, printing why not otherwise. It returns the function
// that removes the registration.
func startNudge(w io.Writer, want, wired bool, why, run, session string) func() {
	if msg := nudgeNotice(want, wired, why); msg != "" {
		_, _ = fmt.Fprintln(w, "nudge: "+msg)
		return func() {}
	}
	if !want {
		return func() {}
	}
	return vendor.OnChildNudge(nudgeSource(run, session))
}
