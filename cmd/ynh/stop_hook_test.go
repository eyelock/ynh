package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

func TestStopHookOutputByVendor(t *testing.T) {
	msg := delegation.StopMessage
	for _, tc := range []struct{ vendor, event, want string }{
		{"claude", stopEventAfterTool, `"hookEventName":"PostToolUse"`},
		{"codex", stopEventAfterTool, `"additionalContext"`},
		{"claude", stopEventBeforePrompt, msg},
		{"copilot", stopEventAfterTool, `{"additionalContext"`},
		{"cursor", stopEventAfterTool, `{"additional_context":`},
	} {
		if got := stopHookOutput(tc.vendor, tc.event, msg); !strings.Contains(got, tc.want) {
			t.Errorf("%s %s: %q lacks %q", tc.vendor, tc.event, got, tc.want)
		}
	}
}

// Cursor's print mode skips before_prompt, so ynh must not add one of its own
// there and then warn about it (ynh #1528). The harness's own hooks stay.
func TestWithStopHooksByVendor(t *testing.T) {
	p := &harness.Harness{Hooks: map[string][]plugin.HookEntry{stopEventBeforePrompt: {{Command: "own"}}}}
	for _, tc := range []struct {
		vendor       string
		beforePrompt int
	}{{"claude", 2}, {"cursor", 1}} {
		got := withStopHooks(p, "ynh", tc.vendor).Hooks
		if len(got[stopEventAfterTool]) != 1 || len(got[stopEventBeforePrompt]) != tc.beforePrompt {
			t.Errorf("%s: hooks %+v", tc.vendor, got)
		}
	}
	if len(p.Hooks[stopEventBeforePrompt]) != 1 || len(p.Hooks[stopEventAfterTool]) != 0 {
		t.Errorf("the harness was changed: %+v", p.Hooks)
	}
}

func TestStopHookSaysNothingUntilAStopIsRequested(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	path := delegation.RecordPath("local/p", t.TempDir(), "dlg-hook")
	rec := &delegation.Record{Handle: "dlg-hook", Parent: "local/p", Status: delegation.StatusRunning}
	b, _ := json.Marshal(rec)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(delegationRecordEnv, path)
	var out bytes.Buffer
	if err := cmdStopHook([]string{"--vendor", "claude", "--event", "before_prompt"}, &out); err != nil || out.Len() != 0 {
		t.Fatalf("before a stop request: %q, %v", out.String(), err)
	}
	now := time.Now()
	if _, err := delegation.Update(path, func(r *delegation.Record) { r.StopRequestedAt = &now }); err != nil {
		t.Fatal(err)
	}
	if err := cmdStopHook([]string{"--vendor", "claude", "--event", "before_prompt"}, &out); err != nil || !strings.Contains(out.String(), "asked you to stop") {
		t.Fatalf("after a stop request: %q, %v", out.String(), err)
	}
	t.Setenv(delegationRecordEnv, "")
	out.Reset()
	if err := cmdStopHook([]string{"--vendor", "claude", "--event", "before_prompt"}, &out); err != nil || out.Len() != 0 {
		t.Fatalf("not a delegate: %q, %v", out.String(), err)
	}
}
