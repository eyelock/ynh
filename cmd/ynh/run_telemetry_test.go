package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"reflect"

	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/agent"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/telemetry"
)

func TestStartRunRelay(t *testing.T) {
	saved := [2]time.Duration{relayReadyTimeout, relayStopTimeout}
	t.Cleanup(func() { relayReadyTimeout, relayStopTimeout = saved[0], saved[1] })
	// The stub prints its endpoint at once; the bounds only keep a hung run
	// from hanging the suite, so they are generous for a loaded machine.
	relayReadyTimeout, relayStopTimeout = 30*time.Second, 30*time.Second

	tests := []struct {
		name    string
		backend string
		flag    bool
		env     string // YNH_TELEMETRY_RELAY
		spool   string // "spool", "otlp", "otlp-protobuf"
		started bool
		note    string
	}{
		{name: "copilot with the flag", backend: "copilot", flag: true, spool: "spool", started: true},
		{name: "copilot with the variable", backend: "copilot", env: "1", spool: "spool", started: true},
		{name: "off", backend: "copilot", spool: "spool"},
		{name: "codex with the flag", backend: "codex", flag: true, spool: "spool", started: true},
		{name: "opencode with the flag", backend: "opencode", flag: true, spool: "spool", started: true},
		{name: "cursor is not configured under ynh run", backend: "cursor", flag: true, spool: "spool", note: "does not configure cursor's telemetry"},
		{name: "operator's OTLP", backend: "copilot", flag: true, spool: "otlp", note: "OTEL_EXPORTER_OTLP_* is set"},
		{name: "operator's OTLP over http/protobuf", backend: "copilot", flag: true, spool: "otlp-protobuf", note: "OTEL_EXPORTER_OTLP_* is set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			t.Setenv("YNH_TELEMETRY_RELAY", tt.env)
			// Set in the operator's environment: the relay's settings win.
			t.Setenv("COPILOT_OTEL_FILE_EXPORTER_PATH", "/tmp/elsewhere.jsonl")
			t.Setenv("COPILOT_OTEL_ENABLED", "")
			t.Setenv("OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT", "SPAN_ONLY")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
			stub := installStubYnr(t, "serve")
			switch tt.spool {
			case "spool":
				t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
			case "otlp":
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://collector.example:4318")
			case "otlp-protobuf":
				t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://collector.example:4318")
				t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")
			}

			var stderr bytes.Buffer
			stop, args := startRunRelay(tt.backend, tt.flag, "", "", nil, &stderr)
			if got := stub.started(); got != tt.started {
				t.Fatalf("relay started = %v, want %v (stderr %q)", got, tt.started, stderr.String())
			}
			if tt.started && tt.backend == "codex" {
				// Codex takes its settings as -c overrides and nothing in the environment.
				joined := strings.Join(args, " ")
				for _, w := range []string{relayStubEndpoint + "/v1/traces", relayStubEndpoint + "/v1/metrics", `otel.exporter="none"`, "otel.log_user_prompt=false"} {
					if !strings.Contains(joined, w) {
						t.Errorf("codex args %q lack %q", joined, w)
					}
				}
				if got := os.Getenv("OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT"); got != "SPAN_ONLY" {
					t.Errorf("environment changed for codex: %q", got)
				}
				pid := stub.pidValue(t)
				stop()
				if !gone(pid, 3*time.Second) {
					t.Error("the relay outlived stop")
				}
			} else if tt.started && tt.backend == "opencode" {
				if got, want := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"), relayStubEndpoint+"/opencode"; len(args) != 0 || got != want {
					t.Errorf("args %q, endpoint %q, want none and %q", args, got, want)
				}
				stop()
			} else if tt.started {
				if len(args) != 0 {
					t.Errorf("copilot got arguments %q", args)
				}
				want := map[string]string{
					"COPILOT_OTEL_ENABLED":                       "true",
					"OTEL_EXPORTER_OTLP_ENDPOINT":                relayStubEndpoint,
					"OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT": "NO_CONTENT",
				}
				for k, v := range want {
					if got := os.Getenv(k); got != v {
						t.Errorf("%s = %q, want %q", k, got, v)
					}
				}
				if _, set := os.LookupEnv("COPILOT_OTEL_FILE_EXPORTER_PATH"); set {
					t.Error("COPILOT_OTEL_FILE_EXPORTER_PATH survived")
				}
				pid := stub.pidValue(t)
				stop()
				if !gone(pid, 3*time.Second) {
					t.Error("the relay outlived stop")
				}
			} else {
				stop()
				if len(args) != 0 {
					t.Errorf("arguments without a relay: %q", args)
				}
				if got := os.Getenv("OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT"); got != "SPAN_ONLY" {
					t.Errorf("environment changed without a relay: %q", got)
				}
			}
			if tt.note != "" && !strings.Contains(stderr.String(), tt.note) {
				t.Errorf("stderr %q lacks %q", stderr.String(), tt.note)
			}
			if tt.note == "" && stderr.Len() != 0 {
				t.Errorf("unexpected stderr %q", stderr.String())
			}
		})
	}
}

