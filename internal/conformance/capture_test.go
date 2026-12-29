package conformance

import (
	"strings"
	"testing"
)

func TestBind(t *testing.T) {
	b := bindings{}
	if err := b.bind("id=<var:own>,team=a", "id=abc,team=a"); err != nil {
		t.Fatal(err)
	}
	if err := b.bind("<var:own>", "abc"); err != nil {
		t.Errorf("the same value again: %v", err)
	}
	for name, bad := range map[string][2]string{
		"another value for a name": {"<var:own>", "def"},
		"the same value for two":   {"<var:other>", "abc"},
		"another shape":            {"id=<var:more>", "di=xyz"},
	} {
		if err := b.bind(bad[0], bad[1]); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if got := b.fill("<var:own> <var:none>"); got != "abc <var:none>" {
		t.Errorf("fill: %q", got)
	}
}

// Records of the same name pair whichever way makes every capture hold.
func TestCheckCapturedRecords(t *testing.T) {
	rec := func(name, id string) record {
		return record{signal: "event", name: name, attributes: map[string]any{"id": id}}
	}
	want := func(name, v string) ExpectedRecord {
		return ExpectedRecord{Signal: "event", Name: name, Attributes: map[string]any{"id": v}}
	}
	expect := ExpectedTelemetry{Records: []ExpectedRecord{
		want("s", "<var:a>"), want("s", "<var:b>"), want("f", "<var:a>"), want("f", "<var:b>"),
	}}
	got := spool{records: []record{rec("s", "2"), rec("s", "1"), rec("f", "1"), rec("f", "2")}}
	if f := checkTelemetry(expect, got, bindings{}); len(f) != 0 {
		t.Errorf("a consistent pairing: %v", f)
	}
	got.records[3] = rec("f", "1")
	if f := checkTelemetry(expect, got, bindings{}); len(f) != 1 || !strings.Contains(f[0], "<var:") {
		t.Errorf("an inconsistent pairing: %v", f)
	}
	without := ExpectedTelemetry{Without: []string{"<var:unbound>"}}
	if f := checkTelemetry(without, spool{}, bindings{}); len(f) != 1 || !strings.Contains(f[0], "nothing bound") {
		t.Errorf("an unbound capture: %v", f)
	}
}

func TestFakeScripts(t *testing.T) {
	for name, body := range map[string]string{
		"the vendor's output and exit": "  fake_vendor: {stdout: hello, exit: 3}\n  role: cli\n" +
			"  args: ['claude </dev/null; test $? = 3']\n  expect: {result: accepted}\n",
		"a vendor started with no environment": "  role: cli\n  args: ['env -i \"$(command -v claude)\" hi </dev/null']\n" +
			"  expect: {vendor: {started: true, name: claude, prompt_contains: hi}}\n",
		"what the spool held": "  role: cli\n  args: ['echo \"{\\\"resourceSpans\\\":[{\\\"scopeSpans\\\":[{\\\"spans\\\":[{\\\"name\\\":\\\"u\\\"}]}]}]}\" > \"$YNR_SPOOL/a.jsonl\"; claude </dev/null']\n" +
			"  expect: {vendor: {started: true, spooled: [span u], spool_files: 'a[.]jsonl'}}\n",
		"a relay's arguments": "  role: cli\n  args: ['ynr relay --id x=42 </dev/null >/dev/null']\n" +
			"  expect: {relay: {started: true, args: ['--id', 'x=<var:n>']}}\n",
		"no relay":  "  role: cli\n  args: ['ynr info']\n  expect: {relay: {started: false}}\n",
		"ynr info":  "  fake_ynr: {info: '{\"a\": 1}'}\n  role: cli\n  args: ['ynr info']\n  expect: {stdout: {json: {a: 1}}}\n",
		"a refusal": "  fake_ynr: {refuse: '--no'}\n  role: cli\n  args: ['ynr relay --no </dev/null']\n  expect: {exit: 2}\n",
	} {
		if got := runOne(t, CaseTimeout, body); got.Status != StatusPass {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestExpectationsThatFail(t *testing.T) {
	for name, body := range map[string]string{
		"a record the spool did not hold yet": "  role: cli\n  args: ['claude </dev/null']\n  expect: {vendor: {started: true, spooled: [span u]}}\n",
		"no record file to name":              "  role: cli\n  args: ['true']\n  expect: {telemetry: {file_names: '.*'}}\n",
		"a relay that was not started":        "  role: cli\n  args: ['true']\n  expect: {relay: {started: true}}\n",
		"an argument the relay did not get":   "  role: cli\n  args: ['ynr relay </dev/null']\n  expect: {relay: {args: [--spool]}}\n",
	} {
		if got := runOne(t, CaseTimeout, body); got.Status != StatusFail {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestTelemetryOtherFolderAndSetup(t *testing.T) {
	line := "echo \"{\\\"resourceSpans\\\":[{\\\"scopeSpans\\\":[{\\\"spans\\\":[{\\\"name\\\":\\\"u\\\"}]}]}]}\""
	for name, body := range map[string]string{
		"another folder": "  role: cli\n  args: ['mkdir s; " + line + " > s/a.jsonl']\n" +
			"  expect: {telemetry: {spool: '{work}/s', records: [{signal: span, name: u}]}}\n",
		"setup's records kept": "  setup: [{role: cli, args: ['" + line + " > \"$YNR_SPOOL/a.jsonl\"']}]\n" +
			"  role: cli\n  args: ['true']\n  expect: {telemetry: {setup: true, records: [{signal: span, name: u}]}}\n",
	} {
		if got := runOne(t, CaseTimeout, body); got.Status != StatusPass {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
