package telemetry

import "testing"

// An enclosing ynh's endpoint for OpenCode is ynh's, not the operator's: read
// as the operator's, a nested launch would send its own record to the path
// where the relay keeps only OpenCode's model calls.
func TestWiredByYnh(t *testing.T) {
	const relay = "http://127.0.0.1:4318"
	t.Setenv(RelayWiredEnv, relay)
	for _, tt := range []struct {
		name, value string
		want        bool
	}{
		{"OTEL_EXPORTER_OTLP_ENDPOINT", relay, true},
		{"OTEL_EXPORTER_OTLP_ENDPOINT", relay + OpenCodeRelayPath, true},
		{"OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:9999" + OpenCodeRelayPath, false},
		{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", relay + "/v1/traces", true},
		{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", relay + OpenCodeRelayPath, false},
	} {
		t.Setenv(tt.name, tt.value)
		if got := WiredByYnh(tt.name); got != tt.want {
			t.Errorf("%s=%s: WiredByYnh = %v, want %v", tt.name, tt.value, got, tt.want)
		}
	}
}
