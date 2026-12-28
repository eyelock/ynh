//go:build unix

package main

import (
	"bytes"
	"errors"
	"fmt"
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
	"github.com/eyelock/ynh/internal/presence"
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
	for _, name := range []string{"YNR_SPOOL", telemetry.SessionResourceEnv, "TRACEPARENT", "TRACESTATE", "YNH_LABELS", telemetry.RelayWiredEnv, telemetry.RelaySetupEnv} {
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
	for _, parentVendor := range []string{"claude", "copilot", "opencode"} {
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
				for _, kv := range agent.RunRelayEnv(parentVendor, relay, false) {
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
	for _, kv := range agent.RunRelayEnv("claude", "http://127.0.0.1:41000", false) {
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

// vendorRelayEnv is every variable a relay wiring puts in the environment.
func vendorRelayEnv() []string {
	names := []string{telemetry.RelayWiredEnv, telemetry.RelaySetupEnv, "OTEL_RESOURCE_ATTRIBUTES"}
	for _, v := range []string{"claude", "copilot"} {
		for _, kv := range agent.RunRelayEnv(v, "", false) {
			names = append(names, kv[0])
		}
	}
	return names
}

// wireParentRelay wires a parent run's relay into this process, as `ynh run`
// does before it starts a delegate: a per-launch relay (a stub ynr), or the
// standing endpoint when one is given. It returns the relay's endpoint.
func wireParentRelay(t *testing.T, vendorName, standing, sessionID string) string {
	t.Helper()
	// The wiring uses os.Setenv; registering each name has t restore it.
	for _, name := range vendorRelayEnv() {
		t.Setenv(name, "")
		_ = os.Unsetenv(name)
	}
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "ynh.session.id="+sessionID)
	var stderr bytes.Buffer
	stop, _ := startRunRelay(vendorName, standing == "", standing, sessionID, nil, &stderr)
	t.Cleanup(stop)
	relay := os.Getenv(telemetry.RelayWiredEnv)
	if relay == "" {
		t.Fatalf("the parent wired no relay: %s", stderr.String())
	}
	return relay
}

// A delegate that wires no relay of its own takes the parent's per-launch
// relay out of its vendor's environment: that relay would credit whatever it
// got to the parent (ynr's --resource-attr).
func TestLaunchRecord_NoRelayDropsTheParentsPerLaunchRelay(t *testing.T) {
	const parent = "0123456789abcdef0123456789abcdef"
	cases := []struct {
		name   string
		vendor string
		args   []string
		env    map[string]string
		ynr    string // the delegate's stub ynr, "" to keep the parent's
		spool  bool
	}{
		{name: "relay off", vendor: "claude", spool: true},
		{name: "unsupported vendor", vendor: "cursor", args: []string{"--telemetry-relay"}, spool: true},
		{name: "no spool", vendor: "claude", args: []string{"--telemetry-relay"}},
		{name: "relay fails to start", vendor: "claude", args: []string{"--telemetry-relay"}, ynr: "exit", spool: true},
		{name: "relay off by variable", vendor: "copilot", env: map[string]string{"YNH_TELEMETRY_RELAY": "off"}, spool: true},
	}
	for _, parentVendor := range []string{"claude", "copilot", "opencode"} {
		for _, tc := range cases {
			t.Run(parentVendor+" parent/"+tc.name, func(t *testing.T) {
				launchTelemetryEnv(t, true)
				installStubYnr(t, "serve")
				wireParentRelay(t, parentVendor, "", parent)
				if !tc.spool {
					t.Setenv("YNR_SPOOL", "")
					_ = os.Unsetenv("YNR_SPOOL")
				}
				if tc.ynr != "" {
					installStubYnr(t, tc.ynr)
				}
				for k, v := range tc.env {
					t.Setenv(k, v)
				}
				left := map[string]string{}
				if err := launchWith(t, tc.vendor, func() error {
					for _, name := range vendorRelayEnv() {
						if v, ok := os.LookupEnv(name); ok && name != "OTEL_RESOURCE_ATTRIBUTES" {
							left[name] = v
						}
					}
					return nil
				}, tc.args...); err != nil {
					t.Fatal(err)
				}
				if len(left) != 0 {
					t.Errorf("the parent's relay settings reached the vendor: %v", left)
				}
			})
		}
	}
}

// An endpoint the operator set since the parent wired its relay stays, with
// the vendor's switches, so their endpoint still receives the telemetry.
func TestLaunchRecord_NoRelayKeepsTheOperatorsEndpoint(t *testing.T) {
	launchTelemetryEnv(t, true)
	installStubYnr(t, "serve")
	wireParentRelay(t, "claude", "", "0123456789abcdef0123456789abcdef")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	var endpoint, traces, enabled string
	if err := launchWith(t, "claude", func() error {
		endpoint = os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
		traces = os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")
		enabled = os.Getenv("CLAUDE_CODE_ENABLE_TELEMETRY")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if endpoint != "http://127.0.0.1:1" || traces != "" || enabled != "1" {
		t.Errorf("endpoint %q, traces %q, enabled %q", endpoint, traces, enabled)
	}
}

// An inherited standing relay stamps nothing, so it is left: the delegate's
// vendor records carry the delegate's own session id.
func TestLaunchRecord_NoRelayLeavesAnInheritedStandingRelay(t *testing.T) {
	const parent = "0123456789abcdef0123456789abcdef"
	dir := launchTelemetryEnv(t, true)
	relay := wireParentRelay(t, "claude", "http://127.0.0.1:4318", parent)
	var endpoint, resource string
	if err := launchWith(t, "claude", func() error {
		endpoint = os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
		resource = os.Getenv("OTEL_RESOURCE_ATTRIBUTES")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var id string
	for _, r := range readSpoolRecords(t, dir) {
		if r.name == telemetry.SpanSession {
			id, _ = r.attrs[string(telemetry.AttrSessionID)].(string)
		}
	}
	if endpoint != relay || id == "" || resource != "ynh.session.id="+id {
		t.Errorf("endpoint %q, resource %q, own id %q", endpoint, resource, id)
	}
}

// OTEL_SDK_DISABLED=true leaves an inherited per-launch relay's settings
// untouched.
func TestLaunchRecord_SDKDisabledLeavesTheParentsRelay(t *testing.T) {
	launchTelemetryEnv(t, true)
	installStubYnr(t, "serve")
	relay := wireParentRelay(t, "claude", "", "0123456789abcdef0123456789abcdef")
	t.Setenv("OTEL_SDK_DISABLED", "true")
	var endpoint string
	if err := launchWith(t, "claude", func() error {
		endpoint = os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if endpoint != relay {
		t.Errorf("endpoint %q, want it untouched, %q", endpoint, relay)
	}
}

// A delegate with the relay on, under a parent's per-launch relay, gets a
// relay of its own that stamps its own id, not the parent's.
func TestLaunchRecord_NestedPerLaunchRelayIsTheDelegatesOwn(t *testing.T) {
	const parent = "0123456789abcdef0123456789abcdef"
	for _, parentVendor := range []string{"claude", "copilot", "opencode"} {
		for _, childVendor := range []string{"claude", "copilot"} {
			t.Run(parentVendor+" parent/"+childVendor, func(t *testing.T) {
				dir := launchTelemetryEnv(t, true)
				installStubYnr(t, "serve")
				wireParentRelay(t, parentVendor, "", parent)
				own := installStubYnr(t, "serve")
				var endpoint, setup string
				var args []byte
				if err := launchWith(t, childVendor, func() error {
					endpoint = os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
					setup = os.Getenv(telemetry.RelaySetupEnv)
					own.pidValue(t)
					args, _ = os.ReadFile(own.args)
					return nil
				}, "--telemetry-relay"); err != nil {
					t.Fatal(err)
				}
				var id string
				for _, r := range readSpoolRecords(t, dir) {
					if r.name == telemetry.SpanSession {
						id, _ = r.attrs[string(telemetry.AttrSessionID)].(string)
					}
				}
				if id == "" || !strings.Contains(string(args), "ynh.session.id="+id) || strings.Contains(string(args), parent) {
					t.Errorf("relay arguments %q, own id %q", args, id)
				}
				if endpoint != relayStubEndpoint || setup != telemetry.RelayPerLaunch+":"+childVendor {
					t.Errorf("endpoint %q, setup %q", endpoint, setup)
				}
			})
		}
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

// The session variable carries this launch's own id and labels, replacing
// what was inherited, and is where the parent id comes from when the vendor
// dropped OTEL_RESOURCE_ATTRIBUTES (ynr ADR-006).
func TestLaunchRecord_SessionResourceVariable(t *testing.T) {
	dir := launchTelemetryEnv(t, true)
	parent := "0123456789abcdef0123456789abcdef"
	t.Setenv(telemetry.SessionResourceEnv, "ynh.session.id="+parent+",ynh.label.old=x")
	var got, listed string
	if err := launchWith(t, "claude", func() error {
		got = os.Getenv(telemetry.SessionResourceEnv)
		live, err := presence.List(false)
		if err != nil || len(live) != 1 {
			return fmt.Errorf("presence: %d live sessions, %v", len(live), err)
		}
		listed = live[0].TelemetrySessionID
		return nil
	}, "--label", "wheelhouse:ynw"); err != nil {
		t.Fatal(err)
	}
	var id, parentID string
	for _, r := range readSpoolRecords(t, dir) {
		if r.name == telemetry.SpanSession {
			id, _ = r.attrs[string(telemetry.AttrSessionID)].(string)
			parentID, _ = r.attrs[string(telemetry.AttrSessionParentID)].(string)
		}
	}
	if want := "ynh.session.id=" + id + ",ynh.label.wheelhouse=ynw"; id == "" || got != want {
		t.Errorf("%s = %q, want %q", telemetry.SessionResourceEnv, got, want)
	}
	if listed != id {
		t.Errorf("presence telemetry_session_id %q, want %q", listed, id)
	}
	if parentID != parent {
		t.Errorf("parent_id %q, want %q", parentID, parent)
	}
}

func TestLaunchRecord_NoDestinationRemovesTheSessionVariable(t *testing.T) {
	launchTelemetryEnv(t, false)
	t.Setenv(telemetry.SessionResourceEnv, "ynh.session.id=0123456789abcdef0123456789abcdef")
	if err := launchWith(t, "claude", func() error {
		if v, ok := os.LookupEnv(telemetry.SessionResourceEnv); ok {
			t.Errorf("inherited %s left as %q", telemetry.SessionResourceEnv, v)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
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
		for _, kv := range agent.RunRelayEnv("claude", "", false) {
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

// A delegate is a launch with a parent: its own manifest's labels beat the
// YNH_LABELS it inherited, on its records and for its children. A top-level
// launch keeps YNH_LABELS over the manifest.
func TestLaunchRecord_LabelOrderWithAndWithoutAParent(t *testing.T) {
	for _, tc := range []struct {
		name, resource, record, seat string
	}{
		{"inherited session id", "ynh.session.id=0123456789abcdef0123456789abcdef", "", "review"},
		// Claude Code does not pass OTEL_* to the server that starts a delegate.
		{"delegate with no inherited id", "", "/nowhere/dlg.json", "review"},
		{"top level", "", "", "desk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := launchTelemetryEnv(t, true)
			t.Setenv("OTEL_RESOURCE_ATTRIBUTES", tc.resource)
			t.Setenv("YNH_LABELS", "seat:desk,wheelhouse:w")
			if tc.record != "" {
				t.Setenv(delegationRecordEnv, tc.record)
			}
			work := t.TempDir()
			harnessDir := filepath.Join(work, "h")
			if err := writePluginJSONFile(harnessDir, []byte(`{"name":"h","version":"1","default_vendor":"claude","labels":{"seat":"review"}}`)); err != nil {
				t.Fatal(err)
			}
			t.Chdir(work)
			var child string
			stubLaunch(t, func(string, runArgs) error {
				child = os.Getenv("YNH_LABELS")
				return nil
			})
			if err := cmdRun([]string{harnessDir}); err != nil {
				t.Fatal(err)
			}
			if want := "seat:" + tc.seat + ",wheelhouse:w"; child != want {
				t.Errorf("vendor YNH_LABELS = %q, want %q", child, want)
			}
			resources := spoolResourceAttrs(t, dir)
			if len(resources) == 0 {
				t.Fatal("no records in the spool")
			}
			for _, r := range resources {
				if r["ynh.label.seat"] != tc.seat || r["ynh.label.wheelhouse"] != "w" {
					t.Errorf("resource labels = %v, want seat %s and wheelhouse w", r, tc.seat)
				}
			}
		})
	}
}
