//go:build !windows

package vendor

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"sync"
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

	var outMu sync.Mutex
	var out bytes.Buffer
	go func() { // ends with the process: a pty read does not always return on Close
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			outMu.Lock()
			out.Write(buf[:n])
			outMu.Unlock()
			if err != nil {
				return
			}
		}
	}()

	// Through runChildProcess, as `ynh run` launches a vendor: it points the
	// child's stdin and stderr at ynh's own terminal first, which a direct call
	// to runChildPTY with a fresh command would not.
	defer OnChildNudge(*src)()
	cmd := exec.Command("sh", "-c", `read x; echo "got:[$x]"`)
	errCh := make(chan error, 1)
	go func() { errCh <- runChildProcess(cmd) }()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runChildPTY: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the nudge was not typed within 20s")
	}
	want := "got:[ynh inbox: 1 task waiting]"
	var shown string
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		outMu.Lock()
		shown = out.String()
		outMu.Unlock()
		if strings.Contains(shown, want) {
			break
		}
	}
	if !strings.Contains(shown, want) {
		t.Errorf("the vendor did not receive the nudge as one submitted line; terminal showed %q", shown)
	}
	if s, _ := sent.Load().(string); s == "" {
		t.Error("Sent was not called")
	}
}

// What the person types between the nudge's text and its Enter is neither
// submitted with the line nor lost: the vendor reads it as its next line.
func TestRunChildPTYHoldsTypingDuringTheNudge(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	defer func() { _ = master.Close() }()
	defer func() { _ = slave.Close() }()
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = slave, slave
	defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()

	const line = "ynh inbox: 1 task waiting"
	var due atomic.Bool
	due.Store(true)
	src := &NudgeSource{
		Pending: func() string {
			if due.Load() {
				return line
			}
			return ""
		},
		Sent: func(string) { due.Store(false) },
	}

	var outMu sync.Mutex
	var out bytes.Buffer
	typed := false
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			outMu.Lock()
			out.Write(buf[:n])
			// The line's echo: it is in, its Enter is not.
			if !typed && strings.Contains(out.String(), line) {
				typed = true
				_, _ = master.Write([]byte("hello\r"))
			}
			outMu.Unlock()
			if err != nil {
				return
			}
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		errCh <- runChildPTY(exec.Command("sh", "-c", `read x; echo "got:[$x]"; read y; echo "then:[$y]"`), src)
	}()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runChildPTY: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the nudge and the typed line were not both read within 20s")
	}
	var shown string
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		outMu.Lock()
		shown = out.String()
		outMu.Unlock()
		if strings.Contains(shown, "then:[hello]") {
			break
		}
	}
	for _, want := range []string{"got:[" + line + "]", "then:[hello]"} {
		if !strings.Contains(shown, want) {
			t.Errorf("terminal does not show %q; it showed %q", want, shown)
		}
	}
}

// The vendor exits as soon as it has the line, while Sent is still running: the
// run does not return until Sent has.
func TestRunChildPTYWaitsForSent(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	defer func() { _ = master.Close() }()
	defer func() { _ = slave.Close() }()
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = slave, slave
	defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()
	go func() { // drain the terminal, or the vendor blocks writing to it
		buf := make([]byte, 4096)
		for {
			if _, err := master.Read(buf); err != nil {
				return
			}
		}
	}()

	var due, recorded atomic.Bool
	due.Store(true)
	src := &NudgeSource{
		Pending: func() string {
			if due.Load() {
				return "ynh inbox: 1 task waiting"
			}
			return ""
		},
		Sent: func(string) {
			due.Store(false)
			time.Sleep(2 * time.Second) // far longer than the vendor takes to exit
			recorded.Store(true)
		},
	}
	errCh := make(chan error, 1)
	go func() { errCh <- runChildPTY(exec.Command("sh", "-c", "read x"), src) }()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runChildPTY: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the nudge was not typed within 20s")
	}
	if !recorded.Load() {
		t.Error("runChildPTY returned before Sent did")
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

// A vendor that exits before the Enter gets no Sent: Linux accepts the write
// to the pty master with nobody left to read it, so the write cannot tell.
func TestRunChildPTYNoSentWhenTheVendorHasGone(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	defer func() { _ = master.Close() }()
	defer func() { _ = slave.Close() }()
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = slave, slave
	defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()
	go func() { // drain the terminal, or the vendor blocks writing to it
		buf := make([]byte, 4096)
		for {
			if _, err := master.Read(buf); err != nil {
				return
			}
		}
	}()

	var typed, sent atomic.Bool
	src := &NudgeSource{
		Pending: func() string {
			if typed.Swap(true) {
				return ""
			}
			return "ynh inbox: 1 task waiting"
		},
		Sent: func(string) { sent.Store(true) },
	}
	// Exits on the first byte of the line, well before the Enter.
	cmd := exec.Command("sh", "-c", "stty raw; dd bs=1 count=1 >/dev/null 2>&1")
	errCh := make(chan error, 1)
	go func() { errCh <- runChildPTY(cmd, src) }()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runChildPTY: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the vendor did not get the line within 20s")
	}
	if !typed.Load() {
		t.Fatal("the vendor exited before the nudge was typed")
	}
	if sent.Load() {
		t.Error("Sent was called for a vendor that had gone before the Enter")
	}
}
