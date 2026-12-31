package delegatemcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/a2aserve"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/delegation/delegationtest"
	"github.com/eyelock/ynh/internal/parentmcp"
	"github.com/eyelock/ynh/internal/permission"
	"github.com/eyelock/ynh/internal/presence"
)

// The delegate's session is this test binary in a helper mode: its "ynh run"
// is `sh -c <task>`, except that a task "ask:<question>" asks its parent a
// question through the delegation record and waits for the answer there.
func TestMain(m *testing.M) {
	switch os.Getenv("DELEGATEMCP_HELPER") {
	case "supervise":
		err := delegation.Supervise(os.Args[len(os.Args)-1], func(r *delegation.Record) *exec.Cmd {
			q, ok := strings.CutPrefix(r.Task, "ask:")
			short := false
			if !ok {
				q, ok = strings.CutPrefix(r.Task, "askshort:")
				short = ok
			}
			if ok {
				c := exec.Command(os.Args[0])
				c.Env = append(os.Environ(), "DELEGATEMCP_HELPER=ask", "DELEGATEMCP_RECORD="+delegation.RecordPath(r.Parent, r.Folder, r.Handle), "DELEGATEMCP_QUESTION="+q)
				if short {
					c.Env = append(c.Env, "DELEGATEMCP_WAIT=short")
				}
				return c
			}
			return exec.Command("sh", "-c", r.Task)
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	case "ask":
		// The delegate's own ask_parent tool, as the delegate's session calls it.
		path := os.Getenv("DELEGATEMCP_RECORD")
		wait := 20 * time.Second
		if os.Getenv("DELEGATEMCP_WAIT") != "" {
			wait = time.Second
		}
		// "person:<question>" raises it for a person and works on, until the file
		// DELEGATEMCP_RELEASE names exists when a test sets it.
		if q, ok := strings.CutPrefix(os.Getenv("DELEGATEMCP_QUESTION"), "person:"); ok {
			if _, err := parentmcp.AskPerson(path, q); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if f := os.Getenv("DELEGATEMCP_RELEASE"); f != "" {
				for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
					if _, err := os.Stat(f); err == nil {
						break
					}
				}
			}
			fmt.Println("went on without it")
			if strings.HasSuffix(q, "(then fail)") {
				os.Exit(3)
			}
			os.Exit(0)
		}
		o, err := parentmcp.Ask(context.Background(), path, os.Getenv("DELEGATEMCP_QUESTION"), "", false, wait, 20*time.Millisecond)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		switch o.State {
		case parentmcp.StateAnswered:
			fmt.Println("you said " + o.Answer)
		default:
			fmt.Println("no answer: " + o.State)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

const parent = "local/parent"

// session is a parent: an endpoint for a delegate and a server in front of it,
// driven through its pipes.
type session struct {
	t      *testing.T
	in     io.WriteCloser
	lines  *bufio.Scanner
	nextID int
	ep     *a2aserve.Endpoint
}

func newSession(t *testing.T, folder, token string, mutate func(*Config)) *session {
	t.Helper()
	return newSessionWith(t, folder, token, mutate, nil)
}

// newSessionWith is newSession with the endpoint's options adjustable, for the
// model and effort a delegate is given.
func newSessionWith(t *testing.T, folder, token string, mutate func(*Config), opts func(*a2aserve.Options)) *session {
	t.Helper()
	o := a2aserve.Options{
		Name: "reviewer", Label: "github.com/x/reviewer", Parent: parent, Delegate: "local/reviewer",
		Folder: folder, Supervisor: []string{os.Args[0]}, Vendor: "claude",
	}
	if opts != nil {
		opts(&o)
	}
	ep, err := a2aserve.Open(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ep.Close() })
	t.Cleanup(func() { delegationtest.StopAll(t) })
	if token == "" {
		token = ep.Token
	}
	cfg := Config{Parent: parent, Folder: folder, PollEvery: 20 * time.Millisecond, MaxWait: 3 * time.Second,
		Delegates: []Delegate{{Name: "reviewer", Card: ep.CardURL, Auth: "Bearer " + token}}}
	if mutate != nil {
		mutate(&cfg)
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = New(cfg).Serve(ctx, inR, outW); _ = outW.Close(); close(done) }()
	t.Cleanup(func() { _ = inW.Close(); cancel(); <-done })
	sc := bufio.NewScanner(outR)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	return &session{t: t, in: inW, lines: sc, ep: ep}
}

func setup(t *testing.T) string {
	t.Helper()
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("DELEGATEMCP_HELPER", "supervise")
	return t.TempDir()
}

// rpc sends one request and returns its response. Responses arrive in order
// here because each test awaits one before sending the next.
func (s *session) rpc(method string, params any) rpcResp {
	s.t.Helper()
	s.nextID++
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": s.nextID, "method": method, "params": params})
	if _, err := s.in.Write(append(b, '\n')); err != nil {
		s.t.Fatal(err)
	}
	if !s.lines.Scan() {
		s.t.Fatalf("no response to %s: %v", method, s.lines.Err())
	}
	var r rpcResp
	if err := json.Unmarshal(s.lines.Bytes(), &r); err != nil {
		s.t.Fatalf("bad response %q: %v", s.lines.Text(), err)
	}
	return r
}

type rpcResp struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

type toolRes struct {
	Content           []struct{ Type, Text string } `json:"content"`
	StructuredContent Result                        `json:"structuredContent"`
	IsError           bool                          `json:"isError"`
	Raw               json.RawMessage               `json:"-"`
}

func (s *session) call(tool string, args map[string]any) toolRes {
	s.t.Helper()
	r := s.rpc("tools/call", map[string]any{"name": tool, "arguments": args})
	if r.Error != nil {
		s.t.Fatalf("%s: rpc error %v", tool, r.Error)
	}
	var tr toolRes
	if err := json.Unmarshal(r.Result, &tr); err != nil {
		s.t.Fatal(err)
	}
	tr.Raw = r.Result
	return tr
}

func TestStartReturnsAtOnceWithHandle(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	started := time.Now()
	r := s.call("delegate_to_reviewer", map[string]any{"task": "sleep 30"})
	if time.Since(started) > 3*time.Second {
		t.Errorf("start took %v, want it to return at once", time.Since(started))
	}
	if r.IsError {
		t.Fatalf("tool error: %s", r.Content[0].Text)
	}
	got := r.StructuredContent
	if !strings.HasPrefix(got.TaskID, "dlg-") || got.State != "working" || got.Delegate != "reviewer" || got.ContextID == "" {
		t.Errorf("start = %+v", got)
	}
	// The same as text.
	var asText Result
	if err := json.Unmarshal([]byte(r.Content[0].Text), &asText); err != nil || asText.TaskID != got.TaskID {
		t.Errorf("text content %q does not carry the structured result (%v)", r.Content[0].Text, err)
	}
	s.call("delegate_cancel", map[string]any{"task_id": got.TaskID})
}

// delegate_to_<name> holds the call for its wait, as delegate_status does: a
// call that comes back at once with a wait set came from a client that
// offers MCP Tasks (TestTasksPath), which is given a task at once (ynh #902).
func TestStartHoldsTheCallForItsWait(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	started := time.Now()
	r := s.call("delegate_to_reviewer", map[string]any{"task": "sleep 30", "wait": 2})
	if d := time.Since(started); d < 1500*time.Millisecond {
		t.Errorf("delegate_to_reviewer with wait 2 returned after %v, want it held for about 2s", d)
	}
	s.call("delegate_cancel", map[string]any{"task_id": r.StructuredContent.TaskID})
}

func TestBoundedWaitRunsOut(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "sleep 30", "wait": 1})
	got := r.StructuredContent
	if got.State != "working" || !strings.Contains(got.Message, "still running") {
		t.Errorf("after the wait ran out: %+v", got)
	}
	// A wait past the setting is cut to it.
	s2 := newSession(t, setup(t), "", func(c *Config) { c.MaxWait = time.Second })
	started := time.Now()
	s2.call("delegate_to_reviewer", map[string]any{"task": "sleep 30", "wait": 600})
	if d := time.Since(started); d > 5*time.Second {
		t.Errorf("a wait of 600s on a 1s setting held the call %v", d)
	}
	s.call("delegate_cancel", map[string]any{"task_id": got.TaskID})
}

func TestWaitReturnsTheResult(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "echo all good", "wait": 5})
	got := r.StructuredContent
	if got.State != "completed" || !strings.Contains(got.Result, "all good") {
		t.Errorf("start with wait = %+v", got)
	}
}

