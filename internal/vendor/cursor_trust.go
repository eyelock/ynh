package vendor

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// cursor-agent's two answers to an empty print-mode prompt (cursor-agent
// 2026.12.23). It checks Workspace Trust before it looks at the prompt, so the
// question makes no model call and runs nothing of the folder's.
const (
	cursorTrustedAnswer   = "No prompt provided for print mode"
	cursorUntrustedAnswer = "Workspace Trust Required"
)

// cursorTrustTimeout bounds the question. It took 4 to 10 s live.
var cursorTrustTimeout = 30 * time.Second

// CheckCursorTrust returns nil only when Cursor already trusts folder. ynh
// calls it before a one-shot run passes cursor-agent --force, which
// cursor-agent takes as trust for that run, so the folder's own .cursor/ hooks
// would run unasked, and before an agent run worker, which has nobody to ask.
// Any answer but the trusted one, an error and a timeout all count as not
// trusted. ynh never answers the question for the person with --trust.
func CheckCursorTrust(folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), cursorTrustTimeout)
	defer cancel()
	// A nil Stdin is the null device; no --force and no --trust.
	cmd := exec.CommandContext(ctx, cursorCLI, "-p", "")
	cmd.Dir = folder
	// A child cursor-agent leaves behind must not hold the pipes open.
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()

	// Both answers exit non-zero, so an exit status alone says nothing.
	var exit *exec.ExitError
	why := ""
	switch {
	case ctx.Err() != nil:
		why = fmt.Sprintf("it did not answer within %s", cursorTrustTimeout)
	case err != nil && !errors.As(err, &exit):
		why = fmt.Sprintf("it could not be asked: %v", err)
	case strings.Contains(string(out), cursorUntrustedAnswer):
		why = "it does not"
	case strings.Contains(string(out), cursorTrustedAnswer):
		return nil
	default:
		why = "its answer was not recognised"
	}
	return fmt.Errorf("not starting Cursor: ynh could not confirm that Cursor trusts %s (%s)\n  Fix: run '%s' in that folder once and accept its trust prompt, then run this again", folder, why, cursorCLI)
}
