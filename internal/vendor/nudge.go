package vendor

import (
	"bytes"
	"sync"
	"time"
)

// The typed nudge (docs/delegate-sessions.md, "The typed nudge"): with the
// harness's idle_nudge on, `ynh run` owns the vendor's terminal through a pty
// and types a one-line nudge into the session when the vendor has reported it
// idle and a task waits. The rules below are what spike ynh #908 found safe:
//
//   - the vendor says it is idle (its stop hook), not output silence alone,
//     because a nudge typed into a trust, update or permission dialog is
//     answered by the dialog;
//   - nothing is typed while the person has unsent text or has typed in the
//     last NudgeHumanQuiet, because the nudge would be glued onto their text and
//     submitted as one message;
//   - terminal replies (cursor position, device attributes) on stdin are not
//     the person typing;
//   - the nudge is one line plus Enter, sent apart, and the line goes as a
//     bracketed paste where the vendor has turned that mode on;
//   - what the person types while the line goes in is held until after it.
const (
	// NudgeOutputQuiet is how long the vendor's output must have been still.
	NudgeOutputQuiet = 2 * time.Second
	// NudgeHumanQuiet is how long the person must have typed nothing.
	NudgeHumanQuiet = 3 * time.Second
	// NudgeEnterDelay is the gap between the nudge's text and its Enter, so the
	// two are not read as one paste.
	NudgeEnterDelay = 400 * time.Millisecond
	// nudgePoll is how often the wrapper asks whether a nudge is due.
	nudgePoll = 200 * time.Millisecond
)

// NudgeSource is what `ynh run` gives the wrapper. Pending returns the one line
// to type, or "" when none is due (no task waits, or the vendor has not said it
// is idle); the wrapper adds the person-at-the-keyboard checks. Sent is called
// once the line and its Enter have been typed, and not when the vendor exited
// before the Enter; the run waits for it (up to 5s) before returning, even when
// the vendor exits at once.
type NudgeSource struct {
	Pending func() string
	Sent    func(text string)
}

var (
	nudgeMu     sync.Mutex
	nudgeSource *NudgeSource
)

// OnChildNudge registers src: a vendor child launched on a terminal then runs
// in a pty ynh owns, and src's nudges are typed into it. One slot, like
// OnChildStart; the returned function removes it.
func OnChildNudge(src NudgeSource) (remove func()) {
	nudgeMu.Lock()
	nudgeSource = &src
	nudgeMu.Unlock()
	return func() {
		nudgeMu.Lock()
		nudgeSource = nil
		nudgeMu.Unlock()
	}
}

func currentNudgeSource() *NudgeSource {
	nudgeMu.Lock()
	defer nudgeMu.Unlock()
	return nudgeSource
}

// inputGuard tracks the person's typing, from the bytes read on stdin, so the
// wrapper knows when a nudge would collide with it.
type inputGuard struct {
	mu      sync.Mutex
	esc     int // 0 plain, 1 after ESC, 2 inside a CSI/SS3 sequence
	lastIn  time.Time
	dirty   bool // printable bytes typed since the last Enter, Ctrl-C or Ctrl-U
	lastOut time.Time
	paste   bool   // the vendor has bracketed paste mode on
	outTail []byte // the end of the last output, for a mode sequence split in two
}

// The terminal mode a vendor sets to be told where a paste begins and ends, and
// the marks that then go round it.
const (
	pasteModeOn  = "\x1b[?2004h"
	pasteModeOff = "\x1b[?2004l"
	pasteBegin   = "\x1b[200~"
	pasteEnd     = "\x1b[201~"
)

func newInputGuard(now time.Time) *inputGuard {
	return &inputGuard{lastIn: now, lastOut: now}
}

// typed feeds bytes the person typed (or the terminal answered). Escape
// sequences are skipped: they are terminal replies and keys that are not text.
func (g *inputGuard) typed(b []byte, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, c := range b {
		switch g.esc {
		case 0:
			if c == 0x1b {
				g.esc = 1
				continue
			}
		case 1:
			if c == '[' || c == 'O' {
				g.esc = 2
				continue
			}
			g.esc = 0 // ESC then a key: the person
			g.lastIn = now
			g.dirty = false
			continue
		case 2:
			if c >= 0x40 && c <= 0x7e {
				g.esc = 0
			}
			continue
		}
		g.lastIn = now
		switch {
		case c == '\r' || c == '\n' || c == 0x03 || c == 0x15:
			g.dirty = false
		case c >= 0x20 && c != 0x7f:
			g.dirty = true
		}
	}
}

// output notes that the vendor wrote b to the terminal.
func (g *inputGuard) output(b []byte, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastOut = now
	seen := append(g.outTail, b...)
	on, off := bytes.LastIndex(seen, []byte(pasteModeOn)), bytes.LastIndex(seen, []byte(pasteModeOff))
	if on >= 0 || off >= 0 {
		g.paste = on > off
	}
	g.outTail = append([]byte(nil), seen[max(0, len(seen)-len(pasteModeOn)+1):]...)
}

// nudgeBytes is what is written to type line, ahead of its Enter. As a
// bracketed paste where the vendor asked for one: Codex (0.177.1) otherwise
// guesses a paste from how fast a long line arrives, and then often takes the
// Enter as a new line in it and leaves the nudge unsent, however long the gap
// (ynh #1312).
func (g *inputGuard) nudgeBytes(line string) []byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.paste {
		return []byte(line)
	}
	return []byte(pasteBegin + line + pasteEnd)
}

// clear reports whether a nudge may be typed now.
func (g *inputGuard) clear(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return !g.dirty && now.Sub(g.lastIn) >= NudgeHumanQuiet && now.Sub(g.lastOut) >= NudgeOutputQuiet
}

// oneLine makes text safe to type as a single line: control characters
// (newlines included) become spaces.
func oneLine(text string) string {
	b := []byte(text)
	for i, c := range b {
		if c < 0x20 || c == 0x7f {
			b[i] = ' '
		}
	}
	return string(b)
}

// NudgeRegistered reports whether a nudge source is registered. Without one
// runChildProcess keeps the inherit path and no pty is used.
func NudgeRegistered() bool { return currentNudgeSource() != nil }