func TestHandleTools(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	h := s.call("delegate_to_reviewer", map[string]any{"task": "sleep 1; echo done"}).StructuredContent.TaskID

	list := s.call("delegate_list", nil)
	var l ListResult
	b, _ := json.Marshal(json.RawMessage(list.Raw))
	var wrap struct {
		StructuredContent ListResult `json:"structuredContent"`
	}
	if err := json.Unmarshal(b, &wrap); err != nil {
		t.Fatal(err)
	}
	l = wrap.StructuredContent
	if len(l.Delegations) != 1 || l.Delegations[0].TaskID != h {
		t.Errorf("delegate_list = %+v", l)
	}

	if st := s.call("delegate_status", map[string]any{"task_id": h}).StructuredContent; st.State != "working" {
		t.Errorf("status = %+v", st)
	}
	res := s.call("delegate_result", map[string]any{"task_id": h, "wait": 3}).StructuredContent
	if res.State != "completed" || !strings.Contains(res.Result, "done") {
		t.Errorf("result = %+v", res)
	}

	// Finished, it is listed without its output, and limit and offset page it.
	if got := listed(t, s); got.TaskID != h || got.Result != "" || !strings.Contains(got.Message, "delegate_result") {
		t.Errorf("finished in the list = %+v", got)
	}
	for _, args := range []map[string]any{{"limit": 0}, {"offset": 1}} {
		if raw := string(s.call("delegate_list", args).Raw); !strings.Contains(raw, `"delegations":[]`) || !strings.Contains(raw, `"finished_omitted":1`) {
			t.Errorf("delegate_list %v = %s", args, raw)
		}
	}

	h2 := s.call("delegate_to_reviewer", map[string]any{"task": "sleep 30"}).StructuredContent.TaskID
	// A cancel that lands before the run's process is recorded takes the
	// cancel-at-once path and skips the grace, so wait for the record to name it with its start time.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if path, err := delegation.FindHandle(h2); err == nil {
			if rec, err := delegation.Load(path); err == nil && rec.Pgid > 1 && rec.PgidStart != "" {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	c := s.call("delegate_cancel", map[string]any{"task_id": h2, "grace": 1}).StructuredContent
	if c.State != "canceled" || c.Ended != delegation.StopKilled || !strings.Contains(c.Message, "killed after the grace period") {
		t.Errorf("cancel = %+v", c)
	}

	// A failed run says why, with the log tail.
	h3 := s.call("delegate_to_reviewer", map[string]any{"task": "echo boom >&2; exit 3"}).StructuredContent.TaskID
	f := s.call("delegate_result", map[string]any{"task_id": h3, "wait": 3}).StructuredContent
	if f.State != "failed" || !strings.Contains(f.Message, "exit code 3") || !strings.Contains(f.LogTail, "boom") {
		t.Errorf("failed = %+v", f)
	}
}

func TestReplyAnswersAQuestion(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 5}).StructuredContent
	if r.State != "input-required" || r.Message != "reviewer asks: which branch?" {
		t.Fatalf("asking = %+v", r)
	}
	done := s.call("delegate_reply", map[string]any{"task_id": r.TaskID, "message": "main", "wait": 5}).StructuredContent
	if done.State != "completed" || !strings.Contains(done.Result, "you said main") {
		t.Errorf("after the reply = %+v", done)
	}
	if e := s.call("delegate_reply", map[string]any{"task_id": r.TaskID, "message": "again"}); !e.IsError {
		t.Errorf("a reply to a finished task = %+v, want a tool error", e)
	}
}