func TestParseRunArgs_TelemetryRelay(t *testing.T) {
	ra := parseRunArgs([]string{"h", "--telemetry-relay", "-v", "copilot", "--", "go"})
	if !ra.Relay {
		t.Error("--telemetry-relay not parsed")
	}
	for _, a := range ra.VendorArgs {
		if a == "--telemetry-relay" {
			t.Error("--telemetry-relay was forwarded to the vendor")
		}
	}
}

// claudeSettingsOf parses the --settings JSON that `ynh run` hands Claude Code.
func claudeSettingsOf(t *testing.T, args []string) map[string]string {
	t.Helper()
	if len(args) != 2 || args[0] != "--settings" {
		t.Fatalf("claude args = %q, want --settings <json>", args)
	}
	var doc struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal([]byte(args[1]), &doc); err != nil {
		t.Fatalf("--settings is not JSON: %v", err)
	}
	return doc.Env
}

func TestStartRunRelay_Claude(t *testing.T) {
	saved := [2]time.Duration{relayReadyTimeout, relayStopTimeout}
	t.Cleanup(func() { relayReadyTimeout, relayStopTimeout = saved[0], saved[1] })
	relayReadyTimeout, relayStopTimeout = 30*time.Second, 30*time.Second

	setup := func(t *testing.T) stubRelay {
		t.Helper()
		t.Setenv("YNH_HOME", t.TempDir())
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		t.Setenv("YNH_TELEMETRY_RELAY", "")
		t.Setenv("YNH_TELEMETRY_RELAY_ENDPOINT", "")
		// startRunRelay sets variables with os.Setenv; registering each one
		// here has t restore it, so one case does not leak into the next.
		for _, kv := range agent.RunRelayEnv("claude", "", false) {
			t.Setenv(kv[0], "")
		}
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		t.Setenv("OTEL_LOG_USER_PROMPTS", "1") // inherited: content on
		t.Setenv("CLAUDE_CODE_ENABLE_TELEMETRY", "")
		return installStubYnr(t, "serve")
	}

	// Tool details, which name the skill and subagent, are on only behind a
	// relay that says it keeps tool inputs and error strings out.
	for caps, want := range map[string]string{"0.1.0": "0", "0.2.0": "1"} {
		t.Run("tool details with ynr capabilities "+caps, func(t *testing.T) {
			stub := setup(t)
			t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
			t.Setenv("OTEL_LOG_TOOL_DETAILS", "1") // inherited from the operator
			if err := os.WriteFile(filepath.Join(stub.dir, "caps"), []byte(caps), 0o600); err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			stop, args := startRunRelay("claude", true, "", "", nil, &stderr)
			defer stop()
			if got := os.Getenv("OTEL_LOG_TOOL_DETAILS"); got != want {
				t.Errorf("environment: OTEL_LOG_TOOL_DETAILS = %q, want %q (stderr %q)", got, want, stderr.String())
			}
			if got := claudeSettingsOf(t, args)["OTEL_LOG_TOOL_DETAILS"]; got != want {
				t.Errorf("--settings: OTEL_LOG_TOOL_DETAILS = %q, want %q", got, want)
			}
		})
	}

	// An enclosing run's tool details were for its relay: a nested launch
	// that wires none must not hand them to the operator's endpoint.
	t.Run("inherited tool details are dropped beside an operator endpoint", func(t *testing.T) {
		setup(t)
		for _, kv := range agent.RunRelayEnv("claude", relayStubEndpoint, true) {
			t.Setenv(kv[0], kv[1])
		}
		t.Setenv(telemetry.RelaySetupEnv, telemetry.RelayPerLaunch+":claude")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://collector.example:4318")
		stop, _ := startRunRelay("claude", false, "", "", nil, io.Discard)
		defer stop()
		if got, ok := os.LookupEnv("OTEL_LOG_TOOL_DETAILS"); ok {
			t.Errorf("OTEL_LOG_TOOL_DETAILS = %q, want unset", got)
		}
	})

	t.Run("per-launch relay: exact environment and settings, stopped on exit", func(t *testing.T) {
		stub := setup(t)
		t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
		var stderr bytes.Buffer
		stop, args := startRunRelay("claude", true, "", "", nil, &stderr)
		if !stub.started() {
			t.Fatalf("no relay started (stderr %q)", stderr.String())
		}
		want := map[string]string{}
		for _, kv := range agent.RunRelayEnv("claude", relayStubEndpoint, false) {
			want[kv[0]] = kv[1]
		}
		for k, v := range want {
			if got := os.Getenv(k); got != v {
				t.Errorf("%s = %q, want %q", k, got, v)
			}
		}
		if got := os.Getenv("OTEL_LOG_USER_PROMPTS"); got != "0" {
			t.Errorf("inherited OTEL_LOG_USER_PROMPTS survived: %q", got)
		}
		env := claudeSettingsOf(t, args)
		if !reflect.DeepEqual(env, want) {
			t.Errorf("--settings env = %v, want %v", env, want)
		}
		if env["OTEL_EXPORTER_OTLP_ENDPOINT"] != relayStubEndpoint {
			t.Errorf("endpoint = %q", env["OTEL_EXPORTER_OTLP_ENDPOINT"])
		}
		pid := stub.pidValue(t)
		stop()
		if !gone(pid, 3*time.Second) {
			t.Error("the relay outlived stop")
		}
		if stderr.Len() != 0 {
			t.Errorf("unexpected stderr %q", stderr.String())
		}
	})

	t.Run("per-launch relay is given the launch's session id", func(t *testing.T) {
		stub := setup(t)
		t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
		var stderr bytes.Buffer
		stop, _ := startRunRelay("claude", true, "", "5f1c0e9a7b3d4a68b2c9e04d1a7f3b52", nil, &stderr)
		defer stop()
		args, _ := os.ReadFile(stub.args)
		if want := "--resource-attr ynh.session.id=5f1c0e9a7b3d4a68b2c9e04d1a7f3b52"; !strings.Contains(string(args), want) {
			t.Errorf("relay args %q lack %q", args, want)
		}
		if stderr.Len() != 0 {
			t.Errorf("unexpected stderr %q", stderr.String())
		}
	})

	t.Run("older ynr without the option: relay starts without it, one note", func(t *testing.T) {
		setup(t) // isolate the environment; its stub is replaced by the older one
		stub := installStubYnr(t, "old")
		t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
		var stderr bytes.Buffer
		stop, args := startRunRelay("claude", true, "", "abc123", nil, &stderr)
		if len(args) == 0 || os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != relayStubEndpoint {
			t.Fatalf("the run was not pointed at a relay (stderr %q)", stderr.String())
		}
		got, _ := os.ReadFile(stub.args)
		if strings.Contains(string(got), "resource-attr") {
			t.Errorf("the relay that started was given the option: %q", got)
		}
		if n := strings.Count(stderr.String(), "\n"); n != 1 || !strings.Contains(stderr.String(), "ynh.session.id") {
			t.Errorf("want one note naming ynh.session.id, got %q", stderr.String())
		}
		stop()
	})

	t.Run("standing endpoint: no session id, nothing started", func(t *testing.T) {
		stub := setup(t)
		var stderr bytes.Buffer
		stop, _ := startRunRelay("claude", false, "http://127.0.0.1:4318", "abc123", nil, &stderr)
		defer stop()
		if stub.started() {
			t.Error("a relay started for a standing endpoint")
		}
	})

	t.Run("standing endpoint: pointed at it, no relay starts", func(t *testing.T) {
		stub := setup(t)
		t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
		var stderr bytes.Buffer
		stop, args := startRunRelay("claude", false, "http://127.0.0.1:4318", "", nil, &stderr)
		defer stop()
		if stub.started() {
			t.Fatal("a relay started with a standing endpoint")
		}
		if got := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"); got != "http://127.0.0.1:4318" {
			t.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT = %q", got)
		}
		if got := os.Getenv("OTEL_LOG_USER_PROMPTS"); got != "0" {
			t.Errorf("OTEL_LOG_USER_PROMPTS = %q", got)
		}
		if env := claudeSettingsOf(t, args); env["OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"] != "http://127.0.0.1:4318/v1/logs" {
			t.Errorf("logs endpoint = %q", env["OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"])
		}
		if stderr.Len() != 0 {
			t.Errorf("unexpected stderr %q", stderr.String())
		}
	})

	t.Run("standing endpoint from the variable and from config", func(t *testing.T) {
		setup(t)
		t.Setenv(telemetryRelayEndpointEnv, "http://127.0.0.1:5000")
		if got := standingRelayEndpoint("", io.Discard); got != "http://127.0.0.1:5000" {
			t.Errorf("from the variable: %q", got)
		}
		if got := standingRelayEndpoint("http://127.0.0.1:6000", io.Discard); got != "http://127.0.0.1:6000" {
			t.Errorf("the flag must win: %q", got)
		}
		t.Setenv(telemetryRelayEndpointEnv, "")
		cfg := `{"telemetry_relay_endpoint": "http://[::1]:7000"}`
		if err := os.WriteFile(config.ConfigPath(), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := standingRelayEndpoint("", io.Discard); got != "http://[::1]:7000" {
			t.Errorf("from config: %q", got)
		}
	})

	t.Run("a standing endpoint off the loopback is refused", func(t *testing.T) {
		stub := setup(t)
		var stderr bytes.Buffer
		stop, args := startRunRelay("claude", false, "http://collector.example:4318", "", nil, &stderr)
		defer stop()
		if stub.started() || len(args) != 0 {
			t.Errorf("started %v, args %q", stub.started(), args)
		}
		if os.Getenv("OTEL_LOG_USER_PROMPTS") != "1" {
			t.Error("environment changed")
		}
		if !strings.Contains(stderr.String(), "not on a loopback address") {
			t.Errorf("stderr %q", stderr.String())
		}
	})

	t.Run("operator's OTEL_EXPORTER_OTLP_* wins over both routes", func(t *testing.T) {
		for _, tt := range []struct {
			name, endpoint string
			flag           bool
		}{{"relay", "", true}, {"standing", "http://127.0.0.1:4318", false}} {
			t.Run(tt.name, func(t *testing.T) {
				stub := setup(t)
				t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://collector.example:4318")
				var stderr bytes.Buffer
				stop, args := startRunRelay("claude", tt.flag, tt.endpoint, "", nil, &stderr)
				defer stop()
				if stub.started() || len(args) != 0 {
					t.Errorf("started %v, args %q", stub.started(), args)
				}
				if got := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"); got != "http://collector.example:4318" {
					t.Errorf("the operator's endpoint changed: %q", got)
				}
				if os.Getenv("CLAUDE_CODE_ENABLE_TELEMETRY") != "" || os.Getenv("OTEL_LOG_USER_PROMPTS") != "1" {
					t.Error("environment changed")
				}
				if !strings.Contains(stderr.String(), "OTEL_EXPORTER_OTLP_* is set") {
					t.Errorf("stderr %q", stderr.String())
				}
			})
		}
	})

	t.Run("neither: the environment is unchanged and nothing starts", func(t *testing.T) {
		stub := setup(t)
		t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
		before := os.Environ()
		var stderr bytes.Buffer
		stop, args := startRunRelay("claude", false, "", "", nil, &stderr)
		stop()
		if stub.started() || len(args) != 0 || stderr.Len() != 0 {
			t.Errorf("started %v, args %q, stderr %q", stub.started(), args, stderr.String())
		}
		if !reflect.DeepEqual(before, os.Environ()) {
			t.Error("the environment changed")
		}
	})

	t.Run("unsupported vendor with a standing endpoint: a note, no change", func(t *testing.T) {
		setup(t)
		var stderr bytes.Buffer
		stop, args := startRunRelay("cursor", false, "http://127.0.0.1:4318", "", nil, &stderr)
		defer stop()
		if len(args) != 0 || !strings.Contains(stderr.String(), "does not configure cursor's telemetry") {
			t.Errorf("args %q stderr %q", args, stderr.String())
		}
	})
}

