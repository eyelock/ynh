//go:build !windows

package vendor

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/creack/pty"
)

// A real pty: the test is the terminal. The vendor stand-in reads one line and
// echoes it, so the line appears on the terminal only if the nudge was typed
// and submitted (text, then Enter).
func TestRunChildPTYTypesTheNudge(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	defer func() { _ = master.Close() }()
	defer func() { _ = slave.Close() }()
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = slave, slave
	defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()

	var sent atomic.Value
	var due atomic.Bool
	due.Store(true)
	src := &NudgeSource{
		Pending: func() string {
			if due.Load() {
				return "ynh inbox: 1 task waiting"
			}
			return ""
		},
		Sent: func(s string) { due.Store(false); sent.Store(s) },
	}

	var out bytes.Buffer
	outCh := make(chan struct{})
	go func() {
		defer close(outCh)
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			out.Write(buf[:n])
			if err != nil {
				return
			}
		}
	}()

	cmd := exec.Command("sh", "-c", `read x; echo "got:[$x]"`)
	errCh := make(chan error, 1)
	go func() { errCh <- runChildPTY(cmd, src) }()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runChildPTY: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the nudge was not typed within 20s")
	}
	_ = slave.Close()
	_ = master.Close()
	<-outCh
	if !strings.Contains(out.String(), "got:[ynh inbox: 1 task waiting]") {
		t.Errorf("the vendor did not receive the nudge as one submitted line; terminal showed %q", out.String())
	}
	if s, _ := sent.Load().(string); s == "" {
		t.Error("Sent was not called")
	}
}

// With nothing due, the vendor's own exit status passes through and nothing is
// typed.
func TestRunChildPTYPassesExitStatus(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	defer func() { _ = master.Close() }()
	defer func() { _ = slave.Close() }()
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = slave, slave
	defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()
	go func() { _, _ = bytes.NewBuffer(nil).ReadFrom(master) }()

	err = runChildPTY(exec.Command("sh", "-c", "exit 7"), &NudgeSource{Pending: func() string { return "" }})
	var ee *ExitError
	if !asExit(err, &ee) || ee.Code != 7 {
		t.Errorf("err = %v, want ExitError code 7", err)
	}
}

func asExit(err error, target **ExitError) bool {
	e, ok := err.(*ExitError)
	if ok {
		*target = e
	}
	return ok
}
