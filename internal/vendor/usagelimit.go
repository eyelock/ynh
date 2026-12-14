package vendor

import (
	"regexp"
	"strings"
	"time"
)

// UsageLimit is what a vendor said when it stopped a run on a usage limit.
// ResetsAt is the zero time when the vendor gave no reset time, or one that
// could not be read: it is never guessed.
type UsageLimit struct {
	ResetsAt time.Time
}

// UsageLimitDetector is an optional capability for vendors whose usage-limit
// output ynh knows. DetectUsageLimit is given the exit code of a failed run
// and the end of its output (standard output and error), and reports whether
// the vendor stopped on a usage limit. now is the time the run ended, in the
// zone a time with no zone of its own is read in. A vendor without this
// capability reports a plain failure.
type UsageLimitDetector interface {
	DetectUsageLimit(exitCode int, output string, now time.Time) (UsageLimit, bool)
}

// DetectUsageLimit asks the named vendor's adapter, if it is one that can tell.
func DetectUsageLimit(vendor string, exitCode int, output string, now time.Time) (UsageLimit, bool) {
	if exitCode == 0 {
		return UsageLimit{}, false
	}
	a, err := Get(vendor)
	if err != nil {
		return UsageLimit{}, false
	}
	d, ok := a.(UsageLimitDetector)
	if !ok {
		return UsageLimit{}, false
	}
	return d.DetectUsageLimit(exitCode, output, now)
}

// usageLimitLines is how many of the last non-empty lines of output are read:
// the vendor's stop message is the end of the run, and a delegate's own text
// that quotes one earlier is not read as the vendor's.
const usageLimitLines = 8

// lastLines is the last n non-empty lines of s, trimmed.
func lastLines(s string, n int) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return out
}

// clockRe reads "8:20pm", "2pm", "3:45 PM".
const clockRe = `(\d{1,2})(?::(\d{2}))?\s*([AaPp][Mm])`

var monthNames = map[string]time.Month{
	"jan": time.January, "feb": time.February, "mar": time.March, "apr": time.April,
	"may": time.May, "jun": time.June, "jul": time.July, "aug": time.August,
	"sep": time.September, "oct": time.October, "nov": time.November, "dec": time.December,
}

// resetClock builds the time of day in loc from the regexp groups h, m, ampm.
func resetClock(h, m, ampm string, day time.Time, loc *time.Location) (time.Time, bool) {
	hh, mm := atoi(h), 0
	if m != "" {
		mm = atoi(m)
	}
	if hh < 1 || hh > 12 || mm > 59 {
		return time.Time{}, false
	}
	hh %= 12
	if strings.EqualFold(ampm, "pm") {
		hh += 12
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hh, mm, 0, 0, loc), true
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// resetTime reads a reset time as a vendor prints it: an optional "Mon D" or
// "Mon D, YYYY" date, then a 12-hour clock, then an optional zone name in
// parentheses. With no date it is the next time the clock reads that, after
// now; with a date and no year, the next such date. A zone ynh cannot load, or
// text it cannot read, gives no time. def is the zone of a time with none.
func resetTime(text string, now time.Time, def *time.Location) (time.Time, bool) {
	text = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text), "."))
	loc := def
	if i := strings.Index(text, "("); i >= 0 {
		j := strings.Index(text[i:], ")")
		if j < 0 {
			return time.Time{}, false
		}
		l, err := time.LoadLocation(strings.TrimSpace(text[i+1 : i+j]))
		if err != nil {
			return time.Time{}, false
		}
		loc = l
		text = strings.TrimSpace(text[:i])
	}
	nowIn := now.In(loc)
	if m := dateClockRe.FindStringSubmatch(text); m != nil {
		mon, ok := monthNames[strings.ToLower(m[1])[:3]]
		if !ok {
			return time.Time{}, false
		}
		day := atoi(m[2])
		year := nowIn.Year()
		if m[3] != "" {
			year = atoi(m[3])
		}
		t, ok := resetClock(m[4], m[5], m[6], time.Date(year, mon, day, 0, 0, 0, 0, loc), loc)
		if !ok || t.Month() != mon {
			return time.Time{}, false
		}
		if m[3] == "" && !t.After(now) {
			t = t.AddDate(1, 0, 0)
		}
		return t, true
	}
	if m := clockOnlyRe.FindStringSubmatch(text); m != nil {
		t, ok := resetClock(m[1], m[2], m[3], nowIn, loc)
		if !ok {
			return time.Time{}, false
		}
		if !t.After(now) {
			t = t.AddDate(0, 0, 1)
		}
		return t, true
	}
	return time.Time{}, false
}

var (
	dateClockRe = regexp.MustCompile(`^([A-Za-z]{3,9})\.?\s+(\d{1,2})(?:st|nd|rd|th)?(?:,\s*(\d{4}))?,?\s+` + clockRe + `$`)
	clockOnlyRe = regexp.MustCompile(`^` + clockRe + `$`)
)
