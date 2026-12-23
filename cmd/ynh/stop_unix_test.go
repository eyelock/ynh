//go:build !windows

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/presence"
)

func readPid(t *testing.T, path string) int {
	t.Helper()
	for i := 0; i < 50; i++ {
		if b, err := os.ReadFile(path); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				return pid
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("no pid in %s", path)
	return 0
}

// running reports whether pid is a process that has not exited (a zombie has).
func running(pid int) bool {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	st := strings.TrimSpace(string(out))
	return err == nil && st != "" && !strings.HasPrefix(st, "Z")
}

// An orphan whose vendor left a background child holding stdout: the wrapper
// waits on that pipe, so reap has to stop the whole group (ynh #1276).
func TestReapStopsAnOrphansBackgroundChildAndWrapper(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := t.TempDir()
	vendorFile, childFile := filepath.Join(dir, "vendor"), filepath.Join(dir, "child")
	// The wrapper leads its own group, as a delegate's run does, and reads the
	// vendor's stdout until every holder of it is gone.
	vendor := `echo $$ > "$1"; sleep 60 & echo $! > "$2"; wait`
	wrapper := exec.Command("sh", "-c", `sh -c '`+vendor+`' vendor "$1" "$2" | cat >/dev/null`, "wrapper", vendorFile, childFile)
	wrapper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := wrapper.Start(); err != nil {
		t.Skipf("sh unavailable: %v", err)
	}
	gone := make(chan struct{})
	go func() { _ = wrapper.Wait(); close(gone) }()
	t.Cleanup(func() { _ = syscall.Kill(-wrapper.Process.Pid, syscall.SIGKILL); <-gone })

	vpid, child := readPid(t, vendorFile), readPid(t, childFile)
	wstart, err := presence.ProcessStart(wrapper.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	vstart, err := presence.ProcessStart(vpid)
	if err != nil {
		t.Fatal(err)
	}
	if err := presence.Save(presence.Record{
		SessionID: "orphan", Harness: "local--x", Vendor: "claude", Mode: presence.ModeDelegate, OwnerSession: "gone-owner",
		WrapperPID: wrapper.Process.Pid, StartTime: wstart, VendorPID: vpid, VendorStart: vstart,
		StartedAt: time.Now(), Cwd: dir, Address: presence.Address("orphan"), State: presence.StateAlive, LastBeat: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	if err := cmdReapTo(nil, &out, &errb); err != nil {
		t.Fatalf("%v (%s)", err, errb.String())
	}
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Error("the wrapper is still running after reap")
	}
	if running(child) {
		t.Errorf("the vendor's background child (pid %d) is still running after reap", child)
	}
}
