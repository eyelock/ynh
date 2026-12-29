package a2aserve

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2aclient/agentcard"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/delegation/delegationtest"
	"github.com/eyelock/ynh/internal/parentmcp"
	"github.com/eyelock/ynh/internal/permission"
)

// The delegate's session is this test binary in a helper mode, and its "ynh
// run" is `sh -c <task>`, except that a task "ask:<question>" is a delegate
// that asks its parent a question through the delegation record and waits for
// the answer there.
func TestMain(m *testing.M) {
	switch os.Getenv("A2ASERVE_HELPER") {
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
				c.Env = append(os.Environ(), "A2ASERVE_HELPER=ask", "A2ASERVE_RECORD="+delegation.RecordPath(r.Parent, r.Folder, r.Handle), "A2ASERVE_QUESTION="+q)
				if short {
					c.Env = append(c.Env, "A2ASERVE_WAIT=short")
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
		path := os.Getenv("A2ASERVE_RECORD")
		wait := 20 * time.Second
		if os.Getenv("A2ASERVE_WAIT") != "" {
			wait = time.Second
		}
		// "person:<question>" raises it for a person and works on a moment.
		if q, ok := strings.CutPrefix(os.Getenv("A2ASERVE_QUESTION"), "person:"); ok {
			if _, err := parentmcp.AskPerson(path, q); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			stay := 2 * time.Second
			if os.Getenv("A2ASERVE_STAY") != "" {
				stay = time.Minute
			}
			time.Sleep(stay)
			fmt.Println("went on without it")
			os.Exit(0)
		}
		// "<question>|person:<question>" withdraws the first once its wait is
		// over, raises the second for a person and works on for a moment.
		question, person, then := strings.Cut(os.Getenv("A2ASERVE_QUESTION"), "|person:")
		o, err := parentmcp.Ask(context.Background(), path, question, "", false, wait, 20*time.Millisecond)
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
		if then {
			if _, err := parentmcp.Ask(context.Background(), path, "", o.QuestionID, true, wait, 20*time.Millisecond); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if _, err := parentmcp.AskPerson(path, person); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			time.Sleep(3 * time.Second)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func setup(t *testing.T) (folder string) {
	t.Helper()
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("A2ASERVE_HELPER", "supervise")
	folder = t.TempDir()
	// Registered after the temp folders, so it runs before they are removed:
	// a delegation's supervisor still writes its record after the run ends.
	t.Cleanup(func() { delegationtest.StopAll(t) })
	return folder
}

func open(t *testing.T, folder, name string) *Endpoint {
	t.Helper()
	e, err := Open(Options{
		Name: name, Label: "github.com/x/" + name, Parent: "local/parent", Delegate: "local/" + name,
		Folder: folder, Supervisor: []string{os.Args[0]},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func records(t *testing.T) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(delegation.Dir(), "*", "*", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func client(t *testing.T, e *Endpoint, token string) (*a2aclient.Client, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	card, err := agentcard.DefaultResolver.Resolve(ctx, e.CardURL)
	if err != nil {
		t.Fatal(err)
	}
	store := a2aclient.NewInMemoryCredentialsStore()
	store.Set("s", "bearer", a2aclient.AuthCredential(token))
	c, err := a2aclient.NewFromCard(ctx, card, a2aclient.WithCallInterceptors(&a2aclient.AuthInterceptor{Service: store}))
	if err != nil {
		t.Fatal(err)
	}
	return c, a2aclient.AttachSessionID(ctx, "s")
}

func send(t *testing.T, c *a2aclient.Client, ctx context.Context, taskID, text string, async bool) *a2a.Task {
	t.Helper()
	m := a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(text))
	if taskID != "" {
		m.TaskID = a2a.TaskID(taskID)
	}
	req := &a2a.SendMessageRequest{Message: m}
	if async {
		req.Config = &a2a.SendMessageConfig{ReturnImmediately: true}
	}
	r, err := c.SendMessage(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	task, ok := r.(*a2a.Task)
	if !ok {
		t.Fatalf("want a task, got %T", r)
	}
	return task
}

func artifactText(task *a2a.Task) string {
	var b strings.Builder
	for _, a := range task.Artifacts {
		for _, p := range a.Parts {
			b.WriteString(p.Text())
		}
	}
	return b.String()
}

func waitState(t *testing.T, c *a2aclient.Client, ctx context.Context, id a2a.TaskID, want a2a.TaskState) *a2a.Task {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		task, err := c.GetTask(ctx, &a2a.GetTaskRequest{ID: id})
		if err != nil {
			t.Fatal(err)
		}
		if task.Status.State == want {
			return task
		}
		if time.Now().After(deadline) {
			t.Fatalf("task stayed %s, want %s", task.Status.State, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestACardFetchAndARefusedCallStartNoSession(t *testing.T) {
	folder := setup(t)
	e := open(t, folder, "reviewer")

	resp, err := http.Get(e.CardURL + "/.well-known/agent-card.json")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("card: %v %v", resp, err)
	}
	_ = resp.Body.Close()
	body := `{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[{"text":"echo hi"}]}}}`
	for name, auth := range map[string]string{"wrong token": "Bearer nope", "no token": ""} {
		req, _ := http.NewRequest("POST", e.CardURL+"/a2a", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: HTTP %d, want 401", name, resp.StatusCode)
		}
	}
	if got := records(t); len(got) != 0 {
		t.Fatalf("a card fetch or a refused call wrote a record: %v", got)
	}
}

func TestWrongTokenThroughTheClientIsRefused(t *testing.T) {
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, "wrong")
	_, err := c.SendMessage(ctx, &a2a.SendMessageRequest{Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("echo hi"))})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("want a 401, got %v", err)
	}
	if len(records(t)) != 0 {
		t.Fatal("a refused call started a session")
	}
}

func TestFirstMessageStartsTheSessionAndStatusFollowsIt(t *testing.T) {
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "echo hello", false)
	if task.Status.State != a2a.TaskStateCompleted || artifactText(task) != "hello\n" {
		t.Fatalf("got %s %q", task.Status.State, artifactText(task))
	}
	if task.ID == "" || task.ContextID == "" {
		t.Fatalf("a result must carry the task and context ids: %q %q", task.ID, task.ContextID)
	}
	if len(records(t)) != 1 {
		t.Fatalf("want one record, got %v", records(t))
	}
	got := waitState(t, c, ctx, task.ID, a2a.TaskStateCompleted)
	if artifactText(got) != "hello\n" {
		t.Fatalf("status: %q", artifactText(got))
	}
}

func TestTaskCarriesTheDelegationHandle(t *testing.T) {
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "sleep 30", true)
	handle, _ := task.Metadata[MetaHandle].(string)
	recs := records(t)
	if len(recs) != 1 || handle == "" || !strings.HasSuffix(recs[0], handle+".json") {
		t.Fatalf("the first task's metadata handle %q does not name the record %v", handle, recs)
	}
	// And a later read of the task still carries it.
	if got := waitState(t, c, ctx, task.ID, a2a.TaskStateWorking); got.Metadata[MetaHandle] != handle {
		t.Errorf("a read of the task lost the handle: %v", got.Metadata)
	}
	path, err := delegation.FindHandle(handle)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := delegation.Cancel(path); err != nil {
		t.Fatal(err)
	}
}

func TestInputRequiredIsAnsweredOnTheSameTask(t *testing.T) {
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "ask:Which colour?", false)
	if task.Status.State != a2a.TaskStateInputRequired || task.Status.Message == nil || messageText(task.Status.Message) != "Which colour?" {
		t.Fatalf("got %s %+v", task.Status.State, task.Status.Message)
	}
	done := send(t, c, ctx, string(task.ID), "blue", false)
	if done.ID != task.ID || done.Status.State != a2a.TaskStateCompleted || !strings.Contains(artifactText(done), "you said blue") {
		t.Fatalf("got %s %q on %s", done.Status.State, artifactText(done), done.ID)
	}
}

func TestCancelStopsTheRunsProcessGroup(t *testing.T) {
	t.Setenv(delegation.StopGraceEnv, "1") // the run ignores the stop message: it is killed after this
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	// A non-blocking send returns at once; the task goes on.
	task := send(t, c, ctx, "", "sleep 60", true)
	waitState(t, c, ctx, task.ID, a2a.TaskStateWorking)
	rec := waitRecord(t, func(r *delegation.Record) bool { return r.Status == delegation.StatusRunning && r.Pgid > 1 })
	got, err := c.CancelTask(ctx, &a2a.CancelTaskRequest{ID: task.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status.State != a2a.TaskStateCanceled {
		t.Fatalf("got %s", got.Status.State)
	}
	deadline := time.Now().Add(10 * time.Second)
	for syscall.Kill(-rec.Pgid, 0) == nil && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if syscall.Kill(-rec.Pgid, 0) == nil {
		t.Fatal("the run's process group is still alive after cancel")
	}
	// Let the session finish writing before the temp dir goes.
	for i := 0; i < 250 && syscall.Kill(rec.Pid, 0) == nil; i++ {
		time.Sleep(20 * time.Millisecond)
	}
}

func waitRecord(t *testing.T, ok func(*delegation.Record) bool) *delegation.Record {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range records(t) {
			if r, err := delegation.Load(p); err == nil && ok(r) {
				return r
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("no record reached the wanted state")
	return nil
}

func TestAFailedTaskCarriesTheLogTail(t *testing.T) {
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	// Nothing on stdout: the reason is only in the log.
	task := send(t, c, ctx, "", "echo oops-from-stderr >&2; exit 3", false)
	if task.Status.State != a2a.TaskStateFailed || task.Status.Message == nil {
		t.Fatalf("got %s %+v", task.Status.State, task.Status.Message)
	}
	msg := messageText(task.Status.Message)
	if !strings.Contains(msg, "oops-from-stderr") || !strings.Contains(msg, "exit code 3") {
		t.Fatalf("the failure message lacks the log tail and exit code: %q", msg)
	}
}

func TestLogTailKeepsOnlyTheLastLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log")
	var b strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	_ = os.WriteFile(p, []byte(b.String()), 0o600)
	got := LogTail(p, LogTailLines)
	lines := strings.Split(got, "\n")
	if len(lines) != LogTailLines || lines[0] != "line 61" || lines[len(lines)-1] != "line 100" {
		t.Fatalf("got %d lines, %q ... %q", len(lines), lines[0], lines[len(lines)-1])
	}
}

func TestADelegateDoesNotInheritItsParentsEndpoints(t *testing.T) {
	folder := setup(t)
	t.Setenv("YNH_DELEGATES", "other")
	t.Setenv("YNH_DELEGATE_OTHER_CARD", "http://127.0.0.1:1")
	t.Setenv("YNH_DELEGATE_OTHER_AUTH", "Bearer secret")
	t.Setenv("A2ACLI_AGENT_CARD", "http://127.0.0.1:1")
	t.Setenv("A2ACLI_AUTH", "Bearer secret")
	t.Setenv("KEEP_ME", "yes")
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "env", false)
	out := artifactText(task)
	if strings.Contains(out, "YNH_DELEGATE") || strings.Contains(out, "A2ACLI_") || strings.Contains(out, "secret") {
		t.Fatalf("the delegate inherited its parent's endpoints:\n%s", out)
	}
	if !strings.Contains(out, "KEEP_ME=yes") {
		t.Fatal("the delegate lost its ordinary environment")
	}
}

func ep(name, card, token string) *Endpoint {
	return &Endpoint{Opts: Options{Name: name, Label: "github.com/x/" + name}, CardURL: card, Token: token}
}

func TestEnvForOneDelegateAlsoSetsTheA2ACLIValues(t *testing.T) {
	env, err := Env([]*Endpoint{ep("code-reviewer", "http://127.0.0.1:5001", "tok1")})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"YNH_DELEGATES=code-reviewer",
		"YNH_DELEGATE_CODE_REVIEWER_CARD=http://127.0.0.1:5001",
		"YNH_DELEGATE_CODE_REVIEWER_AUTH=Bearer tok1",
		"A2ACLI_AGENT_CARD=http://127.0.0.1:5001",
		"A2ACLI_AUTH=Bearer tok1",
	}
	if strings.Join(env, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(env, "\n"), strings.Join(want, "\n"))
	}
}

func TestEnvForSeveralDelegatesSetsNoA2ACLIValues(t *testing.T) {
	env, err := Env([]*Endpoint{ep("tester", "http://127.0.0.1:5002", "t2"), ep("reviewer", "http://127.0.0.1:5001", "t1")})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "A2ACLI_") {
		t.Fatalf("the a2a CLI would silently pick one:\n%s", joined)
	}
	for _, w := range []string{"YNH_DELEGATES=reviewer,tester", "YNH_DELEGATE_REVIEWER_CARD=http://127.0.0.1:5001", "YNH_DELEGATE_TESTER_AUTH=Bearer t2"} {
		if !strings.Contains(joined, w) {
			t.Errorf("missing %q in\n%s", w, joined)
		}
	}
}

func TestEnvWithNoDelegatesSetsNothing(t *testing.T) {
	if env, err := Env(nil); err != nil || len(env) != 0 {
		t.Fatalf("got %v %v", env, err)
	}
}

func TestEnvNameCollisionIsRefusedNamingBoth(t *testing.T) {
	_, err := Env([]*Endpoint{ep("code-reviewer", "c1", "t1"), ep("code.reviewer", "c2", "t2")})
	if err == nil {
		t.Fatal("a collision was accepted")
	}
	for _, w := range []string{"github.com/x/code-reviewer", "github.com/x/code.reviewer", "CODE_REVIEWER"} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("the refusal does not name %q: %v", w, err)
		}
	}
}

func TestEnvName(t *testing.T) {
	for in, want := range map[string]string{"reviewer": "REVIEWER", "code-reviewer": "CODE_REVIEWER", "a.b/c d": "A_B_C_D", "v2": "V2"} {
		if got := EnvName(in); got != want {
			t.Errorf("EnvName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEachEndpointHasItsOwnTokenAndPort(t *testing.T) {
	folder := setup(t)
	a, b := open(t, folder, "a"), open(t, folder, "b")
	if a.Token == b.Token || a.CardURL == b.CardURL || len(a.Token) < 32 {
		t.Fatalf("endpoints share or weaken credentials: %q %q", a.Token, b.Token)
	}
	// One endpoint's token does not open the other.
	c, ctx := client(t, b, a.Token)
	if _, err := c.SendMessage(ctx, &a2a.SendMessageRequest{Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("echo hi"))}); err == nil {
		t.Fatal("another delegate's token was accepted")
	}
}

func TestAQuestionNobodyAnswersEndsWithTheDelegatesWait(t *testing.T) {
	// The a2a CLI route: the task shows input-required while the delegate
	// waits, and carries on to completion when its wait runs out.
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "askshort:Which colour?", false)
	if task.Status.State != a2a.TaskStateInputRequired {
		t.Fatalf("got %s", task.Status.State)
	}
	// The task shows input-required until it is next spoken to; a message
	// then is not an answer, and the task follows the record to its end.
	waitRecord(t, func(r *delegation.Record) bool { return r.Status.Final() })
	done := send(t, c, ctx, string(task.ID), "never mind", false)
	if done.Status.State != a2a.TaskStateCompleted || !strings.Contains(artifactText(done), "no answer: unanswered") {
		t.Errorf("got %s %q", done.Status.State, artifactText(done))
	}
}

// A withdrawn question leaves the task input-required; a later question for a
// person must not stop the next message following the record to its end.
func TestAMessageAfterALapsedQuestionAndOneForAPersonFollowsTheRecord(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ready func(*delegation.Record) bool
	}{
		{"finished", func(r *delegation.Record) bool { return r.Status.Final() }},
		{"still running", func(r *delegation.Record) bool {
			return r.Status == delegation.StatusRunning && len(r.HumanQuestions()) > 0
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := setup(t)
			e := open(t, folder, "reviewer")
			c, ctx := client(t, e, e.Token)
			task := send(t, c, ctx, "", "askshort:Which colour?|person:may I spend it?", false)
			if task.Status.State != a2a.TaskStateInputRequired {
				t.Fatalf("got %s", task.Status.State)
			}
			waitRecord(t, tc.ready)
			done := send(t, c, ctx, string(task.ID), "never mind", false)
			if done.Status.State != a2a.TaskStateCompleted || !strings.Contains(artifactText(done), "no answer: unanswered") {
				t.Fatalf("got %s %q %+v", done.Status.State, artifactText(done), done.Status.Message)
			}
			if done.Status.Message == nil || !strings.Contains(messageText(done.Status.Message), "may I spend it?") {
				t.Errorf("status message = %+v", done.Status.Message)
			}
			rec := waitRecord(t, func(r *delegation.Record) bool { return r.Status.Final() })
			if qs := rec.HumanQuestions(); len(qs) != 1 || qs[0].Answer != nil {
				t.Errorf("the person's question = %+v", qs)
			}
		})
	}
}

// A delegation the guard refuses is the task's failure, with the reason and
// its Fix line: the parent's delegate tool returns it as its result, and no
// session or record is started (ynh #892).
func TestARefusedDelegationIsAFailedTaskWithAFixLine(t *testing.T) {
	folder := setup(t)
	t.Setenv(delegation.ChainEnv, "local/reviewer")
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "echo should-not-run", false)
	if task.Status.State != a2a.TaskStateFailed || task.Status.Message == nil {
		t.Fatalf("got %s %+v", task.Status.State, task.Status.Message)
	}
	msg := messageText(task.Status.Message)
	if !strings.Contains(msg, "loop") || !strings.Contains(msg, "Fix:") {
		t.Fatalf("the refusal lacks the loop and a Fix line: %q", msg)
	}
	if n := len(records(t)); n != 0 {
		t.Errorf("a refused delegation left %d record(s)", n)
	}
}