func TestParseRunArgs_TelemetryRelayEndpoint(t *testing.T) {
	for _, args := range [][]string{
		{"h", "--telemetry-relay-endpoint", "http://127.0.0.1:4318", "-v", "claude"},
		{"h", "--telemetry-relay-endpoint=http://127.0.0.1:4318", "-v", "claude"},
	} {
		ra := parseRunArgs(args)
		if ra.RelayEndpoint != "http://127.0.0.1:4318" {
			t.Errorf("%q: endpoint = %q", args, ra.RelayEndpoint)
		}
		for _, a := range ra.VendorArgs {
			if strings.Contains(a, "telemetry-relay-endpoint") || a == "http://127.0.0.1:4318" {
				t.Errorf("%q: forwarded %q to the vendor", args, a)
			}
		}
	}
}

// With a real ynr that takes --resource-attr, and ynh on PATH to declare the
// key, a record the vendor sends through the per-launch relay is written to
// the spool carrying the launch's ynh.session.id. It skips without such a ynr:
// CI's pinned ynr (the Dockerfile's YNR_VERSION) must be 0.5.0 or later.
func TestStartRunRelay_RealRelayStampsSessionID(t *testing.T) {
	bin, err := exec.LookPath("ynr")
	if err != nil {
		t.Skip("ynr is not on PATH")
	}
	if out, _ := exec.Command(bin, "relay", "-h").CombinedOutput(); !strings.Contains(string(out), "resource-attr") {
		t.Skip("this ynr has no relay --resource-attr (it needs 0.5.0 or later)")
	}
	if _, err := exec.LookPath("ynh"); err != nil {
		t.Skip("ynh is not on PATH, so ynr cannot read its registry")
	}
	// Isolate from the machine's own ynh config and standing relay endpoint,
	// which would otherwise point the run at a relay that starts nothing.
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("YNH_TELEMETRY_RELAY", "")
	t.Setenv("YNH_TELEMETRY_RELAY_ENDPOINT", "")
	for _, kv := range agent.RunRelayEnv("claude", "", false) {
		t.Setenv(kv[0], "")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	spool := filepath.Join(t.TempDir(), "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YNR_SPOOL", spool)
	const id = "5f1c0e9a7b3d4a68b2c9e04d1a7f3b52"
	var stderr bytes.Buffer
	stop, _ := startRunRelay("claude", true, "", id, nil, &stderr)
	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		t.Fatalf("no relay started: %s", stderr.String())
	}
	now := time.Now().UnixNano()
	body := fmt.Sprintf(`{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"claude-code-stub"}}]},`+
		`"scopeSpans":[{"scope":{"name":"stub"},"spans":[{"traceId":"4bf92f3577b34da6a3ce929d0e0e4736","spanId":"5ca1ab1e5ca1ab1e",`+
		`"name":"claude_code.interaction","kind":1,"startTimeUnixNano":"%d","endTimeUnixNano":"%d"}]}]}]}`, now-1000, now)
	resp, err := http.Post(endpoint+"/v1/traces", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	stop()
	var found bool
	entries, _ := os.ReadDir(spool)
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(spool, e.Name()))
		if strings.Contains(string(data), `"ynh.session.id"`) && strings.Contains(string(data), id) {
			found = true
		}
	}
	if !found {
		t.Errorf("no spool record carries ynh.session.id=%s (stderr %q)", id, stderr.String())
	}
}

