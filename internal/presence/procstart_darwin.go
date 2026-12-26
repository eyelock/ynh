package presence

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// ProcessStart returns the process's start time in Unix seconds, or an error
// when no such process exists. It asks the kernel directly (sysctl
// kern.proc.pid), so a listing starts no process for the records it checks.
// The number is the one `ps -o lstart=` prints, which earlier releases
// recorded, so their records still read correctly.
func ProcessStart(pid int) (int64, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, fmt.Errorf("no process %d: %w", pid, err)
	}
	return info.Proc.P_starttime.Sec, nil
}
