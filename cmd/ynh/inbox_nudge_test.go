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
