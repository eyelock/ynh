package delegatemcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/a2aserve"
	"github.com/eyelock/ynh/internal/delegation"
)

const owner = "session-1"

// notified is a parent session on the model route that reads notices, with the
// endpoint recording it as the owner of what it starts.
func notified(t *testing.T) *session {
	t.Helper()
	folder := setup(t)
	closeNotices, err := delegation.OpenNotices(owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeNotices)
	return newSessionWith(t, folder, "", func(c *Config) { c.Session = owner }, func(o *a2aserve.Options) { o.OwnerSession = owner })
}

func waitNotice(t *testing.T, kind string) delegation.Notice {
	t.Helper()
	for i := 0; i < 500; i++ {
		for _, n := range delegation.Notices(owner) {
			if n.Kind == kind {
				return n
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no %q notice: %+v", kind, delegation.Notices(owner))
	return delegation.Notice{}
}

// A call that returns before the delegate asks leaves a notice for the question
// and then one for the finish, with no elicitation and no MCP task.
func TestNotices_AskAndFinishReachTheOwningSession(t *testing.T) {
	s := notified(t)
	r, asked := s.callServing("delegate_to_reviewer", map[string]any{"task": "ask:which branch?"}, func(string) (any, string) {
		return nil, "nothing should be asked of the client"
	})
	if asked != 0 || r.StructuredContent.State != "working" || !strings.Contains(r.StructuredContent.Message, "no need to poll") {
		t.Fatalf("asked %d, %+v", asked, r.StructuredContent)
	}
	id := r.StructuredContent.TaskID
	if n := waitNotice(t, delegation.NoticeAsks); n.Handle != id || n.Delegate != "reviewer" {
		t.Errorf("notice = %+v", n)
	}
	st := s.call("delegate_status", map[string]any{"task_id": id}).StructuredContent
	if st.State != "input-required" || len(delegation.Notices(owner)) != 0 {
		t.Errorf("after reading: %+v, notices %+v", st, delegation.Notices(owner))
	}
	s.call("delegate_reply", map[string]any{"task_id": id, "message": "main"})
	if n := waitNotice(t, delegation.NoticeFinished); n.Handle != id {
		t.Errorf("notice = %+v", n)
	}
	st = s.call("delegate_status", map[string]any{"task_id": id}).StructuredContent
	if st.State != "completed" || len(delegation.Notices(owner)) != 0 {
		t.Errorf("after reading: %+v, notices %+v", st, delegation.Notices(owner))
	}
}

// A result the call itself waited for has been read, so nothing is announced.
func TestNotices_NoneForAResultTheCallReturned(t *testing.T) {
	s := notified(t)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "echo done", "wait": 3})
	if r.StructuredContent.State != "completed" || len(delegation.Notices(owner)) != 0 {
		t.Errorf("%+v, notices %+v", r.StructuredContent, delegation.Notices(owner))
	}
}

// A question left unanswered lapses and the run ends: the parent is still told.
func TestNotices_AnUnansweredQuestionDoesNotLoseTheFinish(t *testing.T) {
	s := notified(t)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "askshort:which branch?"})
	n := waitNotice(t, delegation.NoticeFinished)
	if n.Handle != r.StructuredContent.TaskID {
		t.Errorf("notice = %+v", n)
	}
	if ns := delegation.Notices(owner); len(ns) != 1 {
		t.Errorf("notices = %+v", ns)
	}
}

func TestToolDescriptionsFollowTheRoute(t *testing.T) {
	describe := func(s *session) string {
		return string(s.rpc("tools/list", map[string]any{}).Result)
	}
	if got := describe(notified(t)); !strings.Contains(got, "there is no need to poll") || strings.Contains(got, "MCP Tasks") {
		t.Errorf("notified: %s", got)
	}
	if got := describe(newSession(t, setup(t), "", clientQuestions)); !strings.Contains(got, "MCP Tasks") {
		t.Errorf("client: %s", got)
	}
}

// cancelledCall makes a tool call and cancels it at once, as a client whose
// user interrupts it does. The server still answers; the client drops that.
func (s *session) cancelledCall(tool string, args map[string]any) Result {
	s.t.Helper()
	s.nextID++
	for _, m := range []map[string]any{
		{"jsonrpc": "2.0", "id": s.nextID, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}},
		{"jsonrpc": "2.0", "method": "notifications/cancelled", "params": map[string]any{"requestId": s.nextID}},
	} {
		b, _ := json.Marshal(m)
		if _, err := s.in.Write(append(b, '\n')); err != nil {
			s.t.Fatal(err)
		}
	}
	if !s.lines.Scan() {
		s.t.Fatalf("no response to %s: %v", tool, s.lines.Err())
	}
	var r struct {
		Result toolRes `json:"result"`
	}
	if err := json.Unmarshal(s.lines.Bytes(), &r); err != nil {
		s.t.Fatal(err)
	}
	return r.Result.StructuredContent
}