// A second reply is refused as soon as the record shows the question answered,
// without waiting for the run to finish: the endpoint's task follows the record
// a poll behind, so a second reply it did not record as an answer would fall
// through and follow the record, returning the run's state, not an error (ynh #1165).
func TestReplyRefusedOnceTheQuestionIsAnswered(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 5}).StructuredContent
	if r.State != "input-required" {
		t.Fatalf("asking = %+v", r)
	}
	s.call("delegate_reply", map[string]any{"task_id": r.TaskID, "message": "main"})
	for i := 0; i < 5; i++ {
		if e := s.call("delegate_reply", map[string]any{"task_id": r.TaskID, "message": "again"}); !e.IsError {
			t.Fatalf("reply %d to an answered question = %+v, want a tool error", i, e)
		}
	}
}

func TestToolsDeclareOutputSchemas(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	r := s.rpc("tools/list", map[string]any{})
	var l struct {
		Tools []struct {
			Name         string         `json:"name"`
			OutputSchema map[string]any `json:"outputSchema"`
			InputSchema  map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(r.Result, &l); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range l.Tools {
		names = append(names, tl.Name)
		if tl.OutputSchema["type"] != "object" || tl.InputSchema["type"] != "object" {
			t.Errorf("%s: schemas %v / %v", tl.Name, tl.InputSchema, tl.OutputSchema)
		}
	}
	want := "delegate_cancel delegate_list delegate_reply delegate_result delegate_status delegate_to_reviewer ynh_ps"
	if strings.Join(sorted(names), " ") != want {
		t.Errorf("tools = %v, want %s", names, want)
	}
}

// delegate_to_<name>'s description is all the model reads when it picks the
// tool, so it says a live session may get the task and what on_live does.
func TestDelegateToDescriptionNamesTheLiveRoute(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	r := s.rpc("tools/list", map[string]any{})
	var l struct {
		Tools []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(r.Result, &l); err != nil {
		t.Fatal(err)
	}
	for _, tl := range l.Tools {
		switch tl.Name {
		case "delegate_to_reviewer":
			for _, want := range []string{"live interactive session", "submitted", "route live", "on_live", "route headless"} {
				if !strings.Contains(tl.Description, want) {
					t.Errorf("delegate_to_reviewer description lacks %q: %s", want, tl.Description)
				}
			}
			if strings.Contains(tl.Description, "as its own session") {
				t.Errorf("description still says every call starts its own session: %s", tl.Description)
			}
		case "delegate_status":
			for _, want := range []string{"submitted", "rejected"} {
				if !strings.Contains(tl.Description, want) {
					t.Errorf("delegate_status description lacks %q: %s", want, tl.Description)
				}
			}
		}
	}
}

func sorted(s []string) []string {
	out := append([]string(nil), s...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func TestWrongTokenIsAToolError(t *testing.T) {
	s := newSession(t, setup(t), "not-the-token", nil)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "echo hi"})
	if !r.IsError || !strings.Contains(r.Content[0].Text, "401") {
		t.Errorf("wrong token = %+v", r)
	}
	// Nothing was started.
	recs, _ := delegation.List(parent, s.ep.Opts.Folder)
	if len(recs) != 0 {
		t.Errorf("a refused call started %d delegation(s)", len(recs))
	}
}

func TestAnotherParentsHandleIsRefused(t *testing.T) {
	folder := setup(t)
	rec, _, err := delegation.Start(delegation.StartOptions{Parent: "local/other", Delegate: "local/reviewer", Task: "sleep 30", Folder: folder, Supervisor: []string{os.Args[0]}})
	if err != nil {
		t.Fatal(err)
	}
	s := newSession(t, folder, "", nil)
	for _, tool := range []string{"delegate_status", "delegate_result", "delegate_cancel"} {
		if r := s.call(tool, map[string]any{"task_id": rec.Handle}); !r.IsError {
			t.Errorf("%s on another parent's handle = %+v, want a tool error", tool, r)
		}
	}
	if r := s.call("delegate_status", map[string]any{"task_id": "../../etc/passwd"}); !r.IsError {
		t.Errorf("a path as a handle = %+v, want a tool error", r)
	}
	t.Cleanup(func() { delegationtest.StopAll(t) })
}

func TestRestartedParentAnswersForOldHandles(t *testing.T) {
	folder := setup(t)
	first := newSession(t, folder, "", nil)
	done := first.call("delegate_to_reviewer", map[string]any{"task": "echo first"}).StructuredContent.TaskID
	asking := first.call("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 5}).StructuredContent
	if asking.State != "input-required" {
		t.Fatalf("asking = %+v", asking)
	}
	// The parent goes away: its server and its endpoints. The delegate's
	// session is detached and goes on.
	_ = first.in.Close()
	_ = first.ep.Close()

	second := newSession(t, folder, "", nil)
	if r := second.call("delegate_result", map[string]any{"task_id": done, "wait": 3}).StructuredContent; r.State != "completed" || !strings.Contains(r.Result, "first") {
		t.Errorf("old handle's result = %+v", r)
	}
	if r := second.call("delegate_status", map[string]any{"task_id": asking.TaskID}).StructuredContent; r.State != "input-required" || r.Message != "reviewer asks: which branch?" {
		t.Errorf("old question = %+v", r)
	}
	var wrap struct {
		StructuredContent ListResult `json:"structuredContent"`
	}
	l := second.call("delegate_list", nil)
	_ = json.Unmarshal(l.Raw, &wrap)
	if len(wrap.StructuredContent.Delegations) != 2 {
		t.Errorf("list after a restart = %+v", wrap.StructuredContent)
	}
	// The new endpoint never saw the old task, so the reply goes to the record.
	r := second.call("delegate_reply", map[string]any{"task_id": asking.TaskID, "message": "develop", "wait": 5}).StructuredContent
	if r.State != "completed" || !strings.Contains(r.Result, "you said develop") {
		t.Errorf("reply after a restart = %+v", r)
	}
}

// A restarted parent's delegate_list takes over the delegates its first session
// left.
func TestDelegateListAdoptsOrphans(t *testing.T) {
	folder := setup(t)
	first := newSession(t, folder, "", func(c *Config) { c.Session = "first" })
	asking := first.call("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 5}).StructuredContent
	path, err := delegation.FindHandle(asking.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	// The endpoint here records no owner of its own, so give the record one.
	if _, err := delegation.Update(path, func(r *delegation.Record) { r.OwnerSession = "first" }); err != nil {
		t.Fatal(err)
	}
	s, err := presence.Start(presence.Record{SessionID: "second", Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.End)

	second := newSession(t, folder, "", func(c *Config) { c.Session = "second" })
	second.call("delegate_list", nil)

	rec, err := delegation.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OwnerSession != "second" {
		t.Errorf("owner = %q", rec.OwnerSession)
	}
}

// ---- MCP Tasks

func (s *session) initialize(tasks bool) {
	s.t.Helper()
	caps := map[string]any{}
	if tasks {
		caps["extensions"] = map[string]any{TasksExtension: map[string]any{}}
	}
	r := s.rpc("initialize", map[string]any{"protocolVersion": "2025-11-25", "capabilities": caps})
	if r.Error != nil || !strings.Contains(string(r.Result), TasksExtension) {
		s.t.Fatalf("initialize = %s %v: the server should advertise the tasks extension", r.Result, r.Error)
	}
}

func (s *session) taskGet(id string) map[string]any {
	s.t.Helper()
	r := s.rpc("tasks/get", map[string]any{"taskId": id})
	if r.Error != nil {
		s.t.Fatalf("tasks/get: %v", r.Error)
	}
	var m map[string]any
	_ = json.Unmarshal(r.Result, &m)
	return m
}

func TestTasksPath(t *testing.T) {
	// The delegate never reads the stop request below, so it is killed when the
	// grace ends, and tasks/cancel holds until then only for a grace under MaxWait.
	t.Setenv(delegation.StopGraceEnv, "1")
	s := newSession(t, setup(t), "", clientQuestions)
	s.initialize(true)
	r := s.rpc("tools/call", map[string]any{"name": "delegate_to_reviewer", "arguments": map[string]any{"task": "ask:which branch?"}})
	var task map[string]any
	_ = json.Unmarshal(r.Result, &task)
	id, _ := task["taskId"].(string)
	if task["resultType"] != "task" || !strings.HasPrefix(id, "dlg-") || task["status"] != "working" {
		t.Fatalf("a Tasks client's call = %v, want a task at once", task)
	}
	var got map[string]any
	for i := 0; i < 100; i++ {
		got = s.taskGet(id)
		if got["status"] == "input_required" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got["status"] != "input_required" || got["inputRequests"] == nil {
		t.Fatalf("tasks/get = %v, want input_required with inputRequests", got)
	}
	u := s.rpc("tasks/update", map[string]any{"taskId": id, "inputResponses": map[string]any{"q1": map[string]any{"action": "accept", "content": map[string]any{"answer": "main"}}}})
	if u.Error != nil {
		t.Fatalf("tasks/update: %v", u.Error)
	}
	for i := 0; i < 100; i++ {
		got = s.taskGet(id)
		if got["status"] == "completed" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got["status"] != "completed" || !strings.Contains(fmt.Sprint(got["result"]), "you said main") {
		t.Errorf("tasks/get after the answer = %v", got)
	}

	// Cancel.
	r = s.rpc("tools/call", map[string]any{"name": "delegate_to_reviewer", "arguments": map[string]any{"task": "sleep 30"}})
	_ = json.Unmarshal(r.Result, &task)
	id, _ = task["taskId"].(string)
	// Cancel a run that has started: one that has not is cancelled at once,
	// which would leave the graceful path to chance.
	waitRunning(t, id)
	c := s.rpc("tasks/cancel", map[string]any{"taskId": task["taskId"]})
	var cv map[string]any
	_ = json.Unmarshal(c.Result, &cv)
	if cv["status"] != "cancelled" {
		t.Errorf("tasks/cancel = %v", cv)
	}
	if e := s.rpc("tasks/get", map[string]any{"taskId": "dlg-0000000000000000"}); e.Error == nil {
		t.Error("tasks/get of an unknown task should be an error")
	}
}

// waitRunning waits until the delegation's run is recorded.
func waitRunning(t *testing.T, id string) {
	t.Helper()
	path, err := delegation.FindHandle(id)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		if rec, err := delegation.Load(path); err == nil && rec.Pgid > 1 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the run of %s did not start", id)
}

func TestTasksClientCapabilitiesPerRequest(t *testing.T) {
	// A 2026-07-28 client has no initialize: it says what it offers on each request.
	s := newSession(t, setup(t), "", clientQuestions)
	r := s.rpc("tools/call", map[string]any{
		"name": "delegate_to_reviewer", "arguments": map[string]any{"task": "sleep 30"},
		"_meta": map[string]any{clientCapsMeta: map[string]any{"extensions": map[string]any{TasksExtension: map[string]any{}}}},
	})
	var task map[string]any
	_ = json.Unmarshal(r.Result, &task)
	if task["resultType"] != "task" {
		t.Errorf("per-request capabilities: %v, want a task", task)
	}
	_ = s.rpc("tasks/cancel", map[string]any{"taskId": task["taskId"]})
}

func TestToolName(t *testing.T) {
	for in, want := range map[string]string{"reviewer": "delegate_to_reviewer", "Code-Reviewer": "delegate_to_code_reviewer", "a.b": "delegate_to_a_b"} {
		if got := ToolName(in); got != want {
			t.Errorf("ToolName(%q) = %q, want %q", in, got, want)
		}
	}
}

// ---- elicitation during a wait (a client with elicitation but no Tasks)

// callServing is call for a client that answers the server's own requests: each
// elicitation/create it reads before the call's response goes to onElicit,
// whose result (or error message, when errMsg is set) is sent back.
func (s *session) callServing(tool string, args map[string]any, onElicit func(message string) (result any, errMsg string)) (toolRes, int) {
	s.t.Helper()
	s.nextID++
	id := s.nextID
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": args, "_meta": map[string]any{clientCapsMeta: map[string]any{"elicitation": map[string]any{}}}}})
	if _, err := s.in.Write(append(b, '\n')); err != nil {
		s.t.Fatal(err)
	}
	asked := 0
	for s.lines.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Message string `json:"message"`
			} `json:"params"`
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal(s.lines.Bytes(), &m); err != nil {
			s.t.Fatalf("bad line %q: %v", s.lines.Text(), err)
		}
		if m.Method == "elicitation/create" {
			asked++
			res, errMsg := onElicit(m.Params.Message)
			reply := map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(m.ID)}
			if errMsg != "" {
				reply["error"] = map[string]any{"code": -32601, "message": errMsg}
			} else {
				reply["result"] = res
			}
			rb, _ := json.Marshal(reply)
			if _, err := s.in.Write(append(rb, '\n')); err != nil {
				s.t.Fatal(err)
			}
			continue
		}
		var tr toolRes
		if err := json.Unmarshal(m.Result, &tr); err != nil {
			s.t.Fatal(err)
		}
		return tr, asked
	}
	s.t.Fatalf("no response to %s: %v", tool, s.lines.Err())
	return toolRes{}, 0
}

// clientQuestions is the harness's delegate_questions: client.
func clientQuestions(c *Config) { c.Questions = QuestionsClient }

func TestByDefaultAQuestionStaysWithTheModelEvenForAClientThatElicits(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	r, asked := s.callServing("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 2}, func(string) (any, string) {
		return map[string]any{"action": "accept", "content": map[string]any{"answer": "main"}}, ""
	})
	if asked != 0 || r.StructuredContent.State != "input-required" || r.StructuredContent.Message != "reviewer asks: which branch?" {
		t.Errorf("asked %d, %+v", asked, r.StructuredContent)
	}
	if r.StructuredContent.AskedAt == "" {
		t.Errorf("no asked_at on %+v", r.StructuredContent)
	}
}

func TestElicitationDuringAWaitAnswersTheQuestion(t *testing.T) {
	s := newSession(t, setup(t), "", clientQuestions)
	var got string
	r, asked := s.callServing("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 10}, func(m string) (any, string) {
		got = m
		return map[string]any{"action": "accept", "content": map[string]any{"answer": "main"}}, ""
	})
	if asked != 1 || !strings.Contains(got, "which branch?") {
		t.Errorf("elicited %d times, message %q", asked, got)
	}
	if r.StructuredContent.State != "completed" || !strings.Contains(r.StructuredContent.Result, "you said main") {
		t.Errorf("after the elicited answer = %+v", r.StructuredContent)
	}
}

func TestADeclinedElicitationLeavesTheQuestionForTheModel(t *testing.T) {
	// Copilot CLI's -p declines at once, with no one to ask. That is not the
	// delegate's answer: the question stays open, and the parent's model
	// answers it with delegate_reply.
	s := newSession(t, setup(t), "", clientQuestions)
	r, asked := s.callServing("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 10}, func(string) (any, string) {
		return map[string]any{"action": "decline"}, ""
	})
	sc := r.StructuredContent
	if asked != 1 || sc.State != "input-required" || !strings.HasPrefix(sc.Message, "reviewer asks: which branch?") || !strings.Contains(sc.Message, "delegate_reply") {
		t.Fatalf("declined: asked %d, %+v", asked, sc)
	}
	done := s.call("delegate_reply", map[string]any{"task_id": sc.TaskID, "message": "main", "wait": 5}).StructuredContent
	if done.State != "completed" || !strings.Contains(done.Result, "you said main") {
		t.Errorf("after delegate_reply = %+v", done)
	}
}

func TestARefusedElicitationLeavesTheQuestionForTheModel(t *testing.T) {
	// Cursor's CLI declines elicitation without asking: the request comes back
	// as an error. The question is not lost: it is in the result, and the
	// parent's model answers it with delegate_reply on the same task.
	s := newSession(t, setup(t), "", clientQuestions)
	r, asked := s.callServing("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 10}, func(string) (any, string) {
		return nil, "elicitation is not supported"
	})
	if asked != 1 || r.StructuredContent.State != "input-required" || !strings.HasPrefix(r.StructuredContent.Message, "reviewer asks: which branch?") {
		t.Fatalf("refused: asked %d, %+v", asked, r.StructuredContent)
	}
	// Waiting again does not put the same question to the client twice.
	again, asked := s.callServing("delegate_status", map[string]any{"task_id": r.StructuredContent.TaskID, "wait": 1}, func(string) (any, string) {
		return nil, "elicitation is not supported"
	})
	if asked != 0 || again.StructuredContent.State != "input-required" {
		t.Errorf("again: asked %d, %+v", asked, again.StructuredContent)
	}
	done := s.call("delegate_reply", map[string]any{"task_id": r.StructuredContent.TaskID, "message": "develop", "wait": 5}).StructuredContent
	if done.State != "completed" || !strings.Contains(done.Result, "you said develop") {
		t.Errorf("after delegate_reply = %+v", done)
	}
}

func TestNoElicitationCapabilityMeansNoElicitation(t *testing.T) {
	// A client that does not offer it (claude -p) is never sent the request:
	// call() reads exactly one line per request, so an extra line would fail
	// the next call.
	s := newSession(t, setup(t), "", nil)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "ask:which branch?", "wait": 2}).StructuredContent
	if r.State != "input-required" {
		t.Fatalf("headless = %+v", r)
	}
	if again := s.call("delegate_status", map[string]any{"task_id": r.TaskID}).StructuredContent; again.State != "input-required" {
		t.Errorf("status = %+v", again)
	}
}

