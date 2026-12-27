package delegatemcp

import (
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/a2aserve"
)

// The delegate tool takes a context level, which wins over the parent's entry
// and the delegate's default, and every result says where it came from and
// whether it was applied (ynh #1353).
func TestPerCallContextWinsAndIsReported(t *testing.T) {
	s := newSessionWith(t, setup(t), "", nil, func(o *a2aserve.Options) {
		o.Vendor, o.Context, o.DefaultContext = "claude", "medium", "large"
	})
	started := s.call("delegate_to_reviewer", map[string]any{"task": "echo hi", "context": "small", "wait": 5})
	if started.IsError {
		t.Fatalf("tool error: %s", started.Content[0].Text)
	}
	for _, r := range []Result{started.StructuredContent,
		s.call("delegate_result", map[string]any{"task_id": started.StructuredContent.TaskID}).StructuredContent,
		listed(t, s),
	} {
		if r.Context != "small" || r.ContextFrom != "call" || r.ContextApplied == nil || !*r.ContextApplied {
			t.Errorf("reported %+v, want small from the call, applied", r)
		}
	}
	bad := s.call("delegate_to_reviewer", map[string]any{"task": "echo hi", "context": "huge"})
	if !bad.IsError || !strings.Contains(bad.Content[0].Text, "context") {
		t.Errorf("got %+v, want a context tool error", bad)
	}
}
