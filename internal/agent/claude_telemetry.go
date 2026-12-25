package agent

import (
	"encoding/json"
	"strings"

	"github.com/eyelock/ynh/internal/telemetry"
)

// SupportsTelemetryRelay reports whether ynh knows how to point backend's own
// telemetry at a relay: Claude Code, whose settings were verified against a
// real CLI (ynr ADR-004), Codex, whose -c overrides were verified against
// codex-cli 0.166.0 (codex_telemetry.go), and OpenCode, whose endpoint is the
// relay's own path for it (opencode_telemetry.go). Cursor is unexamined and
// gets nothing.
func SupportsTelemetryRelay(backend string) bool {
	return backend == "claude" || backend == "codex" || backend == "opencode"
}

// withBackendRelayEnv returns env with what backend's relay configuration
// puts in, and takes out of, the worker's environment.
func withBackendRelayEnv(backend string, env []string, endpoint string, toolDetails bool) []string {
	switch backend {
	case "claude":
		return withRelayEnv(env, endpoint, toolDetails)
	case "codex":
		return withCodexRelayEnv(env)
	case "opencode":
		return withOpenCodeRelayEnv(env, endpoint)
	}
	return env
}

// claudeTelemetrySettings is what Claude Code is given when the run has a
// relay: exactly the settings ynr ADR-004 records as verified with Claude
// Code 2.1.289, then every content switch Claude Code documents, forced off
// except as toolDetails says below (ynr ADR-006, rule 10: vendor CLIs run
// with their content options off).
//
// TRACEPARENT is not here: the run's telemetry already gives it to the
// worker whenever telemetry is on.
//
// toolDetails turns on OTEL_LOG_TOOL_DETAILS, which names the skill and
// subagent used and also logs tool inputs and error strings. It is true only
// when the destination is a relay that strips those
// (telemetry.RelayKeepsContentOut).
func claudeTelemetrySettings(endpoint string, toolDetails bool) [][2]string {
	details := "0"
	if toolDetails {
		details = "1"
	}
	return [][2]string{
		{"CLAUDE_CODE_ENABLE_TELEMETRY", "1"},
		// Says the endpoints below are ynh's, not the operator's.
		{telemetry.RelayWiredEnv, endpoint},
		{"OTEL_TRACES_EXPORTER", "otlp"},
		{"OTEL_METRICS_EXPORTER", "otlp"},
		{"OTEL_LOGS_EXPORTER", "otlp"},
		{"OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf"},
		{"OTEL_EXPORTER_OTLP_ENDPOINT", endpoint},
		// Each signal pinned too, with its OTLP/HTTP path: a per-signal
		// endpoint wins over the generic one, so one in the operator's
		// user settings would otherwise send that signal elsewhere.
		{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", endpoint + "/v1/traces"},
		{"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", endpoint + "/v1/metrics"},
		{"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", endpoint + "/v1/logs"},
		// Without it Claude Code sends no spans.
		{"CLAUDE_CODE_ENHANCED_TELEMETRY_BETA", "1"},
		// Content, off. Prompts and the system prompt, and the model's
		// output under detailed tracing.
		{"OTEL_LOG_USER_PROMPTS", "0"},
		// Falls back to OTEL_LOG_USER_PROMPTS when unset; pinned anyway.
		{"OTEL_LOG_ASSISTANT_RESPONSES", "0"},
		// Bash commands, tool arguments and raw error strings, so on only
		// behind a relay that drops them; it names skills and subagents.
		{"OTEL_LOG_TOOL_DETAILS", details},
		// File contents, command output and fetched pages.
		{"OTEL_LOG_TOOL_CONTENT", "0"},
		// Whole Messages API request and response bodies.
		{"OTEL_LOG_RAW_API_BODIES", "0"},
		// The organisation's managed settings, redacted.
		{"OTEL_LOG_MANAGED_SETTINGS", "0"},
		// Detailed beta tracing adds content attributes, and with
		// BETA_TRACING_ENDPOINT sends traces and logs somewhere else.
		{"ENABLE_BETA_TRACING_DETAILED", "0"},
	}
}

// claudeTelemetryOwned reports whether name is a variable the relay's
// configuration owns. Any such variable already in the worker's
// environment, from env_passthrough, is dropped before ynh's are added, so
// a passed-through OTEL_LOG_USER_PROMPTS=1 or a per-signal endpoint cannot
// turn content on or send the telemetry elsewhere.
func claudeTelemetryOwned(name string) bool {
	switch {
	case strings.HasPrefix(name, "OTEL_EXPORTER_OTLP_"),
		strings.HasPrefix(name, "OTEL_LOG_"),
		name == "BETA_TRACING_ENDPOINT",
		name == "ENABLE_ENHANCED_TELEMETRY_BETA":
		return true
	}
	for _, kv := range claudeTelemetrySettings("", false) {
		if kv[0] == name {
			return true
		}
	}
	return false
}

// withRelayEnv returns env with the relay's configuration for Claude Code:
// the variables it owns removed, then its settings added.
func withRelayEnv(env []string, endpoint string, toolDetails bool) []string {
	settings := claudeTelemetrySettings(endpoint, toolDetails)
	out := make([]string, 0, len(env)+len(settings))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !claudeTelemetryOwned(name) {
			out = append(out, kv)
		}
	}
	for _, kv := range settings {
		out = append(out, kv[0]+"="+kv[1])
	}
	return out
}

// claudeSettingsArg is the --settings JSON that carries the same settings.
//
// The environment alone is not enough. Claude Code applies a settings
// file's env block over a variable exported in the environment it was
// started from, so a user's ~/.claude/settings.json could turn prompt
// logging back on or send the telemetry elsewhere. --settings ranks above
// the user, project and local files and below only the organisation's
// managed settings, and its env block applies over the launch environment
// too (code.claude.com/docs/en/settings, "Settings precedence";
// code.claude.com/docs/en/settings-reference, "env").
func claudeSettingsArg(endpoint string, toolDetails bool) string {
	env := map[string]string{}
	for _, kv := range claudeTelemetrySettings(endpoint, toolDetails) {
		env[kv[0]] = kv[1]
	}
	data, _ := json.Marshal(map[string]any{"env": env})
	return string(data)
}