func TestAQuestionNobodyAnswersStaysOpenAfterTheDelegatesWait(t *testing.T) {
	// The delegate waits one second for its parent, then goes on: the parent,
	// which never answered, finds the delegation completed and its question
	// still on the record.
	s := newSession(t, setup(t), "", nil)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "askshort:which branch?", "wait": 5}).StructuredContent
	if r.State != "input-required" {
		t.Fatalf("asking = %+v", r)
	}
	var done Result
	for i := 0; i < 100; i++ {
		done = s.call("delegate_status", map[string]any{"task_id": r.TaskID}).StructuredContent
		if done.State == "completed" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if done.State != "completed" || !strings.Contains(done.Result, "no answer: unanswered") {
		t.Errorf("after the delegate's wait ran out = %+v", done)
	}
	path, _ := delegation.FindHandle(r.TaskID)
	rec, _ := delegation.Load(path)
	if len(rec.Questions) != 1 || rec.Questions[0].Answer != nil {
		t.Errorf("questions = %+v", rec.Questions)
	}
}

func TestYnhPsListsLiveSessions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	s := newSession(t, setup(t), "", nil)
	ps, err := presence.Start(presence.Record{SessionID: "ps-1", Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive})
	if err != nil {
		t.Fatal(err)
	}
	defer ps.End()
	raw := s.call("ynh_ps", nil).Raw
	if !strings.Contains(string(raw), `ps-1`) || !strings.Contains(string(raw), `ynh:ps-1`) {
		t.Errorf("ynh_ps = %s", raw)
	}
}

