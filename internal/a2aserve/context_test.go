package a2aserve

import (
	"strings"
	"testing"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"

	"github.com/eyelock/ynh/internal/delegation"
)

func sendContext(t *testing.T, e *Endpoint, level string) *a2a.Task {
	t.Helper()
	c, ctx := client(t, e, e.Token)
	m := a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("echo hi"))
	if level != "" {
		m.Metadata = map[string]any{MetaContext: level}
	}
	r, err := c.SendMessage(ctx, &a2a.SendMessageRequest{Message: m})
	if err != nil {
		t.Fatal(err)
	}
	task, ok := r.(*a2a.Task)
	if !ok {
		t.Fatalf("result is %T", r)
	}
	return task
}

// A level comes from the call, else the entry, else the delegate's default,
// else nothing; the record says which and whether the vendor takes it
// (ynh #1353).
func TestContextLevelOnA2A(t *testing.T) {
	tests := []struct {
		name, vendor, call, entry, deflt string
		want, from                       string
		applied                          bool
		refused                          string
	}{
		{name: "call", vendor: "claude", call: "small", entry: "medium", deflt: "large", want: "small", from: "call", applied: true},
		{name: "entry", vendor: "claude", entry: "medium", deflt: "large", want: "medium", from: "entry", applied: true},
		{name: "default", vendor: "claude", deflt: "large", want: "large", from: "delegate_default", applied: true},
		{name: "nothing", vendor: "claude", from: "vendor_default"},
		{name: "default the vendor cannot take", vendor: "copilot", deflt: "large", want: "large", from: "delegate_default"},
		{name: "entry the vendor cannot take", vendor: "copilot", entry: "small", refused: "cannot be honoured"},
		{name: "call the vendor cannot take", vendor: "copilot", call: "small", refused: "cannot be honoured"},
		{name: "not a level", vendor: "claude", call: "huge", refused: "not a context level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folder := setup(t)
			e := openWith(t, folder, func(o *Options) { o.Vendor, o.Context, o.DefaultContext = tt.vendor, tt.entry, tt.deflt })
			task := sendContext(t, e, tt.call)
			if tt.refused != "" {
				if task.Status.State != a2a.TaskStateFailed || task.Status.Message == nil || !strings.Contains(messageText(task.Status.Message), tt.refused) {
					t.Fatalf("got %s %v, want failed mentioning %q", task.Status.State, task.Status.Message, tt.refused)
				}
				if len(records(t)) != 0 {
					t.Errorf("a refused call started a session: %v", records(t))
				}
				return
			}
			rec := onlyRecord(t)
			if rec.Context != tt.want || rec.ContextFrom != tt.from {
				t.Errorf("context = %q from %q, want %q from %q", rec.Context, rec.ContextFrom, tt.want, tt.from)
			}
			if tt.want == "" && rec.ContextApplied != nil {
				t.Errorf("context_applied = %v with no level", *rec.ContextApplied)
			}
			if tt.want != "" && (rec.ContextApplied == nil || *rec.ContextApplied != tt.applied) {
				t.Errorf("context_applied = %v, want %v", rec.ContextApplied, tt.applied)
			}
		})
	}
}

func TestACallWithAContextIsRefusedAtALiveSession(t *testing.T) {
	folder := setup(t)
	liveSession(t, "eno-1", "eno")
	e := openFor(t, folder, "eno", "local/parent", nil)
	task := sendContext(t, e, "small")
	if task.Status.State != a2a.TaskStateFailed || task.Status.Message == nil || !strings.Contains(messageText(task.Status.Message), "context small") {
		t.Fatalf("got %s %v, want a refusal naming context small", task.Status.State, task.Status.Message)
	}
	if len(records(t)) != 0 {
		t.Errorf("a refused call must queue nothing: %v", records(t))
	}
}

// An entry's level is not given to a live session, and is kept for the
// headless fallback.
func TestAQueuedTaskKeepsTheEntrysContextForTheFallback(t *testing.T) {
	folder := setup(t)
	end, _ := liveSession(t, "eno-1", "eno")
	e := openFor(t, folder, "eno", "local/parent", func(o *Options) {
		o.Vendor, o.Context, o.DefaultContext = "claude", "medium", "large"
	})
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "echo hi", true)
	rec, path := recordOf(t, task)
	if rec.Context != "" || rec.ContextFrom != delegation.FromLiveSession || rec.ContextApplied != nil {
		t.Errorf("queued record = %q from %q applied %v; want no value, from live_session", rec.Context, rec.ContextFrom, rec.ContextApplied)
	}
	end()
	deadline := time.Now().Add(15 * time.Second)
	for {
		cur, err := delegation.Reconcile(path)
		if err != nil {
			t.Fatal(err)
		}
		if cur.Route == delegation.RouteHeadless {
			if cur.Context != "medium" || cur.ContextFrom != delegation.FromEntry || cur.ContextApplied == nil || !*cur.ContextApplied {
				t.Errorf("after the fallback: %q from %q applied %v; want medium from entry, applied", cur.Context, cur.ContextFrom, cur.ContextApplied)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("route stayed %s", cur.Route)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
