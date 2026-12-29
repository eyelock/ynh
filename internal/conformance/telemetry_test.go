package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/eyelock/ynh/docs/spec"
)

// A span, an event, and a metric exported twice, as ynh's spool exporter
// writes them: one batch per line.
const spoolLines = `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"x"}},{"key":"telemetry.sdk.name","value":{"stringValue":"o"}}]},"scopeSpans":[{"spans":[{"name":"u","attributes":[{"key":"n","value":{"intValue":"0"}},{"key":"l","value":{"arrayValue":{"values":[{"stringValue":"a"},{"boolValue":true}]}}},{"key":"m","value":{"kvlistValue":{"values":[{"key":"k","value":{"doubleValue":1.5}}]}}}]}]}]}]}
{"resourceLogs":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"x"}}]},"scopeLogs":[{"logRecords":[{"eventName":"u.started","body":{"stringValue":"the secret"}}]}]}]}
{"resourceMetrics":[{"resource":{"attributes":[]},"scopeMetrics":[{"metrics":[{"name":"c","sum":{"dataPoints":[{"attributes":[{"key":"v","value":{"stringValue":"pass"}}]}]}}]}]}]}
{"resourceMetrics":[{"resource":{"attributes":[]},"scopeMetrics":[{"metrics":[{"name":"c","sum":{"dataPoints":[{"attributes":[{"key":"v","value":{"stringValue":"pass"}}]}]}}]}]}]}`

const (
	spanRecord   = `{signal: span, name: u, attributes: {n: 0, l: [a, true], m: {k: 1.5}}, resource_attributes: {service.name: x}}`
	eventRecord  = `{signal: event, name: u.started}`
	metricRecord = `{signal: metric, name: c, attributes: {v: pass}}`
)

func TestTelemetryExpectation(t *testing.T) {
	records := func(r ...string) string { return "{records: [" + strings.Join(r, ", ") + "]}" }
	tests := []struct {
		name, want, failure string
	}{
		{"all, in any order", records(metricRecord, eventRecord, spanRecord), ""},
		{"a missing record", records(spanRecord, eventRecord, metricRecord, "{signal: event, name: u.finished}"), "event u.finished: missing"},
		{"an extra attribute", records(strings.Replace(spanRecord, "n: 0, ", "", 1), eventRecord, metricRecord), `span u: attributes: unexpected field "n"`},
		{"a record not expected", records(spanRecord, eventRecord), "metric c: not expected"},
		{"a wrong value", records(strings.Replace(spanRecord, "n: 0", "n: 1", 1), eventRecord, metricRecord), "attributes.n: want 1, got 0"},
		{"a wrong resource", records(strings.Replace(spanRecord, "name: x", "name: y", 1), eventRecord, metricRecord), "resource_attributes.service.name"},
		{"the wrong signal", records(spanRecord, "{signal: span, name: u.started}", metricRecord), "span u.started: missing"},
		{"none", "none", "want no record"},
		{"without, held", "{without: [secret]}", `a record holds "secret"`},
		{"without, a key", "{without: [telemetry.sdk]}", `a record holds "telemetry.sdk"`},
		{"without, not held", "{without: [absent-string]}", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runTelemetry(t, spoolLines, tt.want)
			all := strings.Join(got.Failures, "\n")
			if tt.failure == "" {
				if got.Status != StatusPass {
					t.Errorf("got %s: %s", got.Status, all)
				}
				return
			}
			if got.Status != StatusFail || !strings.Contains(all, tt.failure) {
				t.Errorf("got %s %q, want a failure holding %q", got.Status, all, tt.failure)
			}
		})
	}
}

