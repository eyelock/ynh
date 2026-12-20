package vendor

import (
	"regexp"
	"time"
)

// claudeLimitRe is Claude Code's stop line: "You've hit your 5-hour limit ·
// resets 8:20pm (Europe/London)". The window varies (5-hour, weekly, a model's)
// and so does the reset ("resets 2pm", "resets Dec 20, 2pm (Europe/London)").
// Recorded from a delegate of Claude Code 2026-12-13, which exited 1 with that
// line as its whole output (docs/delegates-reference.md).
var claudeLimitRe = regexp.MustCompile(`^(?i:you['’]ve hit your [^·]*limit)(?:\s*·\s*resets\s+(.+))?$`)

// DetectUsageLimit implements UsageLimitDetector from Claude Code's own output.
func (a *Claude) DetectUsageLimit(_ int, output string, now time.Time) (UsageLimit, bool) {
	for _, l := range lastLines(output, usageLimitLines) {
		m := claudeLimitRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		var ul UsageLimit
		if m[1] != "" {
			if t, ok := resetTime(m[1], now, now.Location()); ok {
				ul.ResetsAt = t
			}
		}
		return ul, true
	}
	return UsageLimit{}, false
}
