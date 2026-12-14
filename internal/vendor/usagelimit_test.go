package vendor

import (
	"testing"
	"time"
)

func TestDetectUsageLimit(t *testing.T) {
	london, _ := time.LoadLocation("Europe/London")
	now := time.Date(2026, 12, 13, 20, 8, 0, 0, time.UTC) // 20:08 in London in December

	at := func(y int, m time.Month, d, h, mi int, loc *time.Location) time.Time {
		return time.Date(y, m, d, h, mi, 0, 0, loc).UTC()
	}
	tests := []struct {
		name   string
		vendor string
		code   int
		output string
		now    time.Time
		limit  bool
		resets time.Time
	}{
		{
			// A real Claude Code delegate, recorded 2026-12-13: exit 1, this line alone.
			name: "claude recorded sample", vendor: "claude", code: 1, now: now, limit: true,
			output: "Launching claude...\nYou've hit your 5-hour limit · resets 8:20pm (Europe/London)\n",
			resets: at(2026, 12, 13, 20, 20, london),
		},
		{
			name: "claude clock already past rolls to tomorrow", vendor: "claude", code: 1, now: now, limit: true,
			output: "You've hit your 5-hour limit · resets 12:40pm (Europe/London)\n",
			resets: at(2026, 12, 14, 12, 40, london),
		},
		{
			name: "claude weekly with a date", vendor: "claude", code: 1, now: now, limit: true,
			output: "You've hit your weekly limit · resets Dec 20, 2pm (Europe/London)\n",
			resets: at(2026, 12, 20, 14, 0, london),
		},
		{
			name: "claude no reset time", vendor: "claude", code: 1, now: now, limit: true,
			output: "You've hit your Opus limit\n",
		},
		{
			name: "claude unreadable reset gives none", vendor: "claude", code: 1, now: now, limit: true,
			output: "You've hit your 5-hour limit · resets sometime soon\n",
		},
		{
			name: "claude unknown zone gives none", vendor: "claude", code: 1, now: now, limit: true,
			output: "You've hit your 5-hour limit · resets 8:20pm (Nowhere/Land)\n",
		},
		{name: "claude other failure", vendor: "claude", code: 1, now: now, output: "Error: something broke\n"},
		{name: "claude exit 0 is no limit", vendor: "claude", code: 0, now: now, output: "You've hit your 5-hour limit · resets 8:20pm (Europe/London)\n"},
		{
			name: "claude text quoting the line earlier in the output", vendor: "claude", code: 1, now: now,
			output: "the log said: You've hit your 5-hour limit · resets 8:20pm (Europe/London)\nl1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\n",
		},
		{
			name: "claude line inside prose is not the stop line", vendor: "claude", code: 1, now: now,
			output: "I read that You've hit your 5-hour limit and moved on\n",
		},
		{
			name: "codex with a clock time", vendor: "codex", code: 1, now: now, limit: true,
			output: "ERROR: You've hit your usage limit. Upgrade to Pro (https://chatgpt.com/explore/pro), visit https://chatgpt.com/settings/usage to purchase more credits or try again at 9:45 PM.\n",
			resets: at(2026, 12, 13, 21, 45, time.UTC),
		},
		{
			name: "codex with a date", vendor: "codex", code: 1, now: now, limit: true,
			output: "You’ve hit your usage limit. Visit https://chatgpt.com/settings/usage to purchase more credits or try again at Dec 20th, 2026 3:45 PM.\n",
			resets: at(2026, 12, 20, 15, 45, time.UTC),
		},
		{
			name: "codex no reset time", vendor: "codex", code: 1, now: now, limit: true,
			output: "You've hit your usage limit.\n",
		},
		{name: "codex other failure", vendor: "codex", code: 1, now: now, output: "stream error: connection reset\n"},
		{name: "vendor without detection", vendor: "cursor", code: 1, now: now, output: "You've hit your usage limit.\n"},
		{name: "unknown vendor", vendor: "nope", code: 1, now: now, output: "You've hit your usage limit.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DetectUsageLimit(tt.vendor, tt.code, tt.output, tt.now)
			if ok != tt.limit {
				t.Fatalf("detected = %v, want %v", ok, tt.limit)
			}
			if !got.ResetsAt.Equal(tt.resets) {
				t.Errorf("resets_at = %v, want %v", got.ResetsAt, tt.resets)
			}
		})
	}
}
