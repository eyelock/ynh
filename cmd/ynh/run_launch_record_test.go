//go:build unix

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/eyelock/ynh/internal/agent"
	"github.com/eyelock/ynh/internal/telemetry"
	"github.com/eyelock/ynh/internal/vendor"
)

// launchTelemetryEnv makes the process's telemetry environment empty, then
// gives the test a spool folder when spool is true.
func launchTelemetryEnv(t *testing.T, spool bool) string {
	t.Helper()
	isolateRun(t)
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "OTEL_") {
			t.Setenv(name, "")
			_ = os.Unsetenv(name)
		}
	}
	for _, name := range []string{"YNR_SPOOL", "TRACEPARENT", "TRACESTATE", "YNH_LABELS", telemetry.RelayWiredEnv} {
		t.Setenv(name, "")
		_ = os.Unsetenv(name)
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if !spool {
		return ""
	}
	dir := filepath.Join(t.TempDir(), "spool")
	t.Setenv("YNR_SPOOL", dir)
	return dir
}

// launchWith runs `ynh run` on a throwaway harness with the vendor launch
// replaced by fn, and returns what cmdRun returned.
func launchWith(t *testing.T, vendorName string, fn func() error, extra ...string) error {
	t.Helper()
	work := t.TempDir()
	harnessDir := filepath.Join(work, "h")
	writeSkillHarness(t, harnessDir, "h")
	t.Chdir(work)
	// A vendor that needs project symlinks asks before planting them; give the
	// consent once, as a user would. It is not a launch and records nothing.
	if vendorName == "codex" || vendorName == "cursor" {
		if err := cmdRun([]string{harnessDir, "-v", vendorName, "--install"}); err != nil {
			t.Fatalf("--install: %v", err)
		}
	}
	stubLaunch(t, func(string, runArgs) error { return fn() })
	return cmdRun(append([]string{harnessDir, "-v", vendorName}, extra...))
}

func TestLaunchRecord_Outcomes(t *testing.T) {
	cases := []struct {
		name    string
		launch  error
		outcome string
		code    int64
		signal  string
		ok      bool
	}{
		{"exits 0", nil, telemetry.SessionOutcomeExited, 0, "", true},
		{"exits non-zero", &vendor.ExitError{Code: 3}, telemetry.SessionOutcomeFailed, 3, "", false},
		{"exits 130 by itself", &vendor.ExitError{Code: 130}, telemetry.SessionOutcomeFailed, 130, "", false},
		{"killed by a signal", &vendor.ExitError{Code: 128 + int(syscall.SIGTERM), Signal: syscall.SIGTERM}, telemetry.SessionOutcomeSignalled, 143, "SIGTERM", false},
		{"refused before the vendor starts", errors.New("resume: not supported"), telemetry.SessionOutcomeRefused, 1, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := launchTelemetryEnv(t, true)
			_ = launchWith(t, "claude", func() error { return tc.launch })
			recs := readSpoolRecords(t, dir)
			var started, finished, span *spoolRecord
			for i := range recs {
				switch {
				case recs[i].name == telemetry.EventSessionStarted:
					started = &recs[i]
				case recs[i].name == telemetry.EventSessionFinished:
					finished = &recs[i]
				case recs[i].name == telemetry.SpanSession:
					span = &recs[i]
				case strings.HasPrefix(recs[i].name, "ynh.run"):
					t.Errorf("ynh run wrote %s, which is agent run's alone", recs[i].name)
				}
			}
			if started == nil || finished == nil || span == nil {
				t.Fatalf("started %v, finished %v, span %v in %+v", started != nil, finished != nil, span != nil, recs)
			}
			id, _ := started.attrs[string(telemetry.AttrSessionID)].(string)
			if len(id) != 32 {
				t.Errorf("ynh.session.id = %q", id)
			}
			for _, r := range []*spoolRecord{finished, span} {
				if r.attrs[string(telemetry.AttrSessionID)] != id {
					t.Errorf("%s: session id %v, want %s", r.name, r.attrs[string(telemetry.AttrSessionID)], id)
				}
				if r.attrs[string(telemetry.AttrSessionOutcome)] != tc.outcome {
					t.Errorf("%s: outcome %v, want %s", r.name, r.attrs[string(telemetry.AttrSessionOutcome)], tc.outcome)
				}
				if got, _ := r.attrs[string(telemetry.AttrProcessExitCode)].(string); got != strconv.FormatInt(tc.code, 10) {
					t.Errorf("%s: exit code %v, want %d", r.name, r.attrs[string(telemetry.AttrProcessExitCode)], tc.code)
				}
				sig, _ := r.attrs[string(telemetry.AttrSessionSignal)].(string)
				if sig != tc.signal {
					t.Errorf("%s: signal %q, want %q", r.name, sig, tc.signal)
				}
				if r.attrs[string(telemetry.AttrSessionVendor)] != "claude" {
					t.Errorf("%s: vendor %v", r.name, r.attrs[string(telemetry.AttrSessionVendor)])
				}
			}
			if started.attrs[string(telemetry.AttrSessionOutcome)] != nil {
				t.Error("the started event carries an outcome")
			}
			for _, r := range recs {
				for k := range r.attrs {
					if strings.Contains(k, "token") || strings.Contains(k, "cost") || strings.Contains(k, "path") {
						t.Errorf("%s carries %s: no tokens, cost or paths on a launch", r.name, k)
					}
				}
			}
		})
	}
}

