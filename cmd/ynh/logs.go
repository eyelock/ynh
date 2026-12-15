// `ynh logs`: the output of a running delegate session (docs/presence.md).

package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/presence"
)

// logPoll is how often --follow looks for new output.
var logPoll = 250 * time.Millisecond

func cmdLogs(args []string) error { return cmdLogsTo(args, os.Stdout, os.Stderr) }

// cmdLogsTo is `ynh logs <address> [--follow]`: it prints the output log of a
// live delegate session, and with --follow keeps printing until the session
// ends. A finished or unknown session, or one with no log, is refused with a
// Fix line.
func cmdLogsTo(args []string, stdout, stderr io.Writer) error {
	structured := detectJSONFormat(args)
	var name string
	follow := false
	for _, a := range args {
		switch {
		case a == "--follow" || a == "-f":
			follow = true
		case strings.HasPrefix(a, "-"):
			return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("unknown flag: %s", a))
		case name == "":
			name = a
		default:
			return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("unexpected argument: %s", a))
		}
	}
	if name == "" {
		return cliError(stderr, structured, errCodeInvalidInput, "usage: ynh logs <address> [--follow]")
	}
	e, err := presence.Find(name)
	if err != nil {
		return cliError(stderr, structured, errCodeInvalidInput, err.Error()+"\n  Fix: `ynh ps` lists the live sessions and their addresses")
	}
	if e.Log == "" {
		return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("%s (%s) has no output log: only delegate sessions keep one\n  Fix: pick a delegate session from `ynh ps`", e.Address, e.Mode))
	}
	live := func() bool { return !e.Ended && presence.Alive(e.Record) }
	if !live() {
		return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("%s has finished\n  Fix: its output is kept in %s, and the delegation's result comes from delegate_result", e.Address, e.Log))
	}
	f, err := os.Open(e.Log)
	if err != nil {
		return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("%s: reading its log: %v\n  Fix: `ynh ps` shows whether the session is still live", e.Address, err))
	}
	defer func() { _ = f.Close() }()
	for {
		ended := !live() // read once more after the session ends, so its last output is not lost
		if _, err := io.Copy(stdout, f); err != nil {
			return err
		}
		if !follow || ended {
			return nil
		}
		time.Sleep(logPoll)
		if cur, err := presence.Find(e.SessionID); err == nil {
			e = cur
		}
	}
}