func TestTaskListWithTheTokenListsTheDelegatesTasksAndWithoutItIsRefused(t *testing.T) {
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "echo hello", false)
	got, err := c.ListTasks(ctx, &a2a.ListTasksRequest{})
	if err != nil {
		t.Fatalf("task list with the right token: %v", err)
	}
	if len(got.Tasks) != 1 || got.Tasks[0].ID != task.ID {
		t.Fatalf("want the one task %s, got %+v", task.ID, got.Tasks)
	}
	bad, badCtx := client(t, e, "wrong")
	if _, err := bad.ListTasks(badCtx, &a2a.ListTasksRequest{}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("task list with a wrong token: want a 401, got %v", err)
	}
}

// openWith is open with the endpoint's model and effort layers set.
func openWith(t *testing.T, folder string, mutate func(*Options)) *Endpoint {
	t.Helper()
	o := Options{
		Name: "reviewer", Label: "github.com/x/reviewer", Parent: "local/parent", Delegate: "local/reviewer",
		Folder: folder, Supervisor: []string{os.Args[0]}, Vendor: "claude",
	}
	mutate(&o)
	e, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

// sendWith sends a first message that carries the parent's per-call choice.
func sendWith(t *testing.T, e *Endpoint, model, effort string) *a2a.Task {
	t.Helper()
	c, ctx := client(t, e, e.Token)
	m := a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("echo ok"))
	if model != "" {
		m.SetMeta(MetaModel, model)
	}
	if effort != "" {
		m.SetMeta(MetaEffort, effort)
	}
	r, err := c.SendMessage(ctx, &a2a.SendMessageRequest{Message: m})
	if err != nil {
		t.Fatal(err)
	}
	task, ok := r.(*a2a.Task)
	if !ok {
		t.Fatalf("want a task, got %T", r)
	}
	return task
}

