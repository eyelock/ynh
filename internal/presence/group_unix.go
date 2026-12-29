//go:build !windows

package presence

import (
	"syscall"
	"time"
)

// stopGroupOf stops the process group led by the wrapper: TERM, then KILL after
// wait if anything in it is still running. It reports false, doing nothing,
// when the wrapper does not lead a group of its own (an interactive session
// shares its terminal's group, which is never signalled). A delegate's run is
// started as its own group leader, and holds the vendor and everything the
// vendor started.
func stopGroupOf(r Record, wait time.Duration) bool {
	pgid := r.WrapperPID
	if pgid <= 1 {
		return false
	}
	if g, err := syscall.Getpgid(pgid); err != nil || g != pgid {
		return false
	}
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if syscall.Kill(-pgid, 0) != nil {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	return true
}
