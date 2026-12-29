package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/presence"
)

func queueNoticeTask(t *testing.T, delegate, parent, task string) {
	t.Helper()
	// The session the task is queued for is live, as it is when ynh queues one.
	if _, ok := liveQueueSessions[t.Name()]; !ok {
		s, err := presence.Start(presence.Record{SessionID: "live-1", Harness: "local--eno", Vendor: "claude", Mode: presence.ModeInteractive, AcceptsTasks: true})
		if err != nil {
			t.Fatal(err)
		}
		liveQueueSessions[t.Name()] = true
		t.Cleanup(func() {
			s.End()
			delete(liveQueueSessions, t.Name()) // -count above 1 reruns under the same name
		})
	}
	_, _, err := delegation.Queue(delegation.QueueOptions{
		Parent: parent, Delegate: delegate, Task: task, Folder: t.TempDir(),
		Supervisor: []string{"true"}, Session: presence.Entry{Record: presence.Record{SessionID: "live-1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

var liveQueueSessions = map[string]bool{}

type notified struct{ title, body string }

// An idle session with a task waiting is told by bell, window title and OS
// notification, once; a busy one is not, until its turn ends.
func TestIdleNoticeStep(t *testing.T) {
	isolateRun(t)
	const run = "local--eno"
	queueNoticeTask(t, "local/eno", "local/ynw", "review it")

	var tty bytes.Buffer
	var got []notified
	notify := func(title, body string) { got = append(got, notified{title, body}) }

	// Busy: nothing.
	writeActivity("s1", activityBusy)
	announced := idleNoticeStep(run, "s1", map[string]bool{}, &tty, notify)
	if tty.Len() != 0 || len(got) != 0 || len(announced) != 0 {
		t.Fatalf("a busy session was told: tty %q, notifications %v", tty.String(), got)
	}

	// The turn ends: bell, title and a notification.
	writeActivity("s1", activityIdle)
	announced = idleNoticeStep(run, "s1", announced, &tty, notify)
	if !strings.Contains(tty.String(), "\033]0;local--eno: 1 task from local/ynw\a") || !strings.HasSuffix(tty.String(), "\a\a") {
		t.Errorf("title and bell = %q", tty.String())
	}
	if len(got) != 1 || got[0].body != "local--eno: 1 task from local/ynw" {
		t.Errorf("notifications = %v", got)
	}

	// Told once: the next look says nothing.
	tty.Reset()
	announced = idleNoticeStep(run, "s1", announced, &tty, notify)
	if tty.Len() != 0 || len(got) != 1 {
		t.Errorf("the same task was announced again: %q %v", tty.String(), got)
	}

	// A second task is news, and the title saved for the first is not saved again.
	queueNoticeTask(t, "local/eno", "local/other", "and this")
	announced = idleNoticeStep(run, "s1", announced, &tty, notify)
	if len(got) != 2 || !strings.Contains(got[1].body, "2 tasks from local/ynw, local/other") {
		t.Errorf("notifications = %v", got)
	}
	if strings.Contains(tty.String(), titleSave) {
		t.Errorf("the title was saved twice: %q", tty.String())
	}
	_ = announced
}

// A session no hook has reported on yet, at its first prompt, counts as idle;
// an emptied inbox gives the title back, once.
func TestIdleNoticeStep_NoActivityIsIdleAndAnEmptyInboxRestoresTheTitle(t *testing.T) {
	isolateRun(t)
	const run = "local--eno"
	queueNoticeTask(t, "local/eno", "local/ynw", "review it")
	var tty bytes.Buffer
	var n int
	notify := func(string, string) { n++ }
	announced := idleNoticeStep(run, "never-reported", map[string]bool{}, &tty, notify)
	if n != 1 || !strings.HasPrefix(tty.String(), "\033[22;0t\033]0;local--eno: ") {
		t.Fatalf("no activity file: notifications %d, tty %q", n, tty.String())
	}
	es, _ := delegation.Inbox(run)
	for _, e := range es {
		if _, err := delegation.Take(e.Path, presence.Entry{Record: presence.Record{SessionID: "live-1"}}); err != nil {
			t.Fatal(err)
		}
	}
	tty.Reset()
	announced = idleNoticeStep(run, "never-reported", announced, &tty, notify)
	if tty.String() != "\033]0;\a\033[23;0t" || len(announced) != 0 {
		t.Errorf("title not handed back: %q", tty.String())
	}
	tty.Reset()
	idleNoticeStep(run, "never-reported", announced, &tty, notify)
	if tty.Len() != 0 {
		t.Errorf("title restored twice: %q", tty.String())
	}
}

// A session that ends while the notice is up gives the title back too.
func TestStartIdleNotice_StopRestoresTheTitle(t *testing.T) {
	isolateRun(t)
	const run = "local--eno"
	queueNoticeTask(t, "local/eno", "local/ynw", "review it")
	tty := &lockedTTY{}
	prev := idleNoticeTTY
	idleNoticeTTY = func() io.WriteCloser { return tty }
	t.Cleanup(func() { idleNoticeTTY = prev })

	stop := startIdleNotice(run, "s-stop", nil)
	deadline := time.Now().Add(5 * idleNoticePoll)
	for !strings.Contains(tty.String(), "1 task from") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	if got := tty.String(); !strings.Contains(got, "1 task from") || !strings.HasSuffix(got, titleRestore) {
		t.Errorf("title not handed back on stop: %q", got)
	}
}

type lockedTTY struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedTTY) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedTTY) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func (l *lockedTTY) Close() error { return nil }

func TestInboxHookRecordsTheTurn(t *testing.T) {
	isolateRun(t)
	t.Setenv(inboxSessionEnv, "s-act")
	for event, want := range map[string]string{"before_prompt": "busy", "on_stop": "idle"} {
		var out strings.Builder
		if err := cmdInboxHook([]string{"--harness", "local--eno", "--vendor", "claude", "--event", event}, strings.NewReader("{}"), &out); err != nil {
			t.Fatal(err)
		}
		if got := readActivity("s-act"); got != want {
			t.Errorf("%s: activity = %q, want %q", event, got, want)
		}
	}
}

// An on_stop hook that delivers a task to the model starts a turn no
// before_prompt marks: the session must read busy, and the idle notice must not
// ring for that task while the turn runs (ynw-xzei9).
func TestInboxHookOnStopDeliveringATaskIsNotIdle(t *testing.T) {
	isolateRun(t)
	const run = "local--eno"
	t.Setenv(inboxSessionEnv, "s-deliver")
	queueNoticeTask(t, "local/eno", "local/ynw", "review it")
	var out strings.Builder
	if err := cmdInboxHook([]string{"--harness", run, "--vendor", "claude", "--event", "on_stop"}, strings.NewReader("{}"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"decision":"block"`) {
		t.Fatalf("the hook did not deliver the task: %q", out.String())
	}
	var tty bytes.Buffer
	var n int
	announced := idleNoticeStep(run, "s-deliver", map[string]bool{}, &tty, func(string, string) { n++ })
	if n != 0 || tty.Len() != 0 {
		t.Errorf("rang mid-turn for a delivered task: %d notifications, tty %q", n, tty.String())
	}
	_ = announced
}

func TestAppleScriptString(t *testing.T) {
	if got := appleScriptString(`a "b" \c`); got != `"a \"b\" \\c"` {
		t.Errorf("%s", got)
	}
}

// On Linux the notification is notify-send: a stub on PATH records that it was
// invoked with the title and the line (ynw-fbuaq).
func TestIdleNoticeNotify_LinuxInvokesNotifySend(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("notify-send is the Linux notifier")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "called")
	stub := "#!/bin/sh\nprintf '%s|%s' \"$1\" \"$2\" > " + out + "\n"
	if err := os.WriteFile(filepath.Join(dir, "notify-send"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	postOSNotification("ynh: a task is waiting", "local--eno: 1 task from local/ynw")
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, err := os.ReadFile(out)
		if err == nil && len(b) > 0 {
			if got := string(b); got != "ynh: a task is waiting|local--eno: 1 task from local/ynw" {
				t.Errorf("notify-send called with %q", got)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("notify-send was not invoked")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