func onlyRecord(t *testing.T) *delegation.Record {
	t.Helper()
	recs := records(t)
	if len(recs) != 1 {
		t.Fatalf("want one record, got %v", recs)
	}
	rec, err := delegation.Load(recs[0])
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

// The four levels, for both model and effort, on the a2a transport: the
// parent's per-call choice, its entry's, the delegate harness's own default,
// the vendor's. A higher level overrides a lower one, and model and effort
// are chosen each on its own.
func TestPrecedenceOfModelAndEffortOnA2A(t *testing.T) {
	tests := []struct {
		name                       string
		call                       [2]string // model, effort in the call
		entry                      [2]string
		deflt                      [2]string
		wantModel, wantModelFrom   string
		wantEffort, wantEffortFrom string
	}{
		{"call wins over every other layer", [2]string{"call-m", "high"}, [2]string{"entry-m", "medium"}, [2]string{"def-m", "low"},
			"call-m", "call", "high", "call"},
		{"entry wins over the delegate default and the vendor", [2]string{}, [2]string{"entry-m", "medium"}, [2]string{"def-m", "low"},
			"entry-m", "entry", "medium", "entry"},
		{"delegate default wins over the vendor", [2]string{}, [2]string{}, [2]string{"def-m", "low"},
			"def-m", "delegate_default", "low", "delegate_default"},
		{"the vendor's default when nothing names one", [2]string{}, [2]string{}, [2]string{},
			"", "vendor_default", "", "vendor_default"},
		{"model and effort resolve on their own", [2]string{"call-m", ""}, [2]string{"entry-m", "medium"}, [2]string{"", "low"},
			"call-m", "call", "medium", "entry"},
		{"an effort in the call leaves the model to the entry", [2]string{"", "high"}, [2]string{"entry-m", ""}, [2]string{"def-m", "low"},
			"entry-m", "entry", "high", "call"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folder := setup(t)
			e := openWith(t, folder, func(o *Options) {
				o.Model, o.Effort = tt.entry[0], tt.entry[1]
				o.DefaultModel, o.DefaultEffort = tt.deflt[0], tt.deflt[1]
			})
			task := sendWith(t, e, tt.call[0], tt.call[1])
			if task.Status.State != a2a.TaskStateCompleted {
				t.Fatalf("task %s: %v", task.Status.State, task.Status.Message)
			}
			rec := onlyRecord(t)
			if rec.Model != tt.wantModel || rec.ModelFrom != tt.wantModelFrom {
				t.Errorf("model = %q from %q, want %q from %q", rec.Model, rec.ModelFrom, tt.wantModel, tt.wantModelFrom)
			}
			if rec.Effort != tt.wantEffort || rec.EffortFrom != tt.wantEffortFrom {
				t.Errorf("effort = %q from %q, want %q from %q", rec.Effort, rec.EffortFrom, tt.wantEffort, tt.wantEffortFrom)
			}
		})
	}
}

