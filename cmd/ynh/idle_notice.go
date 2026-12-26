package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/presence"
)

// The idle notice: a session waiting at its prompt runs no hook, and nothing can
// type into it, so when a task is queued for its harness, or a delegate of its
// own asks a question or finishes, `ynh run`, which stays alive as the vendor's
// parent, tells the person at the terminal: it rings the bell, sets the window
// title ("<harness>: N task(s) from <sender>") and posts an OS notification
// where the OS has one. The person presses Enter on any prompt and the inbox
// hooks do the rest (docs/delegate-sessions.md, ynh #912).
//
// A busy session is left alone: the inbox hooks record when a turn starts and
// ends (activity), and the notice waits for the turn to end. Before any hook has
// run, a session sitting at its first prompt counts as idle.

// idleNoticePoll is how often the mailbox is looked at.
const idleNoticePoll = 2 * time.Second

// The notice borrows the window title and gives it back through xterm's title
// stack. A terminal without the stack ignores both sequences, so the title is
// also emptied before the pop: there it ends up cleared rather than keeping a
// notice that no longer holds.
const (
	titleSave    = "\033[22;0t"
	titleRestore = "\033]0;\a\033[23;0t"
)

// Activity values the inbox hooks record per session.
const (
	activityBusy = "busy"
	activityIdle = "idle"
)

func activityPath(session string) string {
	if session == "" || strings.ContainsAny(session, `/\`) {
		return ""
	}
	return filepath.Join(presence.Dir(), session+".activity")
}

// writeActivity records that the session's turn started (busy) or ended
// (idle). Best effort: the hook never fails the session.
func writeActivity(session, state string) {
	p := activityPath(session)
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(p, []byte(state+"\n"), 0o644)
}

// readActivity is "busy", "idle" or "" when no hook has reported.
func readActivity(session string) string {
	p := activityPath(session)
	if p == "" {
		return ""
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// idleNoticeTTY opens the terminal the notice's bell and title go to, or nil
// when there is none. It is /dev/tty, not stdout: the vendor owns the
// session's output, and an escape sequence of ours must not land in a pipe.
// Replaceable so tests never write to the developer's terminal.
var idleNoticeTTY = func() io.WriteCloser {
	f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return nil
	}
	return f
}

// idleNoticeNotify posts an OS notification, where the OS has one: macOS
// through osascript, Linux through notify-send when installed. It never waits
// for the notifier and never fails. Replaceable for tests.
var idleNoticeNotify = postOSNotification

// postOSNotification is idleNoticeNotify's real body, named so a test can call it
// while the test guard replaces the variable.
func postOSNotification(title, body string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf("display notification %s with title %s", appleScriptString(body), appleScriptString(title))
		cmd = exec.Command("osascript", "-e", script)
	case "linux":
		bin, err := exec.LookPath("notify-send")
		if err != nil {
			return
		}
		cmd = exec.Command(bin, title, body)
	default:
		return
	}
	if err := cmd.Start(); err != nil {
		return
	}
	go func() { _ = cmd.Wait() }()
}

func appleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// idleNoticeLine is the title and notification text.
func idleNoticeLine(run string, es []delegation.InboxEntry, ns []delegation.Notice) string {
	var said []string
	if len(es) > 0 {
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
		said = append(said, fmt.Sprintf("%d %s from %s", len(es), noun, strings.Join(from, ", ")))
	}
	for _, n := range ns {
		what := " asks"
		if n.Kind == delegation.NoticeFinished {
			what = " finished"
		}
		said = append(said, n.Delegate+what)
	}
	return run + ": " + strings.Join(said, ", ")
}

// idleNoticeStep is one look at the mailbox and the session's notices.
// announced is what the person has been told of; it returns the updated set. A
// session that is busy, or with nothing new, says nothing; when nothing is left
// the title is handed back. The title is saved once, when announced goes from
// empty, so each save has one restore.
func idleNoticeStep(run, session string, announced map[string]bool, tty io.Writer, notify func(title, body string)) map[string]bool {
	es, err := delegation.Inbox(run)
	if err != nil {
		return announced
	}
	ns := delegation.Notices(session)
	if len(es) == 0 && len(ns) == 0 {
		restoreTitle(announced, tty)
		return map[string]bool{}
	}
	if readActivity(session) == activityBusy {
		return announced
	}
	var keys []string
	for _, e := range es {
		keys = append(keys, e.Handle)
	}
	for _, n := range ns {
		keys = append(keys, n.Key())
	}
	fresh := false
	next := map[string]bool{}
	for _, k := range keys {
		next[k] = true
		if !announced[k] {
			fresh = true
		}
	}
	if !fresh {
		return next
	}
	line := idleNoticeLine(run, es, ns)
	if tty != nil {
		if len(announced) == 0 {
			_, _ = io.WriteString(tty, titleSave)
		}
		_, _ = io.WriteString(tty, "\033]0;"+line+"\a\a") // the title, then the bell
	}
	if notify != nil {
		title := "ynh: a task is waiting"
		if len(es) == 0 {
			title = "ynh: a delegate has news"
		}
		notify(title, line)
	}
	return next
}

// restoreTitle hands the window title back if a notice holds it, which is when
// any task has been announced.
func restoreTitle(announced map[string]bool, tty io.Writer) {
	if len(announced) > 0 && tty != nil {
		_, _ = io.WriteString(tty, titleRestore)
	}
}

// startIdleNotice watches the harness's mailbox and the session's notices and
// returns the function that stops it. settle, when given, runs before each
// look, to notice a delegation that ended with no one to record it. Stopping
// hands back a title a notice still holds.
func startIdleNotice(run, session string, settle func()) (stop func()) {
	tty := idleNoticeTTY()
	done := make(chan struct{})
	finished := make(chan struct{})
	var w io.Writer
	if tty != nil {
		w = tty
	}
	go func() {
		defer close(finished)
		announced := map[string]bool{}
		t := time.NewTicker(idleNoticePoll)
		defer t.Stop()
		for {
			select {
			case <-done:
				restoreTitle(announced, w)
				return
			case <-t.C:
				if settle != nil {
					settle()
				}
				announced = idleNoticeStep(run, session, announced, w, idleNoticeNotify)
			}
		}
	}()
	return func() {
		close(done)
		<-finished
		if tty != nil {
			_ = tty.Close()
		}
	}
}
