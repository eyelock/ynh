package telemetry

import (
	"os"
	"strings"
)

// RelayWiredEnv is set beside the OTEL_EXPORTER_OTLP_* endpoints ynh itself
// puts in a vendor's environment to point the vendor at a relay, and holds
// the relay's endpoint. A ynh process started inside that session (a
// delegate's `ynh run`, say) inherits both, and must not read ynh's endpoints
// as the operator's.
const RelayWiredEnv = "YNH_TELEMETRY_RELAY_WIRED"

// RelaySetupEnv is set by `ynh run` beside the settings it adds to its own
// environment for a relay, as "<kind>:<vendor>". A ynh process that inherits
// it can take the vendor's settings out again. A per-launch relay
// (RelayPerLaunch) stamps its run's session id on whatever it receives; a
// standing relay (RelayStanding) stamps nothing.
const (
	RelaySetupEnv  = "YNH_TELEMETRY_RELAY_SETUP"
	RelayPerLaunch = "per-launch"
	RelayStanding  = "standing"
)

// EndpointEnv reports whether name is one of the endpoint variables ynh sets
// for a relay.
func EndpointEnv(name string) bool {
	_, ok := wiredEndpoints[name]
	return ok
}

// OpenCodeRelayPath is what ynh appends to the relay's endpoint in
// OTEL_EXPORTER_OTLP_ENDPOINT for OpenCode, which ynr serves apart.
const OpenCodeRelayPath = "/opencode"

// wiredEndpoints are the endpoint variables ynh sets for a relay, each with
// the path it appends to the relay's endpoint.
var wiredEndpoints = map[string]string{
	"OTEL_EXPORTER_OTLP_ENDPOINT":         "",
	"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT":  "/v1/traces",
	"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "/v1/metrics",
	"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":    "/v1/logs",
}

// WiredByYnh reports whether the environment's value of name is an endpoint an
// enclosing ynh set for a relay. A value that differs from what ynh set is the
// operator's, set since.
func WiredByYnh(name string) bool {
	relay := os.Getenv(RelayWiredEnv)
	path, ok := wiredEndpoints[name]
	if !ok || relay == "" {
		return false
	}
	value := strings.TrimSpace(os.Getenv(name))
	// The general endpoint is also wired to OpenCode's own path.
	return value == relay+path || (path == "" && value == relay+OpenCodeRelayPath)
}

// operatorEnv is os.Getenv for the operator's OTLP settings: an endpoint ynh
// wired reads as unset.
func operatorEnv(name string) string {
	if WiredByYnh(name) {
		return ""
	}
	return os.Getenv(name)
}
