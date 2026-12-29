package delegation

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/permission"
)

// The tests start real sessions. The session process is this test binary run
// in a helper mode, and the "ynh run" it supervises is `sh -c <task>`, so a
// task is a shell script.
func TestMain(m *testing.M) {
	switch os.Getenv("DELEGATION_HELPER") {
	case "supervise":
		if os.Getenv("DELEGATION_NO_START_TIME") != "" {
			procStartFunc = func(int) string { return "" }
		}
		err := Supervise(os.Args[len(os.Args)-1], func(r *Record) *exec.Cmd {
			return exec.Command("sh", "-c", r.Task)
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	case "start":
		// A starting process that exits as soon as the session is launched.
		// The session it starts inherits this environment, so it must run in
		// the supervise mode, not this one.
		_ = os.Setenv("DELEGATION_HELPER", "supervise")
		_, path, err := Start(StartOptions{
			Parent: "local/parent", Delegate: "local/delegate",
			Task: os.Getenv("DELEGATION_TASK"), Folder: os.Getenv("DELEGATION_FOLDER"),
			Supervisor: []string{os.Args[0]},
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(path)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func setup(t *testing.T) string {
	t.Helper()
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("DELEGATION_HELPER", "supervise")
	return t.TempDir()
}

func start(t *testing.T, folder, task string) (*Record, string) {
	t.Helper()
	rec, path, err := Start(StartOptions{
		Parent: "local/parent", Delegate: "local/delegate", Task: task, Folder: folder,
		Supervisor: []string{os.Args[0]},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The supervisor is a process of its own and keeps writing the record
	// directory (the final status, the log) after the run is stopped. The
	// directory is a t.TempDir, so wait for the supervisor to be gone before
	// the test ends, or the removal races its last write ("directory not empty").
	pid, pidStart := rec.Pid, rec.PidStart
	t.Cleanup(func() { settle(path, pid, pidStart) })
	return rec, path
}

// settle stops whatever run the record at path still has and waits, bounded,
// for the supervisor process Start launched (pid, whatever the test has since
// written into the record) to exit.
func settle(path string, pid int, pidStart string) {
	_, _ = Cancel(path)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if st := procState(pid, pidStart); st == procGone || st == procOther {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitFor(t *testing.T, path string, ok func(*Record) bool) *Record {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		r, err := Load(path)
		if err == nil && ok(r) {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting on %s; last record: %+v (err %v)", path, r, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func statuses(r *Record) []Status {
	var out []Status
	for _, c := range r.History {
		out = append(out, c.Status)
	}
	return out
}

func assertHistory(t *testing.T, r *Record, want ...Status) {
	t.Helper()
	got := statuses(r)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("history = %v, want %v", got, want)
	}
	for i, c := range r.History {
		if c.At.IsZero() {
			t.Errorf("change %d (%s) has no timestamp", i, c.Status)
		}
		if i > 0 && c.At.Before(r.History[i-1].At) {
			t.Errorf("change %d (%s) is dated before the one before it", i, c.Status)
		}
	}
}

func TestRecordMovesStartedRunningSucceeded(t *testing.T) {
	folder := setup(t)
	rec, path := start(t, folder, "echo hello; echo oops >&2; exit 0")
	if rec.Status != StatusStarted {
		t.Fatalf("a fresh record is %s, want started", rec.Status)
	}
	r := waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
	assertHistory(t, r, StatusStarted, StatusRunning, StatusSucceeded)
	if r.ExitCode == nil || *r.ExitCode != 0 {
		t.Fatalf("exit code = %v, want 0", r.ExitCode)
	}
	if r.Result != "hello\n" {
		t.Errorf("result = %q, want the delegate's stdout alone", r.Result)
	}
	log, err := os.ReadFile(r.Log)
	if err != nil || !strings.Contains(string(log), "hello") || !strings.Contains(string(log), "oops") {
		t.Errorf("log = %q, %v; want stdout and stderr both", log, err)
	}
	if r.Folder != folder || r.Parent != "local/parent" || r.Delegate != "local/delegate" || r.Task == "" {
		t.Errorf("record lost its inputs: %+v", r)
	}
	if want := RecordPath("local/parent", folder, r.Handle); want != path {
		t.Errorf("record at %s, want %s", path, want)
	}
}

func TestExitCodePassedThroughExactly(t *testing.T) {
	folder := setup(t)
	for _, code := range []int{1, 7, 42, 255} {
		_, path := start(t, folder, fmt.Sprintf("exit %d", code))
		r := waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
		assertHistory(t, r, StatusStarted, StatusRunning, StatusFailed)
		if r.ExitCode == nil || *r.ExitCode != code {
			t.Errorf("exit %d recorded as %v", code, r.ExitCode)
		}
	}
}

func TestSessionOutlivesTheStartingProcess(t *testing.T) {
	folder := setup(t)
	marker := folder + "/done"
	// The delegate works until the test lets it go, not for a fixed time: a
	// fixed sleep is a race against how long the starter takes to exit and the
	// test to look, which a loaded CI runner can lose (ynw-1lqb8).
	gate := folder + "/go"
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "DELEGATION_HELPER=start", "DELEGATION_FOLDER="+folder,
		"DELEGATION_TASK=n=0; while [ ! -e "+gate+" ] && [ $n -lt 1500 ]; do sleep 0.02; n=$((n+1)); done; echo finished > "+marker+"; exit 3")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("starter: %v", err)
	}
	// The starter has exited. The session was not stopped with it.
	path := strings.TrimSpace(string(out))
	// However the test ends, the delegate cannot be left running: its wait is
	// bounded (about 30s), and on the way out the gate is opened and its
	// process group killed, as the other tests here do.
	t.Cleanup(func() {
		_ = os.WriteFile(gate, nil, 0o644)
		if r, err := Load(path); err == nil && r.Pgid > 1 {
			_ = syscall.Kill(-r.Pgid, syscall.SIGKILL)
		}
	})
	r, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status.Final() {
		t.Fatalf("delegate already %s when the starter exited; the test proves nothing (record: %+v)", r.Status, r)
	}
	// Let the delegate finish now that the starter is gone.
	if err := os.WriteFile(gate, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r = waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
	assertHistory(t, r, StatusStarted, StatusRunning, StatusFailed)
	if r.ExitCode == nil || *r.ExitCode != 3 {
		t.Errorf("exit code = %v, want 3", r.ExitCode)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("the delegate did not finish its work after the starter exited: %v", err)
	}
}

func TestCancelStopsTheProcessGroup(t *testing.T) {
	folder := setup(t)
	// The shell starts a grandchild, as a vendor CLI would.
	_, path := start(t, folder, "sleep 60 & wait")
	r := waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning && r.Pgid > 1 })
	pgid := r.Pgid

	if _, err := Cancel(path); err != nil {
		t.Fatal(err)
	}
	r = waitFor(t, path, func(r *Record) bool { return r.Status == StatusCancelled && (r.ExitCode != nil || r.Error != "") })
	assertHistory(t, r, StatusStarted, StatusRunning, StatusCancelled)
	deadline := time.Now().Add(10 * time.Second)
	for groupAlive(pgid) {
		if time.Now().After(deadline) {
			t.Fatalf("process group %d still alive after cancel", pgid)
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Cancelling a final delegation changes nothing.
	again, err := Cancel(path)
	if err != nil {
		t.Fatal(err)
	}
	assertHistory(t, again, StatusStarted, StatusRunning, StatusCancelled)
}

func TestCancelKillsWhatIgnoresTerm(t *testing.T) {
	folder := setup(t)
	old := termGrace
	termGrace = 200 * time.Millisecond
	t.Cleanup(func() { termGrace = old })
	_, path := start(t, folder, "trap '' TERM; while :; do sleep 1; done")
	r := waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning && r.Pgid > 1 })
	if _, err := Cancel(path); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for groupAlive(r.Pgid) {
		if time.Now().After(deadline) {
			t.Fatal("a delegate that ignores SIGTERM survived cancel")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestCancelBeforeTheRunBegins(t *testing.T) {
	folder := setup(t)
	path := RecordPath("local/parent", folder, "dlg-early")
	rec := &Record{Handle: "dlg-early", Parent: "local/parent", Delegate: "local/delegate", Folder: folder,
		Task: "touch " + folder + "/ran", Log: folder + "/early.log"}
	if err := create(path, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := Cancel(path); err != nil {
		t.Fatal(err)
	}
	ran := false
	err := Supervise(path, func(r *Record) *exec.Cmd { ran = true; return exec.Command("true") })
	if err != nil || ran {
		t.Fatalf("a delegation cancelled before it began ran anyway (ran=%v, err=%v)", ran, err)
	}
	r, _ := Load(path)
	assertHistory(t, r, StatusStarted, StatusCancelled)
}

// A cancel that lands after the supervisor has checked the record but before it
// has started the run (here, while the launcher builds the command) is acted on
// once the run has started: the supervisor stops it. It must reap the run
// while it does, or the exited run stays a zombie that still looks alive to the
// group check, and the supervisor sits out the whole termination grace.
func TestCancelDuringLaunchStopsTheRunAtOnce(t *testing.T) {
	folder := setup(t)
	old := termGrace
	termGrace = 10 * time.Second
	t.Cleanup(func() { termGrace = old })
	path := RecordPath("local/parent", folder, "dlg-midlaunch")
	rec := &Record{Handle: "dlg-midlaunch", Parent: "local/parent", Delegate: "local/delegate", Folder: folder,
		Task: "sleep 30", Log: folder + "/midlaunch.log"}
	if err := create(path, rec); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	err := Supervise(path, func(r *Record) *exec.Cmd {
		if _, err := Cancel(path); err != nil {
			t.Error(err)
		}
		// No shell: dash blocks signals while it forks, so a SIGTERM this early
		// can miss the child it is about to start, which then lives out the grace.
		return exec.Command("sleep", "30")
	})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(started); d > 5*time.Second {
		t.Errorf("the supervisor took %v to finish after a cancel during launch; it waited out the termination grace", d)
	}
	r, _ := Load(path)
	if r.Status != StatusCancelled {
		t.Errorf("status = %s, want cancelled", r.Status)
	}
}

func TestTwoDelegationsOfOneDelegateAtOnce(t *testing.T) {
	folder := setup(t)
	_, pa := start(t, folder, "sleep 0.3; echo alpha; exit 4")
	_, pb := start(t, folder, "sleep 0.3; echo beta; exit 5")
	if pa == pb {
		t.Fatal("two delegations share one record")
	}
	a := waitFor(t, pa, func(r *Record) bool { return r.Status.Final() })
	b := waitFor(t, pb, func(r *Record) bool { return r.Status.Final() })
	if a.Handle == b.Handle || a.Log == b.Log {
		t.Errorf("handles %s/%s or logs %s/%s collide", a.Handle, b.Handle, a.Log, b.Log)
	}
	if a.Result != "alpha\n" || *a.ExitCode != 4 || b.Result != "beta\n" || *b.ExitCode != 5 {
		t.Errorf("records crossed: a=%q/%v b=%q/%v", a.Result, a.ExitCode, b.Result, b.ExitCode)
	}
}

func TestRunEndedBySignalHasNoExitCode(t *testing.T) {
	folder := setup(t)
	_, path := start(t, folder, "kill -9 $$")
	r := waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
	if r.Status != StatusFailed || r.ExitCode != nil || r.Error == "" {
		t.Errorf("a run ended by a signal: status %s, exit %v, error %q", r.Status, r.ExitCode, r.Error)
	}
}

func TestStartRefusesAnEntryWithProfileAndFocus(t *testing.T) {
	setup(t)
	_, _, err := Start(StartOptions{Parent: "p", Delegate: "d", Task: "t", Folder: ".", Profile: "a", Focus: "b", Supervisor: []string{"true"}})
	if err == nil {
		t.Fatal("want an error")
	}
}

func TestStartFailureIsRecorded(t *testing.T) {
	folder := setup(t)
	_, path, err := Start(StartOptions{Parent: "p", Delegate: "d", Task: "t", Folder: folder, Supervisor: []string{folder + "/no-such-binary"}})
	if err == nil {
		t.Fatal("want an error")
	}
	r, lerr := Load(path)
	if lerr != nil || r.Status != StatusFailed || r.Error == "" {
		t.Errorf("record = %+v, %v; want failed with the reason", r, lerr)
	}
}

func TestUpdateKeepsConcurrentChanges(t *testing.T) {
	folder := setup(t)
	path := RecordPath("p", folder, "h")
	if err := create(path, &Record{Handle: "h", Parent: "p", Folder: folder}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 20)
	for i := 0; i < 20; i++ {
		go func() {
			_, err := Update(path, func(r *Record) {
				r.Questions = append(r.Questions, Question{ID: fmt.Sprint(len(r.Questions)), Text: "q"})
			})
			done <- err
		}()
	}
	for i := 0; i < 20; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	r, _ := Load(path)
	if len(r.Questions) != 20 {
		t.Errorf("%d questions kept of 20: updates overwrote one another", len(r.Questions))
	}
}

// killSupervisor kills the running record's session process outright and waits for it to go.
func killSupervisor(t *testing.T, path string) *Record {
	t.Helper()
	rec := waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning })
	if err := syscall.Kill(rec.Pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for procState(rec.Pid, rec.PidStart) == procSame && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	return rec
}

func TestReconcileFailsARecordWhoseSupervisorWasKilled(t *testing.T) {
	folder := setup(t)
	_, path := start(t, folder, "sleep 30")
	rec := killSupervisor(t, path)
	defer func() { _ = syscall.Kill(-rec.Pgid, syscall.SIGKILL) }()

	got, err := Reconcile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusFailed || !strings.Contains(got.Error, "ended without recording") {
		t.Fatalf("want failed with an error saying the session ended, got %s %q", got.Status, got.Error)
	}
	// The orphaned run was still ours, so it was stopped.
	deadline := time.Now().Add(5 * time.Second)
	for groupAlive(rec.Pgid) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if groupAlive(rec.Pgid) {
		t.Fatal("the orphaned run was left going")
	}
}

func TestReconcileLeavesALiveSessionAlone(t *testing.T) {
	folder := setup(t)
	_, path := start(t, folder, "sleep 30")
	waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning })
	got, err := Reconcile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusRunning {
		t.Fatalf("want running, got %s", got.Status)
	}
	if _, err := Cancel(path); err != nil {
		t.Fatal(err)
	}
}

func TestCancelDoesNotSignalAGroupThatIsNotTheRecordedRun(t *testing.T) {
	folder := setup(t)
	// A bystander in a process group of its own, standing in for an unrelated
	// process that got the recorded group id.
	by := exec.Command("sleep", "30")
	by.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := by.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = by.Process.Kill(); _ = by.Wait() }()
	// Start times are read to the second, so the run must start in a later one.
	time.Sleep(1100 * time.Millisecond)

	_, path := start(t, folder, "sleep 30")
	rec := killSupervisor(t, path)
	defer func() { _ = syscall.Kill(-rec.Pgid, syscall.SIGKILL) }()
	// The record's group id now names the bystander, whose start differs from
	// the one recorded.
	if _, err := Update(path, func(r *Record) { r.Pgid = by.Process.Pid }); err != nil {
		t.Fatal(err)
	}
	got, err := Cancel(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusCancelled {
		t.Fatalf("want cancelled, got %s", got.Status)
	}
	time.Sleep(200 * time.Millisecond)
	if !groupAlive(by.Process.Pid) {
		t.Fatal("cancel signalled a group that was not the recorded run")
	}
}

func TestFindHandleTakesAHandleNotAPath(t *testing.T) {
	folder := setup(t)
	rec, path := start(t, folder, "true")
	// Let the session finish before the temp dir goes, or it writes into a
	// folder being removed.
	waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
	got, err := FindHandle(rec.Handle)
	if err != nil || got != path {
		t.Fatalf("FindHandle = %q, %v; want %q", got, err, path)
	}
	for _, bad := range []string{path, "../../etc/passwd", "dlg-../x", "dlg-0000000000000000", ""} {
		if _, err := FindHandle(bad); err == nil {
			t.Errorf("FindHandle(%q) succeeded", bad)
		}
	}
}

func TestParseStatStartCountsFromTheLastParenthesis(t *testing.T) {
	// Field 2 is the command name, which may hold spaces and parentheses.
	line := "123 (a b) c) S 1 123 123 0 -1 4194560 100 0 0 0 1 2 0 0 20 0 1 0 98765 1000 50 18446744073709551615"
	if got := parseStatStart(line); got != "proc:98765" {
		t.Fatalf("got %q", got)
	}
	for _, bad := range []string{"", "no parens", "1 (x) S 1 2"} {
		if got := parseStatStart(bad); got != "" {
			t.Errorf("parseStatStart(%q) = %q, want empty", bad, got)
		}
	}
}

func TestProcStartIsReadableHere(t *testing.T) {
	if procStart(os.Getpid()) == "" {
		t.Skip("this platform will not say when a process started")
	}
	if procState(os.Getpid(), procStart(os.Getpid())) != procSame {
		t.Fatal("this process is not the same as itself")
	}
}

// Where the start time cannot be read at all, a live delegation must not read
// as dead; and since nothing can then be verified, cancel marks it cancelled,
// says why, and signals nothing.
func TestStartTimeUnreadableIsNotADeadSupervisorAndCancelSignalsNothing(t *testing.T) {
	folder := setup(t)
	t.Setenv("DELEGATION_NO_START_TIME", "1") // the session process in this mode too
	old := procStartFunc
	procStartFunc = func(int) string { return "" }
	defer func() { procStartFunc = old }()

	_, path := start(t, folder, "sleep 30")
	rec := waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning })
	defer func() {
		// Stop the run, then let the session finish writing before the temp dir goes.
		_ = syscall.Kill(-rec.Pgid, syscall.SIGKILL)
		for i := 0; i < 250 && procState(rec.Pid, "") != procGone; i++ {
			time.Sleep(20 * time.Millisecond)
		}
	}()
	if rec.PidStart != "" || rec.PgidStart != "" {
		t.Fatalf("want no start tokens, got %q %q", rec.PidStart, rec.PgidStart)
	}
	got, err := Reconcile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusRunning {
		t.Fatalf("a live supervisor was read as dead: %s %q", got.Status, got.Error)
	}
	got, err = Cancel(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusCancelled || !strings.Contains(got.Error, "not signalled") {
		t.Fatalf("want cancelled with the reason, got %s %q", got.Status, got.Error)
	}
	time.Sleep(300 * time.Millisecond)
	if !groupAlive(rec.Pgid) {
		t.Fatal("cancel signalled a run it could not verify")
	}
}

// Both start tokens missing and both ids now held by unrelated processes: a
// Reconcile then Cancel must signal neither.
func TestNoTokensAndReusedIdsSignalsNothing(t *testing.T) {
	folder := setup(t)
	mk := func() *exec.Cmd {
		c := exec.Command("sleep", "30")
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
		return c
	}
	sup, run := mk(), mk()
	_, path := start(t, folder, "true")
	waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
	// Rewrite it as a live record whose ids now belong to the bystanders.
	if _, err := Update(path, func(r *Record) {
		r.Status = StatusRunning
		r.Pid, r.PidStart = sup.Process.Pid, ""
		r.Pgid, r.PgidStart = run.Process.Pid, ""
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Reconcile(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(path, func(r *Record) { r.Status = StatusRunning }); err != nil {
		t.Fatal(err)
	}
	if _, err := Cancel(path); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	for name, c := range map[string]*exec.Cmd{"supervisor": sup, "run": run} {
		if !groupAlive(c.Process.Pid) {
			t.Errorf("the unrelated %s process group was signalled", name)
		}
	}
}

// With a start token recorded but a different one now at the pid, nothing is
// signalled either.
func TestMismatchedTokensSignalNothing(t *testing.T) {
	folder := setup(t)
	by := exec.Command("sleep", "30")
	by.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := by.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = by.Process.Kill(); _ = by.Wait() }()
	_, path := start(t, folder, "true")
	waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
	if _, err := Update(path, func(r *Record) {
		r.Status = StatusRunning
		r.Pid, r.PidStart = by.Process.Pid, "proc:1"
		r.Pgid, r.PgidStart = by.Process.Pid, "proc:1"
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Cancel(path); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if !groupAlive(by.Process.Pid) {
		t.Fatal("a mismatched start time was signalled")
	}
}

func TestStartTimeUnreadableStillSettlesAKilledSupervisor(t *testing.T) {
	folder := setup(t)
	t.Setenv("DELEGATION_NO_START_TIME", "1") // the session process in this mode too
	old := procStartFunc
	procStartFunc = func(int) string { return "" }
	defer func() { procStartFunc = old }()

	_, path := start(t, folder, "sleep 30")
	rec := waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning })
	defer func() { _ = syscall.Kill(-rec.Pgid, syscall.SIGKILL) }()
	_ = syscall.Kill(rec.Pid, syscall.SIGKILL)
	deadline := time.Now().Add(5 * time.Second)
	for procState(rec.Pid, "") != procGone && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	got, err := Reconcile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusFailed {
		t.Fatalf("want failed, got %s", got.Status)
	}
}

func TestAutoApproveInteractiveIsAPermissionSource(t *testing.T) {
	if AutoApproveInteractive != string(permission.SourceInteractive) {
		t.Errorf("%q is not permission.SourceInteractive", AutoApproveInteractive)
	}
}

func TestUsageLimitFailure(t *testing.T) {
	folder := setup(t)
	t.Setenv("TZ", "UTC")
	startWith := func(task string) *Record {
		rec, path, err := Start(StartOptions{
			Parent: "local/parent", Delegate: "local/delegate", Task: task, Folder: folder,
			Vendor: "claude", Supervisor: []string{os.Args[0]},
		})
		if err != nil {
			t.Fatal(err)
		}
		pid, pidStart := rec.Pid, rec.PidStart
		t.Cleanup(func() { settle(path, pid, pidStart) })
		return waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
	}

	r := startWith(`echo "You've hit your 5-hour limit · resets 8:20pm (Europe/London)"; exit 1`)
	if r.Status != StatusFailed || r.Reason != ReasonUsageLimit || r.ResetsAt == "" {
		t.Fatalf("usage limit on stdout: %+v", r)
	}
	if _, err := time.Parse(time.RFC3339, r.ResetsAt); err != nil {
		t.Errorf("resets_at %q is not RFC 3339: %v", r.ResetsAt, err)
	}

	// A real delegate's ynh run writes a dozen startup lines to stderr after
	// Claude's limit line on stdout; neither stream may hide the other's.
	preamble := `for i in 1 2 3 4 5 6 7 8 9 10 11 12 13; do echo "workspace: granted $i" >&2; done; `
	r = startWith(`echo "You've hit your 5-hour limit · resets 8:20pm (Europe/London)"; ` + preamble + `exit 1`)
	if r.Reason != ReasonUsageLimit || r.ResetsAt == "" {
		t.Errorf("limit on stdout behind a stderr preamble: %+v", r)
	}
	r = startWith(`for i in 1 2 3 4 5 6 7 8 9 10; do echo "output $i"; done; echo "You've hit your Opus limit" >&2; exit 1`)
	if r.Reason != ReasonUsageLimit {
		t.Errorf("limit on stderr behind stdout output: %+v", r)
	}

	r = startWith(`echo "You've hit your Opus limit" >&2; exit 1`)
	if r.Reason != ReasonUsageLimit || r.ResetsAt != "" {
		t.Errorf("usage limit on stderr, no time: reason %q resets_at %q", r.Reason, r.ResetsAt)
	}

	r = startWith(`echo "boom"; exit 1`)
	if r.Status != StatusFailed || r.Reason != "" || r.ResetsAt != "" {
		t.Errorf("a plain failure has no reason: %+v", r)
	}
}

// A delegate that reads the stop request and ends itself within the grace
// period is recorded as finished on request, with its own exit and output.
func TestStopFinishedOnRequest(t *testing.T) {
	folder := setup(t)
	_, path := start(t, folder, `while ! grep -rq stop_requested_[a]t "$YNH_HOME/delegations"; do sleep 0.1; done; echo where-I-got-to`)
	waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning && r.Pgid > 1 })
	got, err := Stop(context.Background(), path, 20*time.Second, -1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusSucceeded || got.StopOutcome != StopFinished {
		t.Fatalf("want succeeded and %s, got %s / %q", StopFinished, got.Status, got.StopOutcome)
	}
	if !strings.Contains(got.Result, "where-I-got-to") {
		t.Fatalf("the delegate's own hand-back is the result, got %q", got.Result)
	}
}

// A delegate that ignores the stop request is killed once the grace period is
// over, and the record says so.
func TestStopKilledAfterGrace(t *testing.T) {
	folder := setup(t)
	old := termGrace
	termGrace = 200 * time.Millisecond
	t.Cleanup(func() { termGrace = old })
	_, path := start(t, folder, "trap '' TERM; while :; do sleep 1; done")
	r := waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning && r.Pgid > 1 })
	began := time.Now()
	got, err := Stop(context.Background(), path, 700*time.Millisecond, -1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusCancelled || got.StopOutcome != StopKilled {
		t.Fatalf("want cancelled and %s, got %s / %q", StopKilled, got.Status, got.StopOutcome)
	}
	if time.Since(began) < 600*time.Millisecond {
		t.Fatalf("killed before the grace period was over: %v", time.Since(began))
	}
	deadline := time.Now().Add(10 * time.Second)
	for groupAlive(r.Pgid) {
		if time.Now().After(deadline) {
			t.Fatal("the delegate survived the kill")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A hold shorter than the grace period returns with the delegate still
// running; the next read of the record after the deadline kills it.
func TestStopDeadlineEnforcedOnReconcile(t *testing.T) {
	folder := setup(t)
	old := termGrace
	termGrace = 200 * time.Millisecond
	t.Cleanup(func() { termGrace = old })
	_, path := start(t, folder, "trap '' TERM; while :; do sleep 1; done")
	waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning && r.Pgid > 1 })
	got, err := Stop(context.Background(), path, 600*time.Millisecond, 0)
	if err != nil || got.Status.Final() || !StopRequested(got) {
		t.Fatalf("want still running with a stop request, got %v / %v", got.Status, err)
	}
	time.Sleep(800 * time.Millisecond)
	got, err = Reconcile(path)
	if err != nil || got.StopOutcome != StopKilled {
		t.Fatalf("want killed_after_grace, got %q / %v", got.StopOutcome, err)
	}
}

// The deadline holds with nobody reading and no parent MCP server: Stop is
// called once with no hold and never again, and the supervisor alone kills the
// delegate that ignores the stop request. Load, which settles nothing, is the
// only read.
func TestStopDeadlineEnforcedBySupervisorAlone(t *testing.T) {
	folder := setup(t)
	old := termGrace
	termGrace = 200 * time.Millisecond
	t.Cleanup(func() { termGrace = old })
	_, path := start(t, folder, "trap '' TERM; while :; do sleep 1; done")
	r := waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning && r.Pgid > 1 })
	got, err := Stop(context.Background(), path, time.Second, 0)
	if err != nil || got.Status.Final() || !StopRequested(got) {
		t.Fatalf("want still running with a stop request, got %v / %v", got.Status, err)
	}
	done := waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
	if done.Status != StatusCancelled || done.StopOutcome != StopKilled {
		t.Fatalf("want cancelled and %s, got %s / %q", StopKilled, done.Status, done.StopOutcome)
	}
	if time.Now().Before(got.StopGraceUntil.Add(-50 * time.Millisecond)) {
		t.Fatal("killed before the deadline")
	}
	deadline := time.Now().Add(10 * time.Second)
	for groupAlive(r.Pgid) {
		if time.Now().After(deadline) {
			t.Fatal("the delegate survived the kill")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestRecordKeepsTheBeadTheCallNamed(t *testing.T) {
	folder := setup(t)
	rec, path, err := Start(StartOptions{
		Parent: "local/parent", Delegate: "local/delegate", Task: "exit 0", Bead: "ynw-1", Folder: folder,
		Supervisor: []string{os.Args[0]},
	})
	if err != nil {
		t.Fatal(err)
	}
	pid, pidStart := rec.Pid, rec.PidStart
	t.Cleanup(func() { settle(path, pid, pidStart) })
	r := waitFor(t, path, func(r *Record) bool { return r.Status.Final() })
	if r.Bead != "ynw-1" {
		t.Errorf("bead = %q, want ynw-1", r.Bead)
	}
}

// A supervisor whose folder is removed under it stops the run and ends, rather
// than living on for ever (ynh #1257).
func TestSupervisorEndsWhenItsFolderIsGone(t *testing.T) {
	logs := setup(t)
	work := t.TempDir()
	old := graceCheckEvery
	graceCheckEvery = 50 * time.Millisecond
	t.Cleanup(func() { graceCheckEvery = old })
	path := RecordPath("local/parent", work, "dlg-gone")
	rec := &Record{Handle: "dlg-gone", Parent: "local/parent", Delegate: "local/delegate", Folder: work,
		Task: "sleep 60", Log: logs + "/gone.log"}
	if err := create(path, rec); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- Supervise(path, func(r *Record) *exec.Cmd { return exec.Command("sh", "-c", r.Task) })
	}()
	waitFor(t, path, func(r *Record) bool { return r.Status == StatusRunning })
	if err := os.RemoveAll(work); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the supervisor outlived its folder")
	}
	if r, _ := Load(path); r.Status != StatusCancelled {
		t.Errorf("status = %s, want cancelled", r.Status)
	} else if r.Error != FolderGoneMsg {
		t.Errorf("error = %q, want %q", r.Error, FolderGoneMsg)
	}
}

// A folder removed after a cancel, while the run is still being stopped, does
// not replace the cancel's error with the removed folder's (ynh #1438).
func TestCancelKeepsItsErrorWhenTheFolderGoes(t *testing.T) {
	const note = "cancelled, but the run was not signalled"
	for _, tc := range []struct {
		name   string
		cancel func(path string)
		want   func(errText string) bool
	}{
		{"a cancel with an error", func(path string) {
			_, _ = Update(path, func(r *Record) { r.Status, r.Error = StatusCancelled, note })
		}, func(e string) bool { return e == note }},
		{"a plain cancel", func(path string) {
			_, _ = Cancel(path)
		}, func(e string) bool { return strings.HasPrefix(e, "ynh run ended by a signal") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := setup(t)
			work := t.TempDir()
			old := graceCheckEvery
			graceCheckEvery = 50 * time.Millisecond
			t.Cleanup(func() { graceCheckEvery = old })
			path := RecordPath("local/parent", work, "dlg-cancel-gone")
			// It ignores SIGTERM, so it is still there when the folder goes.
			rec := &Record{Handle: "dlg-cancel-gone", Parent: "local/parent", Delegate: "local/delegate", Folder: work,
				Task: "trap '' TERM; echo ready; while :; do sleep 1; done", Log: logs + "/cancel-gone.log"}
			if err := create(path, rec); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				done <- Supervise(path, func(r *Record) *exec.Cmd { return exec.Command("sh", "-c", r.Task) })
			}()
			waitFor(t, path, func(r *Record) bool {
				out, _ := os.ReadFile(r.Log)
				return r.Status == StatusRunning && strings.Contains(string(out), "ready")
			})
			cancelled := make(chan struct{})
			go func() { tc.cancel(path); close(cancelled) }()
			waitFor(t, path, func(r *Record) bool { return r.Status == StatusCancelled })
			if err := os.RemoveAll(work); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(20 * time.Second):
				t.Fatal("the supervisor outlived its folder")
			}
			<-cancelled
			r, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if r.Status != StatusCancelled || !tc.want(r.Error) {
				t.Errorf("status = %s, error = %q", r.Status, r.Error)
			}
		})
	}
}