// A refusal the guard decides before the session starts reaches the parent
// with its reason and Fix line every time, not only when the failed status
// arrives before the parent reads the task (ynh #955). Depth zero and a
// self-loop, repeated.
func TestARefusedDelegationAlwaysCarriesItsReasonAndFixLine(t *testing.T) {
	cases := []struct {
		name, env, val, want string
	}{
		{"depth zero", delegation.MaxDepthEnv, "0", delegation.MaxDepthEnv},
		{"self-loop", delegation.ChainEnv, "local/reviewer", "loop"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(c.env, c.val)
			s := newSession(t, setup(t), "", nil)
			for i := 0; i < 20; i++ {
				r := s.call("delegate_to_reviewer", map[string]any{"task": "echo should-not-run"})
				got := r.StructuredContent
				if got.State != "failed" || !strings.Contains(got.Message, c.want) || !strings.Contains(got.Message, "Fix:") {
					t.Fatalf("refusal %d: state %q, message %q; want the reason (%s) and a Fix line", i, got.State, got.Message, c.want)
				}
			}
		})
	}
}

// The delegate tool takes an optional model and effort, which win over the
// parent's entry and the delegate's default; delegate_status and
// delegate_result show what the delegation used and where each came from.
func TestPerCallModelAndEffortWinAndAreReported(t *testing.T) {
	s := newSessionWith(t, setup(t), "", nil, func(o *a2aserve.Options) {
		o.Model, o.Effort = "entry-m", "medium"
		o.DefaultModel, o.DefaultEffort = "def-m", "low"
	})
	started := s.call("delegate_to_reviewer", map[string]any{"task": "echo hi", "model": "call-m", "effort": "high", "wait": 5})
	if started.IsError {
		t.Fatalf("tool error: %s", started.Content[0].Text)
	}
	for _, r := range []Result{started.StructuredContent,
		s.call("delegate_status", map[string]any{"task_id": started.StructuredContent.TaskID}).StructuredContent,
		s.call("delegate_result", map[string]any{"task_id": started.StructuredContent.TaskID}).StructuredContent,
		listed(t, s),
	} {
		if r.Model != "call-m" || r.ModelFrom != "call" || r.Effort != "high" || r.EffortFrom != "call" {
			t.Errorf("reported %+v, want call-m/high from the call", r)
		}
	}
}

