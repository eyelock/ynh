package main

import (
	"strings"
	"testing"
)

func TestNudgeNotice(t *testing.T) {
	cases := []struct {
		name       string
		want, wire bool
		why        string
		contains   string // "" means no notice
	}{
		{"off says nothing", false, false, "x", ""},
		{"not wired, with reason", true, false, "mcp_manual_approval is set", "mcp_manual_approval is set"},
		{"not wired, no reason", true, false, "", "takes no tasks"},
		{"wired", true, true, "", ""},
	}
	for _, c := range cases {
		got := nudgeNotice(c.want, c.wire, c.why)
		if c.contains == "" {
			if got != "" && !strings.Contains(got, "not supported on this platform") {
				t.Errorf("%s: got %q, want none", c.name, got)
			}
			continue
		}
		if !strings.Contains(got, c.contains) && !strings.Contains(got, "not supported on this platform") {
			t.Errorf("%s: got %q, want it to contain %q", c.name, got, c.contains)
		}
	}
}

// OpenCode is told by the plugin, so no line is typed into it; a harness that
// asked for the nudge is told why.
func TestNudgeForVendor(t *testing.T) {
	for _, c := range []struct {
		vendor             string
		want, asked, wired bool
		nudge, says        bool
	}{
		{"claude", true, true, true, true, false},
		{"opencode", true, true, true, false, true},
		{"opencode", true, false, true, false, false},
		{"opencode", false, true, true, false, false},
		// Not wired: nudgeNotice says why, as on any vendor.
		{"opencode", true, true, false, true, false},
	} {
		var w strings.Builder
		got := nudgeForVendor(&w, c.vendor, c.want, c.asked, c.wired)
		if got != c.nudge || (w.Len() > 0) != c.says {
			t.Errorf("%+v: nudge %v, said %q", c, got, w.String())
		}
	}
}