func TestACallThatCannotBeHonouredFailsTheTaskWithItsReason(t *testing.T) {
	for name, tt := range map[string]struct {
		vendor, model, effort, want string
	}{
		"an effort that is not low, medium or high": {"claude", "", "max", "not one of low, medium or high"},
		"a model that would be read as a flag":      {"claude", "--yolo", "", "starts with"},
		"an effort on a vendor with no setting":     {"cursor", "", "high", "cannot be honoured"},
	} {
		t.Run(name, func(t *testing.T) {
			folder := setup(t)
			e := openWith(t, folder, func(o *Options) { o.Vendor = tt.vendor })
			task := sendWith(t, e, tt.model, tt.effort)
			if task.Status.State != a2a.TaskStateFailed || task.Status.Message == nil || !strings.Contains(messageText(task.Status.Message), tt.want) {
				t.Fatalf("got %s %v, want failed mentioning %q", task.Status.State, task.Status.Message, tt.want)
			}
			if len(records(t)) != 0 {
				t.Errorf("a refused call started a session: %v", records(t))
			}
		})
	}
}

// A delegate harness's own effort on a vendor with no setting is refused too:
// it is never dropped quietly.
func TestADelegateDefaultEffortOnAVendorWithNoSettingIsRefused(t *testing.T) {
	folder := setup(t)
	e := openWith(t, folder, func(o *Options) { o.Vendor, o.DefaultEffort = "opencode", "high" })
	task := sendWith(t, e, "", "")
	if task.Status.State != a2a.TaskStateFailed {
		t.Fatalf("got %s", task.Status.State)
	}
}