func TestWithNoCallChoiceTheEntryThenTheDelegateDefaultThenTheVendorApply(t *testing.T) {
	tests := []struct {
		name               string
		entry, deflt       [2]string
		model, modelFrom   string
		effort, effortFrom string
	}{
		{"entry", [2]string{"entry-m", "medium"}, [2]string{"def-m", "low"}, "entry-m", "entry", "medium", "entry"},
		{"delegate default", [2]string{}, [2]string{"def-m", "low"}, "def-m", "delegate_default", "low", "delegate_default"},
		{"vendor default", [2]string{}, [2]string{}, "", "vendor_default", "", "vendor_default"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSessionWith(t, setup(t), "", nil, func(o *a2aserve.Options) {
				o.Model, o.Effort = tt.entry[0], tt.entry[1]
				o.DefaultModel, o.DefaultEffort = tt.deflt[0], tt.deflt[1]
			})
			r := s.call("delegate_to_reviewer", map[string]any{"task": "echo hi", "wait": 5}).StructuredContent
			if r.Model != tt.model || r.ModelFrom != tt.modelFrom || r.Effort != tt.effort || r.EffortFrom != tt.effortFrom {
				t.Errorf("reported %+v", r)
			}
		})
	}
}

func TestABadModelOrEffortIsAToolErrorAndStartsNothing(t *testing.T) {
	folder := setup(t)
	s := newSession(t, folder, "", nil)
	for args, want := range map[string]map[string]any{
		"effort": {"task": "echo hi", "effort": "max"},
		"model":  {"task": "echo hi", "model": "--yolo"},
	} {
		r := s.call("delegate_to_reviewer", want)
		if !r.IsError || !strings.Contains(r.Content[0].Text, args) {
			t.Errorf("%s: got %+v", args, r)
		}
	}
	if recs, _ := delegation.List(parent, folder); len(recs) != 0 {
		t.Errorf("a refused call left a delegation: %v", recs)
	}
}

