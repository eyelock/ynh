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
)

func TestStopHookOutputByVendor(t *testing.T) {
	msg := delegation.StopMessage
	for _, tc := range []struct{ vendor, event, want string }{
		{"claude", stopEventAfterTool, `"hookEventName":"PostToolUse"`},
		{"codex", stopEventAfterTool, `"additionalContext"`},
		{"claude", stopEventBeforePrompt, msg},
		{"copilot", stopEventAfterTool, `{"additionalContext"`},
		{"cursor", stopEventAfterTool, msg},
	} {
		if got := stopHookOutput(tc.vendor, tc.event, msg); !strings.Contains(got, tc.want) {
			t.Errorf("%s %s: %q lacks %q", tc.vendor, tc.event, got, tc.want)
		}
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