func TestLaunchRecord_VendorEnvironment(t *testing.T) {
	dir := launchTelemetryEnv(t, true)
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=dev")
	var traceparent, resource, tracestate string
	if err := launchWith(t, "claude", func() error {
		traceparent, resource, tracestate = os.Getenv("TRACEPARENT"), os.Getenv("OTEL_RESOURCE_ATTRIBUTES"), os.Getenv("TRACESTATE")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	recs := readSpoolRecords(t, dir)
	var span *spoolRecord
	for i := range recs {
		if recs[i].name == telemetry.SpanSession {
			span = &recs[i]
		}
	}
	if span == nil {
		t.Fatal("no ynh.session span")
	}
	id, _ := span.attrs[string(telemetry.AttrSessionID)].(string)
	// 00-<trace id>-<span id>-<flags>: the span id is the session span's.
	parts := strings.Split(traceparent, "-")
	if len(parts) != 4 || parts[1] != span.traceID || parts[2] != span.spanID {
		t.Errorf("TRACEPARENT = %q, want trace %s span %s", traceparent, span.traceID, span.spanID)
	}
	if tracestate != "" {
		t.Errorf("TRACESTATE = %q, want none", tracestate)
	}
	if want := "deployment.environment.name=dev,ynh.session.id=" + id; resource != want {
		t.Errorf("OTEL_RESOURCE_ATTRIBUTES = %q, want %q", resource, want)
	}
}

// A launch inside another ynh launch (a nested run, or a delegate, which is
// a `ynh run` the parent starts) inherits the parent's ynh.session.id in
// OTEL_RESOURCE_ATTRIBUTES. The whole launch records it as parent_id, on the
// span and both events, and hands the vendor its own id, not the parent's.
func TestLaunchRecord_RecordsTheParentSession(t *testing.T) {
	const parent = "0123456789abcdef0123456789abcdef"
	dir := launchTelemetryEnv(t, true)
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=dev,ynh.session.id="+parent)
	var resource string
	if err := launchWith(t, "claude", func() error {
		resource = os.Getenv("OTEL_RESOURCE_ATTRIBUTES")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var id string
	for _, r := range readSpoolRecords(t, dir) {
		switch r.name {
		case telemetry.EventSessionStarted, telemetry.EventSessionFinished, telemetry.SpanSession:
		default:
			continue
		}
		seen[r.name] = true
		if got := r.attrs[string(telemetry.AttrSessionParentID)]; got != parent {
			t.Errorf("%s: parent_id %v, want %s", r.name, got, parent)
		}
		own, _ := r.attrs[string(telemetry.AttrSessionID)].(string)
		if own == "" || own == parent {
			t.Errorf("%s: own session id %q", r.name, own)
		}
		if id != "" && own != id {
			t.Errorf("%s: session id %q, want %q", r.name, own, id)
		}
		id = own
	}
	for _, n := range []string{telemetry.EventSessionStarted, telemetry.EventSessionFinished, telemetry.SpanSession} {
		if !seen[n] {
			t.Errorf("no %s record", n)
		}
	}
	if want := "deployment.environment.name=dev,ynh.session.id=" + id; resource != want {
		t.Errorf("vendor OTEL_RESOURCE_ATTRIBUTES = %q, want %q", resource, want)
	}
}

// A delegate inherits the environment of a session ynh pointed at a relay.
// The relay's endpoints are ynh's, so its record goes where an interactive
// launch's would (here the spool); an endpoint the operator set, even in that
// session, is still theirs.
func TestLaunchRecord_ParentRelaySettingsAreNotTheOperators(t *testing.T) {
	for _, parentVendor := range []string{"claude", "copilot"} {
		for _, operators := range []bool{false, true} {
			name := parentVendor + "/ynh's endpoints"
			if operators {
				name = parentVendor + "/operator's endpoint"
			}
			t.Run(name, func(t *testing.T) {
				dir := launchTelemetryEnv(t, true)
				var relayPosts, operatorPosts atomic.Int32
				count := func(n *atomic.Int32) string {
					srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { n.Add(1) }))
					t.Cleanup(srv.Close)
					return srv.URL
				}
				relay := count(&relayPosts)
				for _, kv := range agent.RunRelayEnv(parentVendor, relay) {
					t.Setenv(kv[0], kv[1])
				}
				if operators {
					t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", count(&operatorPosts))
				}
				const parent = "0123456789abcdef0123456789abcdef"
				t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "ynh.session.id="+parent)
				if err := launchWith(t, "claude", func() error { return nil }); err != nil {
					t.Fatal(err)
				}
				if relayPosts.Load() != 0 {
					t.Errorf("%d posts to the parent's relay", relayPosts.Load())
				}
				if operators {
					if operatorPosts.Load() == 0 {
						t.Error("nothing posted to the operator's endpoint")
					}
					return
				}
				seen := map[string]bool{}
				for _, r := range readSpoolRecords(t, dir) {
					seen[r.name] = true
					if r.name == telemetry.EventSessionStarted && r.attrs[string(telemetry.AttrSessionParentID)] != parent {
						t.Errorf("parent_id %v", r.attrs[string(telemetry.AttrSessionParentID)])
					}
				}
				for _, n := range []string{telemetry.EventSessionStarted, telemetry.EventSessionFinished} {
					if !seen[n] {
						t.Errorf("no %s record in the spool", n)
					}
				}
			})
		}
	}
}

// A nested run that wires its own vendor removes the enclosing run's relay
// endpoints it does not overwrite, which would otherwise no longer match the
// marker and read as the operator's to anything started under it.
func TestLaunchRecord_NestedWiringDropsTheParentsEndpoints(t *testing.T) {
	launchTelemetryEnv(t, true)
	for _, kv := range agent.RunRelayEnv("claude", "http://127.0.0.1:41000") {
		t.Setenv(kv[0], kv[1])
	}
	var traces, endpoint string
	if err := launchWith(t, "copilot", func() error {
		traces, endpoint = os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"), os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
		return nil
	}, "--telemetry-relay-endpoint", "http://127.0.0.1:42000"); err != nil {
		t.Fatal(err)
	}
	if traces != "" || endpoint != "http://127.0.0.1:42000" {
		t.Errorf("traces endpoint %q, endpoint %q", traces, endpoint)
	}
}

func TestLaunchRecord_TopLevelHasNoParentSession(t *testing.T) {
	dir := launchTelemetryEnv(t, true)
	if err := launchWith(t, "claude", func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	for _, r := range readSpoolRecords(t, dir) {
		if _, ok := r.attrs[string(telemetry.AttrSessionParentID)]; ok {
			t.Errorf("%s carries a parent_id on a top-level launch", r.name)
		}
	}
}

func TestLaunchRecord_JoinsTheTraceItIsGiven(t *testing.T) {
	dir := launchTelemetryEnv(t, true)
	t.Setenv("TRACEPARENT", testTraceParent)
	if err := launchWith(t, "claude", func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	for _, r := range readSpoolRecords(t, dir) {
		if r.name == telemetry.SpanSession {
			if r.traceID != "4bf92f3577b34da6a3ce929d0e0e4736" || r.parentID != "00f067aa0ba902b7" {
				t.Errorf("session span trace %s parent %s", r.traceID, r.parentID)
			}
			return
		}
	}
	t.Fatal("no ynh.session span")
}

func TestLaunchRecord_EveryVendorIsRecorded(t *testing.T) {
	for _, v := range []string{"claude", "codex", "cursor", "copilot", "opencode"} {
		t.Run(v, func(t *testing.T) {
			dir := launchTelemetryEnv(t, true)
			if err := launchWith(t, v, func() error { return nil }); err != nil {
				t.Fatal(err)
			}
			for _, r := range readSpoolRecords(t, dir) {
				if r.name == telemetry.SpanSession {
					if r.attrs[string(telemetry.AttrSessionVendor)] != v {
						t.Errorf("vendor %v, want %s", r.attrs[string(telemetry.AttrSessionVendor)], v)
					}
					return
				}
			}
			t.Fatal("no ynh.session span")
		})
	}
}

// With no destination, ynh run writes nothing and the vendor's environment is
// exactly what it was, an operator's ynh.label.* in OTEL_RESOURCE_ATTRIBUTES
// included.
func TestLaunchRecord_NoDestinationLeavesTheEnvironmentAlone(t *testing.T) {
	launchTelemetryEnv(t, false)
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "ynh.label.site=lab,deployment.environment.name=dev")
	before := os.Environ()
	var during []string
	if err := launchWith(t, "claude", func() error {
		during = os.Environ()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(before)
	slices.Sort(during)
	// The run's own variables are not telemetry's; compare without them.
	drop := func(env []string) []string {
		var out []string
		for _, kv := range env {
			if strings.HasPrefix(kv, "YNH_") || strings.HasPrefix(kv, "PWD=") {
				continue
			}
			out = append(out, kv)
		}
		return out
	}
	if !slices.Equal(drop(before), drop(during)) {
		t.Errorf("the vendor's environment changed:\nbefore %v\nduring %v", drop(before), drop(during))
	}
}

func TestLaunchOutcome(t *testing.T) {
	if o, c, _ := launchOutcome(errors.New("x"), true); o != telemetry.SessionOutcomeFailed || c != 1 {
		t.Errorf("an error after the vendor started = %s %d", o, c)
	}
	if o, c, _ := launchOutcome(errors.New("x"), false); o != telemetry.SessionOutcomeRefused || c != 1 {
		t.Errorf("an error before it started = %s %d", o, c)
	}
}

// A relay endpoint wires Claude Code's own telemetry, and the run's labels
// then ride on its OTEL_RESOURCE_ATTRIBUTES as ynh.label.<key>, percent-encoded,
// beside what the operator had; with no endpoint the variable is untouched.
func TestLaunchRecord_LabelsOnTheVendorsResource(t *testing.T) {
	run := func(t *testing.T, extra ...string) string {
		t.Helper()
		launchTelemetryEnv(t, false)
		t.Setenv(telemetryRelayEndpointEnv, "")
		// The relay wiring sets these with os.Setenv; registering each has t
		// restore it, so this does not leak into the next test.
		for _, kv := range agent.RunRelayEnv("claude", "") {
			t.Setenv(kv[0], "")
		}
		t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=dev,ynh.label.site=lab")
		var got string
		if err := launchWith(t, "claude", func() error {
			got = os.Getenv("OTEL_RESOURCE_ATTRIBUTES")
			return nil
		}, extra...); err != nil {
			t.Fatal(err)
		}
		return got
	}
	t.Run("endpoint set", func(t *testing.T) {
		got := run(t, "--telemetry-relay-endpoint", "http://127.0.0.1:4318",
			"--label", "wheelhouse:ynw", "--label", "batch:a/b#1")
		const want = "deployment.environment.name=dev,ynh.label.batch=a%2Fb%231,ynh.label.wheelhouse=ynw"
		if got != want {
			t.Errorf("OTEL_RESOURCE_ATTRIBUTES = %q, want %q", got, want)
		}
	})
	t.Run("no endpoint", func(t *testing.T) {
		got := run(t, "--label", "wheelhouse:ynw")
		if want := "deployment.environment.name=dev,ynh.label.site=lab"; got != want {
			t.Errorf("OTEL_RESOURCE_ATTRIBUTES = %q, want it as it was, %q", got, want)
		}
	})
}