// A cancelled wait that goes on to read the finish tells no one, so the notice
// stays.
func TestNotices_ACancelledWaitKeepsTheFinish(t *testing.T) {
	s := notified(t)
	id := s.call("delegate_to_reviewer", map[string]any{"task": "sleep 1; echo done"}).StructuredContent.TaskID
	if r := s.cancelledCall("delegate_status", map[string]any{"task_id": id, "wait": 3}); r.State != "completed" {
		t.Fatalf("the wait did not see the finish: %+v", r)
	}
	if ns := delegation.Notices(owner); len(ns) != 1 || ns[0].Kind != delegation.NoticeFinished {
		t.Errorf("notices = %+v", ns)
	}
}

func TestNotices_ACancelledWaitKeepsTheQuestion(t *testing.T) {
	s := notified(t)
	r := s.cancelledCall("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 3})
	if r.State != "input-required" {
		t.Fatalf("the wait did not see the question: %+v", r)
	}
	if ns := delegation.Notices(owner); len(ns) != 1 || ns[0].Kind != delegation.NoticeAsks {
		t.Errorf("notices = %+v", ns)
	}
}

// finished calls delegate_result until the run has ended. One call waits no
// longer than the server's MaxWait, which a loaded machine can outlast.
func (s *session) finished(id string) Result {
	s.t.Helper()
	for end := time.Now().Add(time.Minute); ; {
		r := s.call("delegate_result", map[string]any{"task_id": id, "wait": 3}).StructuredContent
		if r.State != "working" {
			return r
		}
		if time.Now().After(end) {
			s.t.Fatalf("still working: %+v", r)
		}
	}
}

// A question for a person never makes the delegation input-required: no notice
// until the run ends, whose result lists it, and no reply is taken for it.
func TestNeedsHumanQuestionIsListedOnTheFinalResultAndRefusesAReply(t *testing.T) {
	s := notified(t)
	release := filepath.Join(t.TempDir(), "release")
	t.Setenv("DELEGATEMCP_RELEASE", release)
	id := s.call("delegate_to_reviewer", map[string]any{"task": "ask:person:may I spend it?"}).StructuredContent.TaskID
	path, err := delegation.FindHandle(id)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		rec, err := delegation.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(rec.Questions) == 1 {
			break
		}
		if i > 3000 {
			t.Fatal("the question was never recorded")
		}
		time.Sleep(10 * time.Millisecond)
	}
	refused := func() {
		t.Helper()
		e := s.call("delegate_reply", map[string]any{"task_id": id, "message": "yes"})
		if !e.IsError || !strings.Contains(e.Content[0].Text, "needs a person") {
			t.Errorf("reply = %+v", e)
		}
	}
	if st := s.call("delegate_status", map[string]any{"task_id": id}).StructuredContent; st.State != "working" || st.NeedsHuman != nil {
		t.Errorf("while running = %+v", st)
	}
	if ns := delegation.Notices(owner); len(ns) != 0 {
		t.Errorf("notices while running = %+v", ns)
	}
	refused()
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	done := s.finished(id)
	if done.State != "completed" || len(done.NeedsHuman) != 1 || done.NeedsHuman[0].Question != "may I spend it?" || done.NeedsHuman[0].ID != "q1" {
		t.Fatalf("final = %+v", done)
	}
	for _, want := range []string{"need a person", "may I spend it?", "Do not answer them in the person's place"} {
		if !strings.Contains(done.Message, want) {
			t.Errorf("message %q lacks %q", done.Message, want)
		}
	}
	refused()
}

// A failed run's message ends with the log tail, so the words about the
// person's question start a line of their own.
func TestNeedsHumanNoteStartsItsOwnLineOnAFailedRun(t *testing.T) {
	s := notified(t)
	id := s.call("delegate_to_reviewer", map[string]any{"task": "ask:person:may I? (then fail)"}).StructuredContent.TaskID
	done := s.finished(id)
	if done.State != "failed" || !strings.Contains(done.Message, "went on without it\nThe delegate has questions that need a person") {
		t.Errorf("final = %+v", done)
	}
}