// OTEL_SDK_DISABLED=true with a spool present and the relay on: no relay
// starts, no note is written and the environment is untouched.
func TestStartRunRelay_SDKDisabled(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("YNR_SPOOL", filepath.Join(t.TempDir(), "spool"))
	t.Setenv("YNH_TELEMETRY_RELAY", "1")
	t.Setenv("OTEL_SDK_DISABLED", "true")
	t.Setenv("COPILOT_OTEL_FILE_EXPORTER_PATH", "/tmp/elsewhere.jsonl")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "a=b")
	stub := installStubYnr(t, "serve")
	for _, standing := range []string{"", "http://127.0.0.1:4318"} {
		var stderr bytes.Buffer
		stop, args := startRunRelay("copilot", true, standing, "sess", map[string]string{"batch": "x"}, &stderr)
		stop()
		if stub.started() {
			t.Fatalf("standing %q: a relay started", standing)
		}
		if len(args) != 0 || stderr.Len() != 0 {
			t.Errorf("standing %q: args %v, stderr %q; want none", standing, args, stderr.String())
		}
		if got := os.Getenv("COPILOT_OTEL_FILE_EXPORTER_PATH"); got != "/tmp/elsewhere.jsonl" {
			t.Errorf("vendor env changed: %q", got)
		}
		if got := os.Getenv("OTEL_RESOURCE_ATTRIBUTES"); got != "a=b" {
			t.Errorf("OTEL_RESOURCE_ATTRIBUTES changed: %q", got)
		}
	}
}
