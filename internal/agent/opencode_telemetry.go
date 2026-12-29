package agent

import (
	"strings"

	"github.com/eyelock/ynh/internal/telemetry"
)

// openCodeTelemetrySettings is what OpenCode is given when the run has a
// relay, under `ynh run` and `ynh agent run` alike. It takes no settings but
// the environment.
//
// The endpoint is the relay's own path for OpenCode, so OpenCode posts to
// /opencode/v1/traces, /logs and /metrics, where ynr keeps only the model
// call (ynr #214). What OpenCode exports otherwise carries the prompt and
// paths under the home folder, with no switch to leave them out. A relay
// without that path answers 404 and stores nothing, so an older ynr needs no
// check.
func openCodeTelemetrySettings(endpoint string) [][2]string {
	return [][2]string{
		{"OTEL_EXPORTER_OTLP_ENDPOINT", endpoint + telemetry.OpenCodeRelayPath},
		// Says the endpoint above is ynh's, not the operator's.
		{telemetry.RelayWiredEnv, endpoint},
		{"OTEL_EXPORTER_OTLP_PROTOCOL", "http/json"},
	}
}

// withOpenCodeRelayEnv returns env with the relay's configuration for
// OpenCode: the OTEL_EXPORTER_OTLP_* variables a harness's env_passthrough
// would otherwise hand to it removed, since a per-signal endpoint would send
// that signal elsewhere, then ynh's settings added.
func withOpenCodeRelayEnv(env []string, endpoint string) []string {
	settings := openCodeTelemetrySettings(endpoint)
	out := make([]string, 0, len(env)+len(settings))
	for _, kv := range env {
		if !strings.HasPrefix(kv, "OTEL_EXPORTER_OTLP_") {
			out = append(out, kv)
		}
	}
	for _, kv := range settings {
		out = append(out, kv[0]+"="+kv[1])
	}
	return out
}
