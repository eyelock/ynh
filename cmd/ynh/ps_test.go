package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/a2aserve"
	"github.com/eyelock/ynh/internal/clischema"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/delegation/delegationtest"
	"github.com/eyelock/ynh/internal/presence"
	"github.com/eyelock/ynh/internal/pslist"
)

func TestPsListsLiveSessionsAsJSON(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	s, err := presence.Start(presence.Record{SessionID: "s1", Harness: "local/seat", Vendor: "codex", Mode: presence.ModeOneShot, Cwd: "/w"})
	if err != nil {
		t.Fatal(err)
	}
	s.SetVendorPID(77)
	var out, errb bytes.Buffer
	if err := cmdPsTo([]string{"--json"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	var res pslist.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if len(res.Sessions) != 1 {
		t.Fatalf("got %+v", res)
	}
	e := res.Sessions[0]
	if e.Status != "live" || e.Mode != "one-shot" || e.Vendor != "codex" || e.VendorPID != 77 || e.WrapperPID != os.Getpid() || e.StartedAt.IsZero() {
		t.Errorf("entry = %+v", e)
	}
	s.End()
	out.Reset()
	_ = cmdPsTo([]string{"--format", "json"}, &out, &errb)
	if !strings.Contains(out.String(), `"sessions": []`) {
		t.Errorf("ended session should be hidden: %s", out.String())
	}
	out.Reset()
	_ = cmdPsTo([]string{"--all", "--json"}, &out, &errb)
	if !strings.Contains(out.String(), `"ended"`) {
		t.Errorf("--all should show history: %s", out.String())
	}
}

func TestPsTextAndBadFlag(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if err := cmdPsTo(nil, &out, &errb); err != nil || !strings.Contains(out.String(), "No live sessions") {
		t.Fatalf("%v %q", err, out.String())
	}
	if err := cmdPsTo([]string{"--bogus"}, &out, &errb); err == nil {
		t.Error("unknown flag should fail")
	}
}

func TestPsListsOpenQuestionsWithAgeAgainstTheOwningSession(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("YNH_TEST_SUPERVISE", "1")
	cwd, _ := os.Getwd()
	s, err := presence.Start(presence.Record{SessionID: "seat1", Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive, Cwd: cwd})
	if err != nil {
		t.Fatal(err)
	}
	defer s.End()
	rec, _, err := delegation.Start(delegation.StartOptions{Parent: "local/seat", Delegate: "local/reviewer", Task: "sleep 30", Folder: cwd, Supervisor: []string{os.Args[0]}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { delegationtest.StopAll(t) })
	path := delegation.RecordPath("local/seat", cwd, rec.Handle)
	asked := time.Now().UTC().Add(-3 * time.Minute)
	if _, err := delegation.Update(path, func(r *delegation.Record) {
		r.Questions = []delegation.Question{{ID: "q1", Text: "which branch?", AskedAt: asked}}
	}); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if err := cmdPsTo([]string{"--json"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	var res pslist.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	var seat *pslist.Session
	for i := range res.Sessions {
		if res.Sessions[i].SessionID == "seat1" {
			seat = &res.Sessions[i]
		}
	}
	if seat == nil || len(seat.OpenQuestions) != 1 {
		t.Fatalf("sessions = %+v", res.Sessions)
	}
	q := seat.OpenQuestions[0]
	if q.Delegate != "reviewer" || q.Handle != rec.Handle || q.Question != "which branch?" || q.WaitingSeconds < 179 {
		t.Errorf("question = %+v", q)
	}
	out.Reset()
	if err := cmdPsTo(nil, &out, &errb); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "reviewer asks (waiting 3m") || !strings.Contains(out.String(), "which branch?") {
		t.Errorf("text output lacks the question:\n%s", out.String())
	}
	// A question answered is no longer listed.
	if _, err := delegation.Update(path, func(r *delegation.Record) {
		a := "main"
		r.Questions[0].Answer = &a
	}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	_ = cmdPsTo([]string{"--json"}, &out, &errb)
	if strings.Contains(out.String(), "open_questions") {
		t.Errorf("an answered question is still listed: %s", out.String())
	}
}

// psWithEndpoints records a live parent session that opened the given
// endpoints, and lists with the real probe.
func psWithEndpoints(t *testing.T, eps ...*a2aserve.Endpoint) pslist.Result {
	t.Helper()
	var rec []presence.Endpoint
	for _, e := range eps {
		rec = append(rec, presence.Endpoint{Name: e.Opts.Name, Delegate: e.Opts.Delegate, Card: e.CardURL})
	}
	s, err := presence.Start(presence.Record{SessionID: "parent1", Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive, Cwd: "/w", Endpoints: rec})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.End)
	res, err := pslist.List(false)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestPsShowsADelegateThatHasOnlyAnEndpoint(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	ep, err := a2aserve.Open(a2aserve.Options{Name: "reviewer", Label: "reviewer", Delegate: "local/reviewer"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ep.Close() }()
	res := psWithEndpoints(t, ep)
	var got *pslist.Session
	for i := range res.Sessions {
		if res.Sessions[i].Source == "endpoint" {
			got = &res.Sessions[i]
		}
	}
	if got == nil {
		t.Fatalf("no endpoint-only delegate in %+v", res.Sessions)
	}
	if got.Harness != "reviewer" || got.Mode != presence.ModeDelegate || got.Status != pslist.StatusIdle ||
		got.OwnerSession != "parent1" || got.Endpoint != ep.CardURL || got.Address != "a2a:"+ep.CardURL {
		t.Errorf("entry = %+v", got)
	}
	var out, errb bytes.Buffer
	if err := cmdPsTo([]string{"--json"}, &out, &errb); err != nil || !strings.Contains(out.String(), `"source": "endpoint"`) {
		t.Errorf("json lacks the endpoint delegate: %v %s", err, out.String())
	}
	// The output, with the new endpoints and source fields, validates against
	// its own published schema.
	schema, err := clischema.Get("ps")
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(doc); err != nil {
		t.Errorf("ps --json does not validate against ps.schema.json: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := cmdPsTo(nil, &out, &errb); err != nil || !strings.Contains(out.String(), "a2a:"+ep.CardURL) {
		t.Errorf("text lacks the endpoint delegate: %v %s", err, out.String())
	}
}

func TestPsMarksARecordWhoseEndpointStoppedAnswering(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	ep, err := a2aserve.Open(a2aserve.Options{Name: "reviewer", Label: "reviewer", Delegate: "local/reviewer"})
	if err != nil {
		t.Fatal(err)
	}
	// The delegate's own live record, owned by the parent.
	d, err := presence.Start(presence.Record{SessionID: "del1", Harness: "reviewer", Vendor: "claude", Mode: presence.ModeDelegate, OwnerSession: "parent1", Cwd: "/w"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.End()
	status := func(res pslist.Result) (string, string, int) {
		n := 0
		var st, card string
		for _, s := range res.Sessions {
			if s.Harness == "reviewer" {
				n++
				st, card = s.Status, s.Endpoint
			}
		}
		return st, card, n
	}
	res := psWithEndpoints(t, ep)
	if st, card, n := status(res); st != presence.StatusLive || card != ep.CardURL || n != 1 {
		t.Fatalf("answering: status %q card %q n %d", st, card, n)
	}
	// The endpoint stops answering; the record is still there.
	if err := ep.Close(); err != nil {
		t.Fatal(err)
	}
	res, err = pslist.List(false)
	if err != nil {
		t.Fatal(err)
	}
	if st, _, n := status(res); st != pslist.StatusUnreachable || n != 1 {
		t.Errorf("stopped: status %q n %d, want unreachable and no extra entry", st, n)
	}
}

func TestPsBoundsAnEndpointThatNeverAnswers(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	hang := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hang }))
	defer srv.Close()
	defer close(hang)
	s, err := presence.Start(presence.Record{SessionID: "parent1", Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive, Cwd: "/w",
		Endpoints: []presence.Endpoint{{Name: "reviewer", Card: srv.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.End()
	start := time.Now()
	res, err := pslist.List(false)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > a2aserve.ProbeTimeout+time.Second {
		t.Errorf("ps waited %v on a dead endpoint", d)
	}
	if len(res.Sessions) != 1 {
		t.Errorf("a silent endpoint must add nothing: %+v", res.Sessions)
	}
}

func TestPsShowsBeadAndParentOfADelegate(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	own, err := presence.Start(presence.Record{SessionID: "own1", Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive, Cwd: "/w"})
	if err != nil {
		t.Fatal(err)
	}
	defer own.End()
	d, err := presence.Start(presence.Record{SessionID: "del1", Harness: "builder", Vendor: "claude", Mode: presence.ModeDelegate, Cwd: "/w", OwnerSession: "own1", Bead: "ynw-1", Log: "/x.log"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.End()
	var out, errb bytes.Buffer
	if err := cmdPsTo([]string{"--json"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	var res pslist.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	for _, s := range res.Sessions {
		switch s.SessionID {
		case "del1":
			if s.Bead != "ynw-1" || s.Parent != "ynh:own1" {
				t.Errorf("delegate = bead %q parent %q", s.Bead, s.Parent)
			}
		case "own1":
			if s.Bead != "" || s.Parent != "" {
				t.Errorf("owner = bead %q parent %q, want none", s.Bead, s.Parent)
			}
		}
	}
	out.Reset()
	if err := cmdPsTo(nil, &out, &errb); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "BEAD") || !strings.Contains(out.String(), "PARENT") || !strings.Contains(out.String(), "ynw-1") || !strings.Contains(out.String(), "ynh:own1") {
		t.Errorf("text listing lacks bead and parent:\n%s", out.String())
	}
}

// A delegate's presence record carries the bead and output log of the
// delegation record it runs under, which ynh logs depends on.
func TestDelegatePresenceCarriesTheRecordsBeadAndLog(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	rec := filepath.Join(t.TempDir(), "dlg-1.json")
	body := `{"handle":"dlg-1","parent":"local/p","delegate":"local/dlg","folder":"/f","bead":"ynw-42","log":"/x/dlg-1.log"}`
	if err := os.WriteFile(rec, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(delegationRecordEnv, rec)
	end := startPresence("del9", "claude", "local--dlg", false, true, false, "", nil)
	defer end()
	es, err := presence.List(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if e.SessionID == "del9" {
			if e.Bead != "ynw-42" || e.Log != "/x/dlg-1.log" {
				t.Fatalf("presence bead %q log %q, want ynw-42 and /x/dlg-1.log", e.Bead, e.Log)
			}
			return
		}
	}
	t.Fatal("delegate presence record not found")
}
