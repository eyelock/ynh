package presence

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Records written by earlier releases hold the start time `ps` printed, so the
// kernel's answer must be the same number or their sessions read as dead.
func TestProcessStartMatchesPs(t *testing.T) {
	for _, pid := range []int{1, os.Getpid(), os.Getppid()} {
		cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
		cmd.Env = append(cmd.Environ(), "LC_ALL=C", "TZ=UTC")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("ps %d: %v", pid, err)
		}
		want, err := time.Parse("Mon Jan 2 15:04:05 2006", strings.Join(strings.Fields(string(out)), " "))
		if err != nil {
			t.Fatal(err)
		}
		got, err := ProcessStart(pid)
		if err != nil {
			t.Fatalf("ProcessStart(%d): %v", pid, err)
		}
		if got != want.Unix() {
			t.Errorf("ProcessStart(%d) = %d, ps says %d", pid, got, want.Unix())
		}
	}
}

func TestProcessStartNoProcess(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if start, err := ProcessStart(cmd.Process.Pid); err == nil {
		t.Errorf("ProcessStart of an exited process = %d, want an error", start)
	}
}

// Liveness must not depend on starting a program.
func TestAliveStartsNoProcess(t *testing.T) {
	start, err := ProcessStart(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	if !Alive(Record{WrapperPID: os.Getpid(), StartTime: start}) {
		t.Error("own process reads as dead with nothing on PATH")
	}
}
