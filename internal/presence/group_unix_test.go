//go:build !windows

package presence

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// StopGroup ends the wrapper and a background child that keeps the wrapper's
// output pipe open, which Stop (the vendor process only) would leave running.
func TestStopGroupEndsABackgroundChildAndTheWrapper(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	pidFile := t.TempDir() + "/child.pid"
	// The wrapper leads its own group, as a delegate's run does; its "vendor"
	// leaves a background child that ignores TERM and holds stdout.
	wrapper := exec.Command("sh", "-c", `(trap "" TERM; sleep 60 & echo $! > `+pidFile+`; wait) & wait`)
	wrapper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	pipe, err := wrapper.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := wrapper.Start(); err != nil {
		t.Skipf("sh unavailable: %v", err)
	}
	go func() { _ = wrapper.Wait() }()
	defer func() { _ = syscall.Kill(-wrapper.Process.Pid, syscall.SIGKILL) }()
	_ = pipe
	var child int
	for i := 0; i < 50 && child == 0; i++ {
		time.Sleep(100 * time.Millisecond)
		if b, err := os.ReadFile(pidFile); err == nil {
			child, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
	}
	if child == 0 {
		t.Fatal("the background child did not start")
	}
	wstart, err := ProcessStart(wrapper.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	rec := Record{SessionID: "g", Harness: "local--h", WrapperPID: wrapper.Process.Pid, StartTime: wstart, Mode: ModeDelegate}
	if err := Save(rec); err != nil {
		t.Fatal(err)
	}
	e, err := Find("g")
	if err != nil {
		t.Fatal(err)
	}
	if err := StopGroup(e, 300*time.Millisecond); err != nil {
		t.Fatalf("stop group: %v", err)
	}
	if Alive(e.Record) {
		t.Error("the wrapper survived")
	}
	if syscall.Kill(child, 0) == nil {
		// A killed child may linger as a zombie until its parent reaps it.
		if st, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(child)).Output(); err == nil && !strings.HasPrefix(strings.TrimSpace(string(st)), "Z") && len(strings.TrimSpace(string(st))) > 0 {
			t.Errorf("the background child (pid %d) survived: state %q", child, st)
		}
	}
}
