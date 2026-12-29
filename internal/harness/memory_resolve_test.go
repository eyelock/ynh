package harness

import "testing"

// Memory is the run's own, else a chosen context, else default_memory, else
// default_context (ynh #1352).
func TestResolveMemorySize(t *testing.T) {
	both := &Harness{DefaultMemory: "small", DefaultContext: "medium"}
	for _, tc := range []struct {
		run, context string
		h            *Harness
		want         string
	}{
		{"large", "small", both, "large"},
		{"", "large", both, "large"},
		{"", "", both, "small"},
		{"", "", &Harness{DefaultContext: "medium"}, "medium"},
		{"", "", &Harness{}, ""},
		{"", "", nil, ""},
		{"", "large", nil, "large"},
	} {
		if got := ResolveMemorySize(tc.run, tc.context, tc.h); got != tc.want {
			t.Errorf("ResolveMemorySize(%q, %q, %+v) = %q, want %q", tc.run, tc.context, tc.h, got, tc.want)
		}
	}
}
