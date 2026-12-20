package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/presence"
)

func TestLogsPrintsARunningDelegatesOutput(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	log := filepath.Join(home, "d.log")
	if err := os.WriteFile(log, []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := presence.Start(presence.Record{SessionID: "del1", Harness: "builder", Vendor: "claude", Mode: presence.ModeDelegate, Cwd: "/w", Log: log})
	if err != nil {
		t.Fatal(err)
	}
	defer s.End()
	var out, errb bytes.Buffer
	if err := cmdLogsTo([]string{"ynh:del1"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	if out.String() != "hello\nworld\n" {
		t.Errorf("out = %q", out.String())
	}
}

func TestLogsFollowTailsUntilTheSessionEnds(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	old := logPoll
	logPoll = 10 * time.Millisecond
	defer func() { logPoll = old }()
	log := filepath.Join(home, "d.log")
	if err := os.WriteFile(log, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := presence.Start(presence.Record{SessionID: "del2", Harness: "builder", Vendor: "claude", Mode: presence.ModeDelegate, Cwd: "/w", Log: log})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(60 * time.Millisecond)
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0o644)
		_, _ = f.WriteString("two\n")
		_ = f.Close()
		time.Sleep(60 * time.Millisecond)
		s.End()
	}()
	var out, errb bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- cmdLogsTo([]string{"--follow", "del2"}, &out, &errb) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("--follow did not end with the session")
	}
	if out.String() != "one\ntwo\n" {
		t.Errorf("out = %q", out.String())
	}
}

func TestLogsRefusesUnknownFinishedAndLoglessSessions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	log := filepath.Join(home, "d.log")
	_ = os.WriteFile(log, []byte("x\n"), 0o644)
	done, _ := presence.Start(presence.Record{SessionID: "fin1", Harness: "builder", Vendor: "claude", Mode: presence.ModeDelegate, Cwd: "/w", Log: log})
	done.End()
	seat, _ := presence.Start(presence.Record{SessionID: "seat1", Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive, Cwd: "/w"})
	defer seat.End()
	for _, c := range []struct{ arg, want string }{
		{"ynh:nope", "no session"},
		{"fin1", "has finished"},
		{"seat1", "has no output log"},
	} {
		var out, errb bytes.Buffer
		err := cmdLogsTo([]string{c.arg}, &out, &errb)
		if err == nil {
			t.Errorf("%s: want an error", c.arg)
			continue
		}
		if msg := errb.String() + err.Error(); !strings.Contains(msg, c.want) || !strings.Contains(msg, "Fix:") {
			t.Errorf("%s: message %q lacks %q and a Fix line", c.arg, msg, c.want)
		}
	}
	var out, errb bytes.Buffer
	if err := cmdLogsTo(nil, &out, &errb); err == nil {
		t.Error("no address should fail")
	}
}