func TestTheDelegateToolDeclaresModelAndEffort(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	var list struct {
		Tools []struct {
			Name        string
			InputSchema struct {
				Properties map[string]struct {
					Type string
					Enum []string
				}
			}
		}
	}
	if err := json.Unmarshal(s.rpc("tools/list", nil).Result, &list); err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if tool.Name != "delegate_to_reviewer" {
			continue
		}
		p := tool.InputSchema.Properties
		if p["model"].Type != "string" || p["effort"].Type != "string" || strings.Join(p["effort"].Enum, ",") != "low,medium,high" {
			t.Errorf("properties = %+v", p)
		}
		return
	}
	t.Fatal("no delegate_to_reviewer tool")
}

// listed is the one delegation delegate_list shows.
func listed(t *testing.T, s *session) Result {
	t.Helper()
	var l struct {
		StructuredContent ListResult `json:"structuredContent"`
	}
	if err := json.Unmarshal(s.call("delegate_list", nil).Raw, &l); err != nil || len(l.StructuredContent.Delegations) != 1 {
		t.Fatalf("delegate_list: %v %+v", err, l)
	}
	return l.StructuredContent.Delegations[0]
}

// delegate_status, delegate_result and delegate_list carry the level the
// delegate opened at and where it came from (ynh #1058).
func TestResultCarriesTheLevelAndItsSource(t *testing.T) {
	s := New(Config{})
	r := s.resultOf(&delegation.Record{Handle: "dlg-1", Delegate: "local/reviewer", Status: delegation.StatusRunning, AutoApprove: "edits", AutoApproveFrom: "entry"})
	if r.AutoApprove != "edits" || r.AutoApproveFrom != "entry" {
		t.Errorf("result = %+v", r)
	}
	b, _ := json.Marshal(r)
	if !strings.Contains(string(b), `"auto_approve":"edits"`) || !strings.Contains(string(b), `"auto_approve_from":"entry"`) {
		t.Errorf("json = %s", b)
	}
}

