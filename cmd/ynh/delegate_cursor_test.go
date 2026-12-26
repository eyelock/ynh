package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
)

func TestCursorDelegateRefusalOnlyForCursor(t *testing.T) {
	h := &harness.Harness{Name: "reviewer"}
	why := cursorDelegateRefusal(h, "cursor")
	for _, want := range []string{"Cursor", "parent's folder", "snapshot", "another vendor", "Nothing was started or written"} {
		if !strings.Contains(why, want) {
			t.Errorf("refusal %q does not say %q", why, want)
		}
	}
	if strings.Contains(why, "#1098") || strings.Contains(why, "v0.19.0") {
		t.Errorf("refusal promises a version or cites #1098: %s", why)
	}
	for _, v := range []string{"claude", "codex", "copilot", "opencode"} {
		if got := cursorDelegateRefusal(h, v); got != "" {
			t.Errorf("%s was refused as a Cursor delegate: %s", v, got)
		}
	}
}

func TestDelegateRunStartRefusesACursorDelegateAndWritesNothing(t *testing.T) {
	delegateRunSetup(t, false)
	t.Setenv("YNH_VENDOR", "cursor")
	folder := t.TempDir()
	var out bytes.Buffer
	err := cmdDelegateRunTo([]string{"start", "--parent", "local/parent", "--entry", "0", "--task", "go", "--folder", folder}, &out)
	if err == nil || !strings.Contains(err.Error(), "runs on Cursor") {
		t.Fatalf("want the Cursor refusal, got %v", err)
	}
	if es, _ := os.ReadDir(folder); len(es) != 0 {
		t.Errorf("the parent's folder was written to: %v", es)
	}
	if es, _ := os.ReadDir(delegation.Dir()); len(es) != 0 {
		t.Errorf("a refused start left records behind: %v", es)
	}
	if out.Len() != 0 {
		t.Errorf("a refused start printed a handle: %s", out.String())
	}
}

func TestEndpointLaunchSaysACursorDelegateIsRefused(t *testing.T) {
	parent, store := endpointSetup(t, "a2a")
	t.Setenv("YNH_VENDOR", "cursor")
	var stderr bytes.Buffer
	closeFn, err := openDelegateEndpointsWith(parent, "local/parent", t.TempDir(), &store, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	if !strings.Contains(stderr.String(), "Refused: delegate reviewer runs on Cursor") {
		t.Errorf("the launch line does not say it: %q", stderr.String())
	}
}

func TestTrustShowListsACursorDelegateAsRefused(t *testing.T) {
	parent, _ := endpointSetup(t, "a2a")
	t.Setenv("YNH_VENDOR", "cursor")
	reports := a2aDelegateReports(parent, trustStore{Harnesses: map[string]trustRecord{}})
	if len(reports) != 1 || reports[0].Refusal == "" {
		t.Fatalf("want one delegate with a refusal, got %+v", reports)
	}
	var b bytes.Buffer
	printA2ADelegates(&b, trustStatus{Harness: "local/parent", A2ADelegates: reports})
	if !strings.Contains(b.String(), "REFUSED as a delegate") {
		t.Errorf("trust show text does not say it:\n%s", b.String())
	}
}
