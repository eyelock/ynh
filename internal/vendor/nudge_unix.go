//go:build !windows

package vendor

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"
)

// NudgeSupported says whether this build can type a nudge: it needs a pty.
const NudgeSupported = true

// nudgeTerminal reports whether ynh is on a terminal both ways, which the
// wrapper needs: with stdin or stdout redirected there is no person to guard.
func nudgeTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

// runChildPTY runs cmd in a pty ynh owns and types src's nudges into it. It
// passes the person's keystrokes and the vendor's output through unchanged,
// puts the terminal in raw mode for the session and restores it on every way
// out that ynh itself controls (not on SIGKILL, which nothing can catch).
//
// The person's terminal is read once, here: the goroutines below that outlive
// this function (the stdin copier is blocked in Read and cannot be stopped)
// must never load the os.Stdin or os.Stdout package variables, which a caller
// or a test may reassign after the function returns.
func runChildPTY(cmd *exec.Cmd, src *NudgeSource) error {
	stdin, stdout := os.Stdin, os.Stdout
	attrs := withParentDeathSignal(cmd.SysProcAttr)
	if attrs == nil {
		attrs = &syscall.SysProcAttr{}
	}
	attrs.Setsid, attrs.Setctty = true, true
	// The vendor's three streams are the pty's slave: the pty package fills
	// only the ones that are nil, and runChildProcess has already pointed
	// stdin and stderr at ynh's own terminal, where Setctty (which takes the
	// controlling terminal from stdin) fails with EPERM.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil

	size, serr := pty.GetsizeFull(stdout)
	if serr != nil {
		size = &pty.Winsize{Rows: 24, Cols: 80}
	}

	intCh := make(chan os.Signal, 1)
	signal.Notify(intCh, syscall.SIGINT, syscall.SIGQUIT)
	fwdCh := make(chan os.Signal, 4)
	signal.Notify(fwdCh, syscall.SIGTERM, syscall.SIGHUP)
	winch := make(chan os.Signal, 1)
	signal.Notify(winch, syscall.SIGWINCH)
	defer signal.Stop(intCh)
	defer signal.Stop(fwdCh)
	defer signal.Stop(winch)

	defer lockForParentDeathSignal()()
	fireChildStart()
	ptmx, err := pty.StartWithAttrs(cmd, size, attrs)
	if err != nil {
		return err
	}
	defer func() { _ = ptmx.Close() }()
	childStartMu.Lock()
	pidHook := childPIDHook
	childStartMu.Unlock()
	if pidHook != nil {
		pidHook(cmd.Process.Pid)
	}
	stopWatchdog := startWatchdog(os.Getpid(), cmd.Process.Pid)
	defer stopWatchdog()

	if old, err := term.MakeRaw(int(stdin.Fd())); err == nil {
		defer func() { _ = term.Restore(int(stdin.Fd()), old) }()
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-intCh:
				// Raw mode passes Ctrl-C and Ctrl-\ through as bytes, and the pty
				// turns them into the child's signals; a signal here is a kill.
			case sig := <-fwdCh:
				_ = cmd.Process.Signal(sig)
			case <-winch:
				_ = pty.InheritSize(stdout, ptmx)
			case <-done:
				return
			}
		}
	}()

	g := newInputGuard(time.Now())
	go func() { // the person to the vendor
		buf := make([]byte, 4096)
		for {
			n, err := stdin.Read(buf)
			if n > 0 {
				g.typed(buf[:n], time.Now())
				if _, werr := ptmx.Write(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	outDone := make(chan struct{})
	go func() { // the vendor to the person
		defer close(outDone)
		buf := make([]byte, 32768)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				g.output(buf[:n], time.Now())
				_, _ = stdout.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	go func() { // the nudge
		t := time.NewTicker(nudgePoll)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if !g.clear(time.Now()) {
					continue
				}
				text := src.Pending()
				if text == "" {
					continue
				}
				text = oneLine(text)
				if _, err := ptmx.Write(g.nudgeBytes(text)); err != nil {
					return
				}
				time.Sleep(NudgeEnterDelay)
				if _, err := ptmx.Write([]byte("\r")); err != nil {
					return
				}
				if src.Sent != nil {
					src.Sent(text)
				}
			}
		}
	}()

	werr := cmd.Wait()
	// The vendor has gone; take what it last wrote before the terminal returns.
	select {
	case <-outDone:
	case <-time.After(time.Second):
	}
	return childResult(werr)
}
