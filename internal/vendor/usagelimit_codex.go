package vendor

import (
	"regexp"
	"strings"
	"time"
)

// codexLimitRe is the start of Codex's stop message: "You've hit your usage
// limit. Upgrade to Pro (...), visit .../settings/usage to purchase more
// credits or try again at 3:45 PM." Its text is taken from the strings of
// codex-cli 0.177.1 (see docs/delegates-reference.md): the time after "try
// again at" is "3:45 PM" for today or "Dec 20, 2026 3:45 PM" for a later day,
// in the zone of the machine, and is absent from the variants that offer no
// reset time ("... or try again later").
var (
	codexLimitRe = regexp.MustCompile(`(?i)^(?:error:\s*)?you['’]ve hit your usage limit\b`)
	codexResetRe = regexp.MustCompile(`(?i)\btry again at\s+(.+?)\s*$`)
)

// DetectUsageLimit implements UsageLimitDetector from Codex's own output.
func (a *Codex) DetectUsageLimit(_ int, output string, now time.Time) (UsageLimit, bool) {
	for _, l := range lastLines(output, usageLimitLines) {
		if !codexLimitRe.MatchString(l) {
			continue
		}
		var ul UsageLimit
		if m := codexResetRe.FindStringSubmatch(l); m != nil {
			if t, ok := resetTime(strings.TrimSuffix(m[1], "."), now, now.Location()); ok {
				ul.ResetsAt = t
			}
		}
		return ul, true
	}
	return UsageLimit{}, false
}
