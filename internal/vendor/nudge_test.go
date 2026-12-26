package vendor

import (
	"strings"
	"testing"
	"time"
)

func TestInputGuard(t *testing.T) {
	t0 := time.Unix(1000, 0)
	later := t0.Add(10 * time.Second)

	g := newInputGuard(t0)
	if !g.clear(later) {
		t.Error("nothing typed, long quiet: want clear")
	}
	if g.clear(t0.Add(time.Second)) {
		t.Error("the person's quiet and the vendor's quiet have not passed: want held")
	}

	// Unsent text holds the nudge however long ago it was typed.
	g = newInputGuard(t0)
	g.typed([]byte("hello wor"), t0)
	if g.clear(t0.Add(time.Hour)) {
		t.Error("unsent text: want held")
	}
	g.typed([]byte("\r"), t0.Add(time.Minute))
	if !g.clear(t0.Add(time.Hour)) {
		t.Error("after Enter and quiet: want clear")
	}

	// Ctrl-C and Ctrl-U clear the line too.
	for _, k := range []byte{0x03, 0x15} {
		g = newInputGuard(t0)
		g.typed([]byte("abc"), t0)
		g.typed([]byte{k}, t0)
		if !g.clear(later) {
			t.Errorf("after %#x: want clear", k)
		}
	}
}

func TestInputGuardIgnoresTerminalReplies(t *testing.T) {
	t0 := time.Unix(1000, 0)
	g := newInputGuard(t0)
	// A cursor-position reply and a device-attributes reply, a focus event.
	g.typed([]byte("\x1b[24;80R\x1b[?62;4c\x1b[I\x1bOP"), t0.Add(9*time.Second))
	if !g.clear(t0.Add(10 * time.Second)) {
		t.Error("terminal replies counted as typing")
	}
	// A reply split across reads.
	g.typed([]byte("\x1b["), t0.Add(9*time.Second))
	g.typed([]byte("24;80R"), t0.Add(9*time.Second))
	if !g.clear(t0.Add(10 * time.Second)) {
		t.Error("a split terminal reply counted as typing")
	}
	// A lone ESC followed by a key is the person.
	g.typed([]byte("\x1bx"), t0.Add(9*time.Second))
	if g.clear(t0.Add(10 * time.Second)) {
		t.Error("ESC then a key is the person typing: want held")
	}
}

func TestInputGuardWaitsForVendorOutput(t *testing.T) {
	t0 := time.Unix(1000, 0)
	g := newInputGuard(t0.Add(-time.Hour))
	g.output(nil, t0)
	if g.clear(t0.Add(NudgeOutputQuiet - time.Millisecond)) {
		t.Error("vendor wrote a moment ago: want held")
	}
	if !g.clear(t0.Add(NudgeOutputQuiet + time.Millisecond)) {
		t.Error("vendor quiet: want clear")
	}
}

func TestOneLine(t *testing.T) {
	if got := oneLine("a\nb\r\x1b[2Jc"); got != "a b  [2Jc" {
		t.Errorf("oneLine = %q", got)
	}
}

func TestOnChildNudgeRegisters(t *testing.T) {
	if currentNudgeSource() != nil {
		t.Fatal("a source is registered before any")
	}
	remove := OnChildNudge(NudgeSource{Pending: func() string { return "x" }})
	if currentNudgeSource() == nil {
		t.Fatal("not registered")
	}
	remove()
	if currentNudgeSource() != nil {
		t.Error("not removed")
	}
}

func TestInputGuardNudgeBytes(t *testing.T) {
	const bare, pasted = "a line", "\x1b[200~a line\x1b[201~"
	cases := []struct {
		name   string
		output []string
		want   string
	}{
		{"never asked", []string{"hello"}, bare},
		{"asked", []string{"x\x1b[?2004hy"}, pasted},
		{"asked then withdrawn", []string{"\x1b[?2004h", "\x1b[?2004l"}, bare},
		{"withdrawn then asked in one write", []string{"\x1b[?2004l\x1b[?2004h"}, pasted},
		{"split across writes", []string{"abc\x1b[?20", "04hdef"}, pasted},
		{"split byte by byte", strings.Split("\x1b[?2004h", ""), pasted},
		{"stays on through other output", []string{"\x1b[?2004h", "a long screenful of text", ""}, pasted},
	}
	for _, c := range cases {
		g := newInputGuard(time.Now())
		for _, o := range c.output {
			g.output([]byte(o), time.Now())
		}
		if got := string(g.nudgeBytes("a line")); got != c.want {
			t.Errorf("%s: nudgeBytes = %q, want %q", c.name, got, c.want)
		}
	}
}