// A task opens at the endpoint's level, may narrow it with ynh.auto_approve
// (the record and the task metadata say where it came from), and a wider
// request is refused before any session starts (ynh #1058, D2).
func TestTaskAutoApproveNarrowsAndNeverWidens(t *testing.T) {
	folder := setup(t)
	e, err := Open(Options{
		Name: "reviewer", Label: "github.com/x/reviewer", Parent: "local/parent", Delegate: "local/reviewer",
		Folder: folder, Supervisor: []string{os.Args[0]},
		AutoApprove: permission.Edits, AutoApproveFrom: permission.SourceEntry,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	c, ctx := client(t, e, e.Token)

	sendMeta := func(level string) (*a2a.Task, error) {
		m := a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("echo hi"))
		if level != "" {
			m.Metadata = map[string]any{MetaAutoApprove: level}
		}
		r, err := c.SendMessage(ctx, &a2a.SendMessageRequest{Message: m})
		if err != nil {
			return nil, err
		}
		task, _ := r.(*a2a.Task)
		return task, nil
	}
	seen := map[string]bool{}
	// level is the level of the record that appeared since the last call.
	level := func() (string, string) {
		for _, p := range records(t) {
			if seen[p] {
				continue
			}
			seen[p] = true
			rec, err := delegation.Load(p)
			if err != nil {
				t.Fatal(err)
			}
			return rec.AutoApprove, rec.AutoApproveFrom
		}
		t.Fatal("no new record")
		return "", ""
	}

	if _, err := sendMeta(""); err != nil {
		t.Fatal(err)
	}
	if l, from := level(); l != "edits" || from != "entry" {
		t.Errorf("no request: opened at %s (%s), want edits (entry)", l, from)
	}
	n := len(records(t))
	if _, err := sendMeta("none"); err != nil {
		t.Fatal(err)
	}
	if l, from := level(); len(records(t)) != n+1 || l != "none" || from != "call" {
		t.Errorf("narrowed: opened at %s (%s), want none (call)", l, from)
	}
	n = len(records(t))
	task, err := sendMeta("all")
	if len(records(t)) != n {
		t.Errorf("a wider request started a session")
	}
	if err == nil && (task == nil || task.Status.State != a2a.TaskStateFailed) {
		t.Errorf("a wider request must be refused, got %+v", task)
	}
}

func TestARefusedDelegateStartsNothingAndSaysWhy(t *testing.T) {
	folder := setup(t)
	e, err := Open(Options{
		Name: "reviewer", Label: "github.com/x/reviewer", Parent: "local/parent", Delegate: "local/reviewer",
		Folder: folder, Supervisor: []string{os.Args[0]}, Refusal: "cannot run on Codex with skills",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	c, ctx := client(t, e, e.Token)
	r, err := c.SendMessage(ctx, &a2a.SendMessageRequest{Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("echo hi"))})
	if err == nil {
		task, _ := r.(*a2a.Task)
		if task == nil || task.Status.State != a2a.TaskStateFailed || task.Status.Message == nil || !strings.Contains(messageText(task.Status.Message), "cannot run on Codex") {
			t.Fatalf("a refused delegation must fail saying why, got %+v", r)
		}
	} else if !strings.Contains(err.Error(), "cannot run on Codex") {
		t.Fatalf("the refusal is not in the error: %v", err)
	}
	if got := records(t); len(got) != 0 {
		t.Fatalf("a refused delegation wrote a record: %v", got)
	}
	if es, _ := os.ReadDir(folder); len(es) != 0 {
		t.Fatalf("the parent's folder was written to: %v", es)
	}
}

func TestFailureReasonBesideMessage(t *testing.T) {
	rec := &delegation.Record{Status: delegation.StatusFailed, Reason: delegation.ReasonUsageLimit, ResetsAt: "2026-12-13T20:20:00Z"}
	if got := FailureText(rec); !strings.HasPrefix(got, "reason: usage_limit, resets_at: 2026-12-13T20:20:00Z") {
		t.Errorf("FailureText = %q", got)
	}
	rec.ResetsAt = ""
	if got := ReasonText(rec); got != "reason: usage_limit" {
		t.Errorf("ReasonText without a reset time = %q", got)
	}
	if got := FailureText(&delegation.Record{Status: delegation.StatusFailed}); strings.Contains(got, "reason") {
		t.Errorf("a plain failure names no reason: %q", got)
	}
}

// A task's ynh.bead metadata reaches the delegation record on the headless
// route (delegation.Start).
func TestBeadMetadataReachesTheRecordOnTheHeadlessRoute(t *testing.T) {
	e := open(t, setup(t), "eno")
	c, ctx := client(t, e, e.Token)
	m := a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("echo ok"))
	m.SetMeta(MetaBead, "  ynw-42 ")
	if _, err := c.SendMessage(ctx, &a2a.SendMessageRequest{Message: m}); err != nil {
		t.Fatal(err)
	}
	if rec := onlyRecord(t); rec.Bead != "ynw-42" || rec.Route != delegation.RouteHeadless {
		t.Fatalf("record bead %q route %q, want ynw-42 on the headless route", rec.Bead, rec.Route)
	}
}

func TestAQuestionForAPersonIsOnTheCompletedTask(t *testing.T) {
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "ask:person:may I spend it?", false)
	if task.Status.State != a2a.TaskStateCompleted || task.Status.Message == nil {
		t.Fatalf("got %s %+v", task.Status.State, task.Status.Message)
	}
	if got := messageText(task.Status.Message); !strings.Contains(got, "need a person") || !strings.Contains(got, "may I spend it?") {
		t.Errorf("status message = %q", got)
	}
	path, err := delegation.FindHandle(task.Metadata[MetaHandle].(string))
	if err != nil {
		t.Fatal(err)
	}
	if err := Answer(path, "yes"); err == nil || !strings.Contains(err.Error(), "needs a person") {
		t.Errorf("Answer = %v", err)
	}
}

// A cancel writes the task's final status from two places at once, and either
// may win: the words about a person's question must be there both ways.
func TestACanceledTaskKeepsTheQuestionForAPerson(t *testing.T) {
	t.Setenv(delegation.StopGraceEnv, "1")
	t.Setenv("A2ASERVE_STAY", "1") // the run is still going when it is canceled
	folder := setup(t)
	e := open(t, folder, "reviewer")
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "ask:person:may I spend it?", true)
	waitState(t, c, ctx, task.ID, a2a.TaskStateWorking)
	waitRecord(t, func(r *delegation.Record) bool {
		return r.Status == delegation.StatusRunning && len(r.HumanQuestions()) > 0
	})
	canceled, err := c.CancelTask(ctx, &a2a.CancelTaskRequest{ID: task.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range []*a2a.Task{canceled, waitState(t, c, ctx, task.ID, a2a.TaskStateCanceled)} {
		if got.Status.State != a2a.TaskStateCanceled || got.Status.Message == nil ||
			!strings.Contains(messageText(got.Status.Message), "may I spend it?") {
			t.Fatalf("got %s %+v", got.Status.State, got.Status.Message)
		}
	}
}
