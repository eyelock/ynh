package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/presence"
)

const noticeSession = "s1"

// ownedDelegation is a running delegation of the painter delegate owned by
// noticeSession, which reads notices.
func ownedDelegation(t *testing.T, handle string) string {
	t.Helper()
	path := delegation.RecordPath("local/ynw", "/work/folder", handle)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(&delegation.Record{Handle: handle, Parent: "local/ynw", Delegate: "local/painter",
		Folder: "/work/folder", OwnerSession: noticeSession, Status: delegation.StatusRunning, CreatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func updateRecord(t *testing.T, path string, fn func(*delegation.Record)) {
	t.Helper()
	if _, err := delegation.Update(path, fn); err != nil {
		t.Fatal(err)
	}
}

func askQuestion(t *testing.T, path, id string) {
	t.Helper()
	updateRecord(t, path, func(r *delegation.Record) {
		r.Questions = append(r.Questions, delegation.Question{ID: id, Text: "which SECRET colour?", AskedAt: time.Now()})
	})
}

func lapse(t *testing.T, path string) {
	t.Helper()
	updateRecord(t, path, func(r *delegation.Record) {
		now := time.Now()
		r.Questions[len(r.Questions)-1].LapsedAt = &now
	})
}

func finish(t *testing.T, path string) {
	t.Helper()
	updateRecord(t, path, func(r *delegation.Record) { r.Status = delegation.StatusSucceeded })
}

func noticeHome(t *testing.T) {
	t.Helper()
	idleHome(t)
	t.Setenv(inboxSessionEnv, noticeSession)
	closeNotices, err := delegation.OpenNotices(noticeSession)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeNotices)
}

// A question, then the run's end, each reach the owning session once, naming
// the delegate and the handle and never the delegate's own words.
func TestDelegateNotices_AskThenFinish(t *testing.T) {
	noticeHome(t)
	path := ownedDelegation(t, "dlg-1")
	askQuestion(t, path, "q1")
	out := runHook(t, inboxEventOnStop, "{}")
	for _, want := range []string{`"decision":"block"`, "painter (dlg-1) asks a question", "delegate_status", "delegate_reply"} {
		if !strings.Contains(out, want) {
			t.Errorf("on_stop = %q, lacks %q", out, want)
		}
	}
	if strings.Contains(out, "SECRET") {
		t.Errorf("the delegate's words are in the line: %q", out)
	}
	if presence.IsIdle(noticeSession) || readActivity(noticeSession) != activityBusy {
		t.Error("a session continuing into the notice is not idle")
	}
	if again := runHook(t, inboxEventBeforePrompt, ""); again != "" {
		t.Errorf("announced twice: %q", again)
	}
	finish(t, path)
	if out := runHook(t, inboxEventBeforePrompt, ""); !strings.Contains(out, "painter (dlg-1) has finished (completed)") {
		t.Errorf("finish = %q", out)
	}
	if again := runHook(t, inboxEventOnStop, "{}"); again != "" {
		t.Errorf("the finish announced twice: %q", again)
	}
}

// A question left unanswered lapses and the run finishes: the parent is still
// told it finished, and the question nobody can answer any more is not raised.
func TestDelegateNotices_LapsedQuestionThenFinish(t *testing.T) {
	noticeHome(t)
	path := ownedDelegation(t, "dlg-1")
	askQuestion(t, path, "q1")
	lapse(t, path)
	finish(t, path)
	ns := delegation.Notices(noticeSession)
	if len(ns) != 1 || ns[0].Kind != delegation.NoticeFinished {
		t.Fatalf("notices = %+v", ns)
	}
}

func TestDelegateNotices_TwoQuestionsInTurn(t *testing.T) {
	noticeHome(t)
	path := ownedDelegation(t, "dlg-1")
	for _, id := range []string{"q1", "q2"} {
		askQuestion(t, path, id)
		if out := runHook(t, inboxEventBeforePrompt, ""); !strings.Contains(out, "asks a question") {
			t.Errorf("%s: %q", id, out)
		}
		updateRecord(t, path, func(r *delegation.Record) {
			a, at := "blue", time.Now()
			r.Questions[len(r.Questions)-1].Answer, r.Questions[len(r.Questions)-1].AnsweredAt = &a, &at
		})
		if ns := delegation.Notices(noticeSession); len(ns) != 0 {
			t.Errorf("%s answered: notices = %+v", id, ns)
		}
	}
}

// Reading a delegation's state clears what that state says, and only that.
func TestDelegateNotices_ReadingClears(t *testing.T) {
	noticeHome(t)
	path := ownedDelegation(t, "dlg-1")
	askQuestion(t, path, "q1")
	read, err := delegation.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	finish(t, path) // after the state was read
	delegation.SeenNotices("someone-else", read)
	delegation.SeenNotices(noticeSession, read)
	ns := delegation.Notices(noticeSession)
	if len(ns) != 1 || ns[0].Kind != delegation.NoticeFinished {
		t.Fatalf("notices = %+v", ns)
	}
}

// Only a session that reads notices gets them: a headless one, or one under
// delegate_questions: client, has no folder and nothing is written.
func TestDelegateNotices_NoneForASessionThatReadsNone(t *testing.T) {
	idleHome(t)
	path := ownedDelegation(t, "dlg-1")
	askQuestion(t, path, "q1")
	finish(t, path)
	if delegation.NoticesOpen(noticeSession) || len(delegation.Notices(noticeSession)) != 0 {
		t.Errorf("notices = %+v", delegation.Notices(noticeSession))
	}
}

// The nudge types a notice into an idle session, once, without waiting for an
// open question to close: on the model route there is no dialog to type into.
func TestDelegateNotices_Nudge(t *testing.T) {
	noticeHome(t)
	path := ownedDelegation(t, "dlg-1")
	askQuestion(t, path, "q1")
	src := nudgeSource("local--none", noticeSession, "local/ynw", "/work/folder", false)
	presence.SetIdle(noticeSession, true)
	line := src.Pending()
	if !strings.Contains(line, "painter (dlg-1) asks a question") {
		t.Fatalf("nudge = %q", line)
	}
	finish(t, path) // arrives while the line is being typed
	src.Sent(line)
	ns := delegation.Notices(noticeSession)
	if len(ns) != 1 || ns[0].Kind != delegation.NoticeFinished {
		t.Errorf("after typing: %+v", ns)
	}
}

// A permission prompt is raised within a turn: the prompt that began it cleared
// the idle marker and no stop has set it again, so nothing is typed into it.
func TestDelegateNotices_NothingTypedWhileAPermissionPromptCanShow(t *testing.T) {
	noticeHome(t)
	path := ownedDelegation(t, "dlg-1")
	src := nudgeSource("local--none", noticeSession, "local/ynw", "/work/folder", false)
	runHook(t, inboxEventOnStop, "{}")
	runHook(t, inboxEventBeforePrompt, "") // the turn whose tool call asks permission
	finish(t, path)
	if got := src.Pending(); got != "" {
		t.Errorf("typed during a turn: %q", got)
	}
}

func TestDelegateNotices_IdleNotice(t *testing.T) {
	noticeHome(t)
	path := ownedDelegation(t, "dlg-1")
	var tty strings.Builder
	var title, body string
	notify := func(t, b string) { title, body = t, b }
	finish(t, path)
	announced := idleNoticeStep("local--none", noticeSession, map[string]bool{}, &tty, notify)
	if title != "ynh: a delegate has news" || body != "local--none: painter finished" {
		t.Errorf("notify = %q %q", title, body)
	}
	delegation.DropNotices(delegation.Notices(noticeSession))
	tty.Reset()
	if got := idleNoticeStep("local--none", noticeSession, announced, &tty, notify); len(got) != 0 || tty.String() != titleRestore {
		t.Errorf("title not handed back: %v %q", got, tty.String())
	}
}

// A run whose own process died without recording its end is settled by the
// session that owns it, so the finish is still told.
func TestDelegateNotices_SettleOwned(t *testing.T) {
	noticeHome(t)
	path := ownedDelegation(t, "dlg-0000000000000001")
	updateRecord(t, path, func(r *delegation.Record) { r.Pid, r.PidStart = 1, "not the start of pid 1" })
	delegation.SettleOwned("another-session")
	if ns := delegation.Notices(noticeSession); len(ns) != 0 {
		t.Fatalf("settled by another session: %+v", ns)
	}
	delegation.SettleOwned(noticeSession)
	ns := delegation.Notices(noticeSession)
	if len(ns) != 1 || ns[0].Status != delegation.StatusFailed {
		t.Errorf("notices = %+v", ns)
	}
}

// OpenCode drops hook output, so its hooks tell nothing and drop nothing; the
// plugin's poll (deliver) tells each task and notice once, as plain text.
func TestDelegateNotices_OpenCodeIsToldByDeliver(t *testing.T) {
	noticeHome(t)
	path := ownedDelegation(t, "dlg-1")
	finish(t, path)
	if _, _, err := delegation.Queue(delegation.QueueOptions{Parent: "local/ynw", Delegate: "local/eno", Task: "SECRET task"}); err != nil {
		t.Fatal(err)
	}
	hook := func(event string) string {
		t.Helper()
		var out strings.Builder
		if err := cmdInboxHook([]string{"--harness", "local--eno", "--vendor", "opencode", "--event", event}, strings.NewReader("{}"), &out); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out.String())
	}
	for _, event := range []string{inboxEventBeforePrompt, inboxEventOnStop} {
		if out := hook(event); out != "" {
			t.Errorf("%s printed %q", event, out)
		}
	}
	if !presence.IsIdle(noticeSession) || readActivity(noticeSession) != activityIdle {
		t.Error("the hooks still record when a turn ends")
	}
	out := hook(inboxEventDeliver)
	for _, want := range []string{"ynh inbox: 1 task waiting", "call inbox_take", "painter (dlg-1) has finished (completed)"} {
		if !strings.Contains(out, want) {
			t.Errorf("deliver = %q, lacks %q", out, want)
		}
	}
	if strings.HasPrefix(out, "{") || strings.Contains(out, "SECRET") {
		t.Errorf("deliver = %q, want the plain line", out)
	}
	if presence.IsIdle(noticeSession) || readActivity(noticeSession) != activityBusy {
		t.Error("the delivered line starts a turn, so the session is busy")
	}
	if again := hook(inboxEventDeliver); again != "" {
		t.Errorf("told twice: %q", again)
	}
}
