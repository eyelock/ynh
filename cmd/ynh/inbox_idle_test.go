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
	"github.com/eyelock/ynh/internal/vendor"
)

// idleHome isolates the run and makes the presence folder exist, as it does
// once a session has started.
func idleHome(t *testing.T) {
	t.Helper()
	isolateRun(t)
	if err := os.MkdirAll(presence.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
}

// queueTask puts a queued task in the mailbox of run, as Queue leaves it.
func queueTask(t *testing.T, run, handle string) {
	t.Helper()
	recPath := filepath.Join(t.TempDir(), handle+".json")
	rec := &delegation.Record{Handle: handle, Parent: "local/ynw", Delegate: run, Status: delegation.StatusQueued, CreatedAt: time.Now()}
	data, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := delegation.MailboxDir(run)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ptr, _ := json.Marshal(map[string]string{"record": recPath})
	if err := os.WriteFile(filepath.Join(dir, handle+".json"), ptr, 0o644); err != nil {
		t.Fatal(err)
	}
}

func runHook(t *testing.T, event, stdin string) string {
	t.Helper()
	var out strings.Builder
	args := []string{"--harness", "local--none", "--vendor", "claude", "--event", event}
	if err := cmdInboxHook(args, strings.NewReader(stdin), &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// The vendor's hooks are the idle signal (spike ynh #908, rule one): a prompt
// makes the session busy, a stop that is not continued makes it idle.
func TestInboxHook_IdleMarker(t *testing.T) {
	t.Run("before_prompt clears the marker", func(t *testing.T) {
		idleHome(t)
		t.Setenv(inboxSessionEnv, "s1")
		presence.SetIdle("s1", true)
		runHook(t, inboxEventBeforePrompt, "")
		if presence.IsIdle("s1") {
			t.Error("still idle after before_prompt")
		}
	})
	t.Run("on_stop with no task sets it", func(t *testing.T) {
		idleHome(t)
		t.Setenv(inboxSessionEnv, "s1")
		if out := runHook(t, inboxEventOnStop, "{}"); out != "" {
			t.Errorf("printed %q with no task waiting", out)
		}
		if !presence.IsIdle("s1") {
			t.Error("not idle after on_stop with no task")
		}
	})
	t.Run("on_stop that announces a task leaves it busy", func(t *testing.T) {
		idleHome(t)
		t.Setenv(inboxSessionEnv, "s1")
		queueTask(t, "local--none", "dlg-1")
		out := runHook(t, inboxEventOnStop, "{}")
		if !strings.Contains(out, `"decision":"block"`) {
			t.Fatalf("task not announced: %q", out)
		}
		if presence.IsIdle("s1") {
			t.Error("idle after a block: the model continues into the task")
		}
	})
	t.Run("on_stop that was continued by a block and declined sets it idle", func(t *testing.T) {
		idleHome(t)
		t.Setenv(inboxSessionEnv, "s1")
		queueTask(t, "local--none", "dlg-1")
		runHook(t, inboxEventOnStop, "{}") // announces, busy
		if out := runHook(t, inboxEventOnStop, `{"stop_hook_active":true}`); out != "" {
			t.Errorf("woke the model again: %q", out)
		}
		if !presence.IsIdle("s1") {
			t.Error("not idle after the model declined")
		}
	})
	t.Run("no session id writes nothing", func(t *testing.T) {
		idleHome(t)
		t.Setenv(inboxSessionEnv, "")
		runHook(t, inboxEventOnStop, "{}")
		if es, _ := os.ReadDir(presence.Dir()); len(es) != 0 {
			t.Errorf("files written: %v", es)
		}
	})
}

// nudgeSource never types a task twice and only types when idle.
func TestNudgeSource(t *testing.T) {
	const run = "local--none"
	t.Run("nothing due when not idle", func(t *testing.T) {
		idleHome(t)
		queueTask(t, run, "dlg-1")
		if got := nudgeSource(run, "s1", "", "", false).Pending(); got != "" {
			t.Errorf("due while busy: %q", got)
		}
	})
	t.Run("due when idle with a task", func(t *testing.T) {
		idleHome(t)
		queueTask(t, run, "dlg-1")
		presence.SetIdle("s1", true)
		if got := nudgeSource(run, "s1", "", "", false).Pending(); !strings.Contains(got, "1 task waiting") {
			t.Errorf("not due: %q", got)
		}
	})
	t.Run("nothing due with no task", func(t *testing.T) {
		idleHome(t)
		presence.SetIdle("s1", true)
		if got := nudgeSource(run, "s1", "", "", false).Pending(); got != "" {
			t.Errorf("due with an empty inbox: %q", got)
		}
	})
	t.Run("an announced handle is not typed again", func(t *testing.T) {
		idleHome(t)
		queueTask(t, run, "dlg-1")
		presence.SetIdle("s1", true)
		writeAnnounced("s1", map[string]bool{}, []string{"dlg-1"})
		if got := nudgeSource(run, "s1", "", "", false).Pending(); got != "" {
			t.Errorf("announced task due again: %q", got)
		}
		queueTask(t, run, "dlg-2")
		if got := nudgeSource(run, "s1", "", "", false).Pending(); !strings.Contains(got, "1 task waiting") {
			t.Errorf("new task not due: %q", got)
		}
	})
	t.Run("Sent records the typed handles and clears idle", func(t *testing.T) {
		idleHome(t)
		queueTask(t, run, "dlg-1")
		queueTask(t, run, "dlg-2")
		presence.SetIdle("s1", true)
		src := nudgeSource(run, "s1", "", "", false)
		src.Sent(src.Pending())
		if presence.IsIdle("s1") {
			t.Error("idle after typing")
		}
		ann := readAnnounced("s1")
		if !ann["dlg-1"] || !ann["dlg-2"] {
			t.Errorf("announced = %v", ann)
		}
		presence.SetIdle("s1", true)
		if got := src.Pending(); got != "" {
			t.Errorf("typed handles due again: %q", got)
		}
	})
}

// Under delegate_questions: client the nudge is held while any delegate of the
// session has a question outstanding: the idle marker is still set then, and a
// typed line could land in the client's elicitation dialog or answer it.
func TestNudgeSource_HeldWhileDelegateQuestionOutstanding(t *testing.T) {
	const run, parent, folder = "local--none", "local/ynw", "/work/folder"
	ask := func(t *testing.T, status delegation.Status, q delegation.Question) {
		t.Helper()
		path := delegation.RecordPath(parent, folder, "q-1")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		rec := &delegation.Record{Handle: "q-1", Parent: parent, Delegate: "local/dlg", Folder: folder,
			Status: status, Questions: []delegation.Question{q}, CreatedAt: time.Now()}
		data, _ := json.Marshal(rec)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	due := func(t *testing.T) string {
		t.Helper()
		return nudgeSource(run, "s1", parent, folder, true).Pending()
	}
	setup := func(t *testing.T) {
		idleHome(t)
		queueTask(t, run, "dlg-1")
		presence.SetIdle("s1", true)
	}
	t.Run("held while a question is open", func(t *testing.T) {
		setup(t)
		ask(t, delegation.StatusRunning, delegation.Question{ID: "1", Text: "which?", AskedAt: time.Now()})
		if got := due(t); got != "" {
			t.Errorf("nudge due with a question outstanding: %q", got)
		}
	})
	t.Run("due once the question is answered", func(t *testing.T) {
		setup(t)
		a, at := "yes", time.Now()
		ask(t, delegation.StatusRunning, delegation.Question{ID: "1", Text: "which?", AskedAt: at, Answer: &a, AnsweredAt: &at})
		if got := due(t); !strings.Contains(got, "1 task waiting") {
			t.Errorf("not due after the answer: %q", got)
		}
	})
	t.Run("due once the question lapsed", func(t *testing.T) {
		setup(t)
		at := time.Now()
		ask(t, delegation.StatusRunning, delegation.Question{ID: "1", Text: "which?", AskedAt: at, LapsedAt: &at})
		if got := due(t); !strings.Contains(got, "1 task waiting") {
			t.Errorf("not due after the lapse: %q", got)
		}
	})
	t.Run("a finished delegation's open question does not hold it", func(t *testing.T) {
		setup(t)
		ask(t, delegation.StatusFailed, delegation.Question{ID: "1", Text: "which?", AskedAt: time.Now()})
		if got := due(t); !strings.Contains(got, "1 task waiting") {
			t.Errorf("held by a finished delegation: %q", got)
		}
	})
}

// With idle_nudge off nothing is registered, so runChildProcess keeps the
// inherit path (a registered source would put the child in a pty).
func TestStartNudge_OffRegistersNothing(t *testing.T) {
	idleHome(t)
	var w strings.Builder
	remove := startNudge(&w, false, false, true, "", "local--none", "s1", "", "", false)
	defer remove()
	if w.String() != "" {
		t.Errorf("said %q", w.String())
	}
	if vendor.NudgeRegistered() {
		t.Error("a nudge source is registered with idle_nudge off")
	}
}

func TestStartNudge_OnRegistersASource(t *testing.T) {
	idleHome(t)
	if !vendor.NudgeSupported {
		t.Skip("typing a nudge is not supported on this platform")
	}
	var w strings.Builder
	remove := startNudge(&w, true, true, true, "", "local--none", "s1", "", "", false)
	if !vendor.NudgeRegistered() {
		t.Error("no source registered with idle_nudge on")
	}
	remove()
	if vendor.NudgeRegistered() {
		t.Error("source still registered after remove")
	}
}
