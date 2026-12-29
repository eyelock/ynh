//go:build !windows

package vendor

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync"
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

// typeNudge types line and its Enter into w while holding input, the lock the
// person's keystrokes are written under: what they type meanwhile is passed on
// afterwards, neither submitted with the line nor lost. A second gap follows
// the Enter, so held keys do not arrive with it as one paste. sent, when set,
// is called with line as soon as the Enter is in. Nothing is typed when the
// person has typed since the caller last looked. gone is closed once the vendor
// has exited: then no Enter is written and sent is not called, which the write's
// own error cannot be relied on for (Linux accepts it with nobody to read it).
func typeNudge(w io.Writer, g *inputGuard, input sync.Locker, gone <-chan struct{}, line string, sent func(string)) error {
	input.Lock()
	defer input.Unlock()
	if !g.clear(time.Now()) {
		return nil
	}
	if _, err := w.Write(g.nudgeBytes(line)); err != nil {
		return err
	}
	time.Sleep(NudgeEnterDelay)
	select {
	case <-gone:
		return nil
	default:
	}
	if _, err := w.Write([]byte("\r")); err != nil {
		return err
	}
	if sent != nil {
		sent(line)
	}
	time.Sleep(NudgeEnterDelay)
	return nil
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
	stop := sync.OnceFunc(func() { close(done) })
	defer stop()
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
	// input is held while a nudge goes in, so what the person types meanwhile
	// waits its turn instead of joining the line.
	var input sync.Mutex
	go func() { // the person to the vendor
		buf := make([]byte, 4096)
		for {
			n, err := stdin.Read(buf)
			if n > 0 {
				input.Lock()
				g.typed(buf[:n], time.Now())
				_, werr := ptmx.Write(buf[:n])
				input.Unlock()
				if werr != nil {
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
	nudgeDone := make(chan struct{})
	go func() { // the nudge
		defer close(nudgeDone)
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
				if err := typeNudge(ptmx, g, &input, done, oneLine(text), src.Sent); err != nil {
					return
				}
			}
		}
	}()

	werr := cmd.Wait()
	// A vendor can exit the moment the Enter reaches it: let a nudge in hand
	// finish, so Sent has recorded it before ynh goes on. Bounded, because a
	// write to a pty nobody reads can block.
	stop()
	select {
	case <-nudgeDone:
	case <-time.After(5 * time.Second):
	}
	// The vendor has gone; take what it last wrote before the terminal returns.
	select {
	case <-outDone:
	case <-time.After(time.Second):
	}
	return childResult(werr)
}
