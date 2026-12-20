//go:build windows

package vendor

import (
	"errors"
	"os/exec"
)

// NudgeSupported is false here: a pty needs ConPTY on Windows, which ynh does
// not use (spike ynh #908). The vendor keeps the terminal.
const NudgeSupported = false

func nudgeTerminal() bool { return false }

func runChildPTY(*exec.Cmd, *NudgeSource) error {
	return errors.New("the typed nudge is not supported on Windows")
}