func TestTelemetrySpool(t *testing.T) {
	if got := runTelemetry(t, "", "none"); got.Status != StatusPass {
		t.Errorf("an empty spool: %+v", got)
	}
	if got := runTelemetry(t, "not json", "none"); got.Status != StatusFail || !strings.Contains(got.Failures[0], "not an OTLP/JSON batch") {
		t.Errorf("a broken line: %+v", got)
	}
	// What setup wrote is not the call's, and a case that expects nothing of
	// its spool is not told of one.
	for name, body := range map[string]string{
		"setup": "  setup: [{role: cli, args: ['echo \"{}\" > \"$YNR_SPOOL/a.jsonl\"; echo x > \"$YNR_SPOOL/b.jsonl\"']}]\n" +
			"  role: cli\n  args: ['true']\n  expect: {telemetry: none}\n",
		"no spool":                "  role: cli\n  args: ['[ -z \"$YNR_SPOOL\" ]']\n  expect: {result: accepted}\n",
		"the case's env wins":     "  env: {YNR_SPOOL: ''}\n  role: cli\n  args: ['[ -z \"$YNR_SPOOL\" ]']\n  expect: {result: accepted, telemetry: none}\n",
		"the spool is taken away": "  role: cli\n  args: ['rmdir \"$YNR_SPOOL\"']\n  expect: {result: accepted, telemetry: none}\n",
		"a path placeholder":      "  role: cli\n  args: ['true']\n  expect: {telemetry: {without: ['{home}']}}\n",
	} {
		if got := runOne(t, CaseTimeout, body); got.Status != StatusPass {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// Every metric kind is a record, so none of them passes `none`.
func TestTelemetryMetricKinds(t *testing.T) {
	for _, kind := range []string{"sum", "gauge", "histogram", "exponentialHistogram", "summary"} {
		line := `{"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"c","` + kind + `":{"dataPoints":[{}]}}]}]}]}`
		got := runTelemetry(t, line, "none")
		if got.Status != StatusFail || !strings.Contains(strings.Join(got.Failures, "\n"), "got metric c") {
			t.Errorf("%s: %+v", kind, got)
		}
	}
}

// The fake ynr stands in for the installed one, so a case that forbids a relay
// does not depend on the machine having it.
func TestFakeRelay(t *testing.T) {
	body := "  role: cli\n  args: ['ynr relay --spool x </dev/null | grep -q http://127.0.0.1:']\n" +
		"  expect: {result: accepted}\n"
	if got := runOne(t, CaseTimeout, body); got.Status != StatusPass {
		t.Errorf("%+v", got)
	}
}

// runTelemetry runs a case whose call writes lines to its spool.
func runTelemetry(t *testing.T, lines, want string) CaseResult {
	t.Helper()
	file := filepath.Join(t.TempDir(), "lines")
	if err := os.WriteFile(file, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	return runOne(t, CaseTimeout, "  role: cli\n  args: ['cp "+file+" \"$YNR_SPOOL/a-1.open.jsonl\"']\n  expect: {telemetry: "+want+"}\n")
}

func TestCheckedByIsElsewhere(t *testing.T) {
	vectors := fstest.MapFS{"telemetry/V-RELAY-1.yaml": {Data: []byte("id: V-RELAY-1\nstatements: ['7.4']\nchecked_by: ynr conformance\n")}}
	report, err := Run(Options{Docs: spec.FS, Vectors: vectors, ID: "telemetry/V-RELAY-1", Implementation: shell(t)})
	if err != nil {
		t.Fatal(err)
	}
	s := report.Specs[0].Statements[0]
	if s.Status != StatusElsewhere || s.Reason != "checked by ynr conformance" || report.Summary != (Summary{Elsewhere: 1}) {
		t.Errorf("got %+v, %+v", s, report.Summary)
	}
}

func TestUntestedVector(t *testing.T) {
	vectors := fstest.MapFS{"telemetry/V-RELAY-2.yaml": {Data: []byte("id: V-RELAY-2\nstatements: ['5.1.2']\nuntested: nothing checks it\n")}}
	report, err := Run(Options{Docs: spec.FS, Vectors: vectors, ID: "telemetry/V-RELAY-2", Implementation: shell(t)})
	if err != nil {
		t.Fatal(err)
	}
	s := report.Specs[0].Statements[0]
	if s.Status != StatusUntested || s.Reason != "nothing checks it" {
		t.Errorf("got %+v", s)
	}
}