// The result's auto_approve_from enum is built from permission.Sources, so it
// accepts every word a record can carry, and a test keeps it in step.
func TestResultSchemaSourcesMatchPermissionSources(t *testing.T) {
	props := resultSchema["properties"].(map[string]any)["auto_approve_from"].(map[string]any)["enum"].([]string)
	var want []string
	for _, s := range permission.Sources {
		want = append(want, string(s))
	}
	if !slices.Equal(props, want) {
		t.Errorf("schema enum %v, want %v", props, want)
	}
	for _, w := range []string{"harness", "flag", "interactive"} {
		if !slices.Contains(props, w) {
			t.Errorf("%s missing from the schema", w)
		}
	}
}

// ynh_ps gives the listing `ynh ps` does: a delegate only an A2A endpoint
// knows shows as idle, and a delegate record whose endpoint stopped answering
// reads unreachable (ynh #915).
func TestYnhPsMergesA2AEndpoints(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	s := newSession(t, setup(t), "", nil)
	up, err := a2aserve.Open(a2aserve.Options{Name: "reviewer", Label: "reviewer", Delegate: "local/reviewer"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = up.Close() }()
	down, err := a2aserve.Open(a2aserve.Options{Name: "builder", Label: "builder", Delegate: "local/builder"})
	if err != nil {
		t.Fatal(err)
	}
	downCard := down.CardURL
	if err := down.Close(); err != nil {
		t.Fatal(err)
	}
	parent, err := presence.Start(presence.Record{SessionID: "parent1", Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive, Cwd: "/w",
		Endpoints: []presence.Endpoint{
			{Name: "reviewer", Delegate: "local/reviewer", Card: up.CardURL},
			{Name: "builder", Delegate: "local/builder", Card: downCard},
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer parent.End()
	d, err := presence.Start(presence.Record{SessionID: "del1", Harness: "builder", Vendor: "claude", Mode: presence.ModeDelegate, OwnerSession: "parent1", Cwd: "/w"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.End()

	var got struct {
		Sessions []struct {
			SessionID, Harness, Status, Source, Endpoint string
		} `json:"sessions"`
	}
	r := s.call("ynh_ps", nil)
	if err := json.Unmarshal([]byte(r.Content[0].Text), &got); err != nil {
		t.Fatalf("%v: %s", err, r.Raw)
	}
	status := map[string]string{}
	for _, e := range got.Sessions {
		status[e.Harness] = e.Status
		if e.Harness == "reviewer" && (e.Source != "endpoint" || e.Endpoint != up.CardURL) {
			t.Errorf("reviewer = %+v", e)
		}
	}
	if status["reviewer"] != "idle" {
		t.Errorf("endpoint-only delegate status = %q, want idle; sessions %+v", status["reviewer"], got.Sessions)
	}
	if status["builder"] != "unreachable" {
		t.Errorf("record with a dead endpoint status = %q, want unreachable", status["builder"])
	}
}

// The delegate tool offers bead, and a call's bead is carried in the A2A
// message metadata to the delegation record.
func TestABeadOnTheCallReachesTheDelegationRecord(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	r := s.call("delegate_to_reviewer", map[string]any{"task": "echo hi", "bead": "ynw-42", "wait": 5})
	if r.IsError {
		t.Fatalf("tool error: %s", r.Content[0].Text)
	}
	path, err := delegation.FindHandle(r.StructuredContent.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := delegation.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Bead != "ynw-42" {
		t.Errorf("record bead = %q, want ynw-42", rec.Bead)
	}
}

// Codex speaks 2026-07-28: no initialize, the version in every request's _meta.
// It loads no tools from a reply that lacks the revision's fields (ynh #1292).
func TestRepliesTakeTheShapeOfTheRevisionAsked(t *testing.T) {
	s := newSession(t, setup(t), "", nil)
	meta := map[string]any{"io.modelcontextprotocol/protocolVersion": "2026-07-28"}
	result := func(method string, params map[string]any) map[string]any {
		r := s.rpc(method, params)
		if r.Error != nil {
			t.Fatalf("%s: %v", method, r.Error)
		}
		var m map[string]any
		_ = json.Unmarshal(r.Result, &m)
		return m
	}
	for _, method := range []string{"server/discover", "tools/list"} {
		m := result(method, map[string]any{"_meta": meta})
		if m["resultType"] != "complete" || m["ttlMs"] != float64(0) || m["cacheScope"] != "private" {
			t.Errorf("%s = %v", method, m)
		}
	}
	m := result("tools/call", map[string]any{"name": "delegate_list", "_meta": meta})
	if m["resultType"] != "complete" || m["isError"] != false {
		t.Errorf("tools/call = %v", m)
	}
	if m := result("tools/list", map[string]any{}); m["resultType"] != nil || m["ttlMs"] != nil {
		t.Errorf("tools/list for an earlier revision = %v", m)
	}
}
