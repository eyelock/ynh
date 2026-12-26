package agent

import (
	"slices"
	"testing"
)

// Under `ynh run` OpenCode is pointed at the relay's own path, and takes
// nothing on its command line.
func TestRunRelayOpenCode(t *testing.T) {
	if !SupportsRunRelay("opencode") || !SupportsTelemetryRelay("opencode") {
		t.Fatal("opencode is not supported")
	}
	want := [][2]string{
		{"OTEL_EXPORTER_OTLP_ENDPOINT", testRelay + "/opencode"},
		{"YNH_TELEMETRY_RELAY_WIRED", testRelay},
		{"OTEL_EXPORTER_OTLP_PROTOCOL", "http/json"},
	}
	if got := RunRelayEnv("opencode", testRelay, false); !slices.Equal(got, want) {
		t.Errorf("env = %q, want %q", got, want)
	}
	if args := RunRelayArgs("opencode", testRelay, false); len(args) != 0 {
		t.Errorf("args = %q, want none", args)
	}
}

// A harness's passed-through OTLP exporter settings are replaced for
// OpenCode's `ynh agent run` worker; everything else is kept in order.
func TestWithBackendRelayEnv_OpenCode(t *testing.T) {
	in := []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT=https://elsewhere.example",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=https://elsewhere.example/v1/traces",
		"OTEL_RESOURCE_ATTRIBUTES=team=a",
		"TRACEPARENT=00-run",
	}
	got := withBackendRelayEnv("opencode", in, testRelay, false)
	want := []string{
		"OTEL_RESOURCE_ATTRIBUTES=team=a",
		"TRACEPARENT=00-run",
		"OTEL_EXPORTER_OTLP_ENDPOINT=" + testRelay + "/opencode",
		"YNH_TELEMETRY_RELAY_WIRED=" + testRelay,
		"OTEL_EXPORTER_OTLP_PROTOCOL=http/json",
	}
	if !slices.Equal(got, want) {
		t.Errorf("env:\n got %q\nwant %q", got, want)
	}
}
