package conformance

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eyelock/ynh/docs/spec"
)

// The test binary is the program a case links as the fake vendor.
func TestMain(m *testing.M) {
	if FakeVendor() {
		return
	}
	os.Exit(m.Run())
}

// completeSpecs are the specs whose vectors are all written: an untested
// statement of one fails. Each bead that completes a spec's vectors adds it.
var completeSpecs = []string{"marketplace"}

func embeddedVectors(t *testing.T) fs.FS {
	t.Helper()
	sub, err := fs.Sub(spec.FS, "vectors")
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func TestEmbeddedVectorsLoadAndCompleteSpecsStayComplete(t *testing.T) {
	statements := map[string][]Statement{}
	for _, name := range Specs {
		s, err := Statements(spec.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		if len(s) == 0 {
			t.Fatalf("%s: no tagged statements", name)
		}
		statements[name] = s
	}
	vectors, err := LoadVectors(embeddedVectors(t), statements)
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) == 0 {
		t.Fatal("no vectors embedded")
	}
	for _, name := range completeSpecs {
		for _, s := range statements[name] {
			blank := make([]VectorResult, len(vectors))
			for i := range blank {
				blank[i] = VectorResult{Status: StatusPass}
			}
			if statementResult(name, s, vectors, blank).Status == StatusUntested {
				t.Errorf("%s %s has no vector", name, s.ID)
			}
		}
	}
}

func TestStatements(t *testing.T) {
	docs := fstest.MapFS{"x.md": {Data: []byte(strings.Join([]string{
		"# Spec",
		"## 1. Conventions",
		"### 1.1 Vectors",
		"A tag like `[V-EXAMPLE-1]` is not a statement.",
		"## 2. Rules",
		"2.1. A thing MUST. `[V-A-1]`, `[V-B-1]`",
		"2.2. Another, with no tag.",
		"2.3. A rule for readers. `[untestable: a rule for",
		"consumers]`",
		"### 2.4 Heading statement",
		"Text. `[V-C-1]`",
		"## 3. Responses",
		"| `ls` | list | `[V-LS]` |",
		"## 4. Vector index",
		"| `V-A-1` | `[V-A-1]` |",
	}, "\n"))}}
	got, err := Statements(docs, "x")
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"ID":"2.1","Vectors":["V-A-1","V-B-1"],"Untestable":""},` +
		`{"ID":"2.3","Vectors":null,"Untestable":"a rule for consumers"},` +
		`{"ID":"2.4","Vectors":["V-C-1"],"Untestable":""},` +
		`{"ID":"3 ls","Vectors":["V-LS"],"Untestable":""}]`
	data, _ := json.Marshal(got)
	if string(data) != want {
		t.Errorf("got  %s\nwant %s", data, want)
	}
}

func TestExpectations(t *testing.T) {
	str := func(s string) any { return s }
	m := func(k string, v any) map[string]any { return map[string]any{k: v} }
	tests := []struct {
		name  string
		want  any
		got   string
		fails bool
	}{
		{"empty ok", str("empty"), "", false},
		{"empty not", str("empty"), "x", true},
		{"one value ok", str("one_json_value"), "{}\n", false},
		{"two values", str("one_json_value"), "{} {}", true},
		{"not json", str("one_json_value"), "x", true},
		{"json ok", m("json", m("a", 1.0)), `{"a":1}`, false},
		{"json extra field", m("json", m("a", 1.0)), `{"a":1,"b":2}`, true},
		{"json wrong value", m("json", m("a", 1.0)), `{"a":2}`, true},
		{"json array order", m("json", []any{1.0, 2.0}), `[2,1]`, true},
		{"json not an object", m("json", m("a", 1.0)), `[1]`, true},
		{"contains ok", m("contains_json", m("a", []any{2.0})), `{"a":[1,2],"b":0}`, false},
		{"contains needs distinct elements", m("contains_json", []any{1.0, 1.0}), `[1,2]`, true},
		{"contains missing field", m("contains_json", m("c", 1.0)), `{"a":1}`, true},
		{"schema refuses", m("schema", "cli/paths"), `{}`, true},
		{"unknown schema", m("schema", "cli/nope"), `{}`, true},
		{"any needs the field", m("contains_json", m("a", "<any>")), `{}`, true},
		{"any", m("contains_json", m("a", "<any>")), `{"a":null}`, false},
		{"path ok", m("json", "<path>"), `"/a"`, false},
		{"path relative", m("json", "<path>"), `"a"`, true},
		{"path not a string", m("json", "<path>"), `1`, true},
		{"time ok", m("json", "<time>"), `"2026-01-02T03:04:05Z"`, false},
		{"time not utc", m("json", "<time>"), `"2026-01-02T03:04:05+01:00"`, true},
		{"time wrong", m("json", "<time>"), `"yesterday"`, true},
		{"version ok", m("json", "<version>"), `"1.2.3-rc.1"`, false},
		{"version wrong", m("json", "<version>"), `"1.2"`, true},
		{"sha256 ok", m("json", "<sha256>"), `"` + strings.Repeat("a", 64) + `"`, false},
		{"empty array ok", m("contains_json", m("a", "<empty>")), `{"a":[],"b":1}`, false},
		{"empty array not", m("contains_json", m("a", "<empty>")), `{"a":[1]}`, true},
		{"empty array not an array", m("contains_json", m("a", "<empty>")), `{"a":null}`, true},
		{"sha256 short", m("json", "<sha256>"), `"abc"`, true},
		{"uuid ok", m("json", "<uuid>"), `"01234567-89ab-cdef-0123-456789abcdef"`, false},
		{"uuid wrong", m("json", "<uuid>"), `"0123"`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			failures := checkStream("stdout", tt.want, tt.got)
			if (len(failures) > 0) != tt.fails {
				t.Errorf("failures = %v, want fails=%t", failures, tt.fails)
			}
		})
	}
}

// shell is a stub implementation whose cli role runs the case's arguments.
func shell(t *testing.T) Implementation {
	t.Helper()
	var impl Implementation
	err := decodeYAML([]byte(`
name: shell
env: { YNH_HOME: "{home}/.ynh" }
roles:
  cli: [/bin/sh, -c]
`), "conformance-implementation", &impl)
	if err != nil {
		t.Fatal(err)
	}
	return impl
}

// runOne runs one case, written as YAML, against the shell stub.
func runOne(t *testing.T, timeout time.Duration, body string) CaseResult {
	t.Helper()
	var v Vector
	doc := "id: V-T-1\nstatements: ['1.1']\ncases:\n- name: c\n" + body
	if err := decodeYAML([]byte(doc), "conformance-vector", &v); err != nil {
		t.Fatal(err)
	}
	if err := v.Cases[0].check(); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	res, err := runner{impl: shell(t), self: self, timeout: timeout}.runCase(v.Cases[0])
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRunCase(t *testing.T) {
	cli := func(script, expect string) string {
		return "  role: cli\n  args: ['" + script + "']\n  expect: " + expect + "\n"
	}
	tests := []struct {
		name, body, status string
	}{
		{"accepted", cli("true", "{result: accepted}"), StatusPass},
		{"accepted but refused", cli("false", "{result: accepted}"), StatusFail},
		{"refused but accepted", cli("true", "{result: refused}"), StatusFail},
		{"exit", cli("exit 3", "{exit: 3}"), StatusPass},
		{"wrong exit", cli("exit 3", "{exit: 2}"), StatusFail},
		{"stderr", cli("echo x >&2", "{stderr: empty}"), StatusFail},
		{"open met", "  open: D1\n" + cli("true", "{result: accepted}"), StatusOpen},
		{"open not met", "  open: D1\n" + cli("false", "{result: accepted}"), StatusOpen},
		{"file text", cli("printf a > f", "{files: {f: a}}"), StatusPass},
		{"file wrong text", cli("printf b > f", "{files: {f: a}}"), StatusFail},
		{"file missing", cli("true", "{files: {f: a}}"), StatusFail},
		{"file json", cli(`echo "{\"a\":1}" > f`, "{files: {f: {json: {a: 1}}}}"), StatusPass},
		{"file wrong json", cli(`echo "{\"a\":2}" > f`, "{files: {f: {json: {a: 1}}}}"), StatusFail},
		{"file absent", cli("true", "{files: {f: absent}}"), StatusPass},
		{"file not absent", cli("touch f", "{files: {f: absent}}"), StatusFail},
		{"home file", cli(`mkdir -p "$YNH_HOME"; printf a > "$YNH_HOME/f"`, `{files: {"{home}/.ynh/f": a}}`), StatusPass},
		{"vendor env absent", cli("claude", "{vendor: {env: {A: <absent>}}}"), StatusPass},
		{"vendor env not absent", cli("A=1 claude", "{vendor: {env: {A: <absent>}}}"), StatusFail},
		{"vendor", cli(`cd /; A=1 claude "do it"`, "{vendor: {started: true, name: claude, env: {A: '1'}, prompt_contains: do it, cwd: /}}"), StatusPass},
		{"vendor input", cli("echo hello | codex", "{vendor: {name: codex, prompt_contains: hello}}"), StatusPass},
		{"vendor not started", cli("claude --version", "{vendor: {started: false}}"), StatusPass},
		{"vendor started", cli("agent", "{vendor: {started: false}}"), StatusFail},
		{"vendor missing", cli("true", "{vendor: {name: claude}}"), StatusFail},
		{"wrong vendor", cli("copilot", "{vendor: {name: opencode}}"), StatusFail},
		{"vendor wrong env", cli("A=2 claude", "{vendor: {env: {A: '1'}}}"), StatusFail},
		{"vendor unset env", cli("claude", "{vendor: {env: {A: <any>}}}"), StatusFail},
		{"vendor wrong prompt", cli("claude no", "{vendor: {prompt_contains: yes}}"), StatusFail},
		{"vendor wrong cwd", cli("claude", "{vendor: {cwd: /}}"), StatusFail},
		{"setup fails", "  setup: [{role: cli, args: ['false']}]\n" + cli("true", "{result: accepted}"), StatusFail},
		{"setup's vendor is not the call's", "  setup: [{role: cli, args: [claude]}]\n" + cli("true", "{vendor: {started: false}}"), StatusPass},
		{"setup refused", "  setup: [{role: cli, args: ['false'], result: refused}]\n" + cli("true", "{result: accepted}"), StatusPass},
		{"setup not refused", "  setup: [{role: cli, args: ['true'], result: refused}]\n" + cli("true", "{result: accepted}"), StatusFail},
		{"no allow_list", "  repos: {r: [{}]}\n  allow: [r]\n" + cli("true", "{result: accepted}"), StatusUntested},
		{"missing role", "  role: validator\n  expect: {result: accepted}\n", StatusUntested},
		{"fixtures", "  files:\n    a: {base64: aGk=}\n    d/x: {text: '#!/bin/sh', mode: 0755}\n    l: {link: a}\n  env: {E: '{work}'}\n" +
			cli(`[ "$(cat l)" = hi ] && [ -x d/x ] && [ "$E" = "$PWD" ]`, "{result: accepted}"), StatusPass},
		{"repos", "  repos:\n    r:\n    - {files: {a: '1'}, tag: v1}\n    - {files: {a: '2'}}\n" +
			cli(`git clone -q {repo:r} c && git -C c checkout -q {sha:r:1} && [ "$(cat c/a)" = 1 ] && [ "$(git -C c describe --tags)" = v1 ]`, "{result: accepted}"), StatusPass},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runOne(t, CaseTimeout, tt.body)
			if res.Status != tt.status {
				t.Errorf("status = %s %v, want %s", res.Status, res.Failures, tt.status)
			}
		})
	}
}

func TestRunCaseTimesOut(t *testing.T) {
	start := time.Now()
	res := runOne(t, 300*time.Millisecond, "  role: cli\n  args: ['sleep 30 & sleep 30']\n  expect: {result: accepted}\n")
	if res.Status != StatusFail || !strings.Contains(strings.Join(res.Failures, " "), "timed out") {
		t.Errorf("got %+v, want a timeout failure", res)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("the case outlived its limit")
	}
}

func TestCallersEnvironmentDoesNotReachACase(t *testing.T) {
	caller := t.TempDir()
	t.Setenv("HOME", caller)
	t.Setenv("YNH_HOME", filepath.Join(caller, "ynh"))
	t.Setenv("YNH_VENDOR", "codex")
	res := runOne(t, CaseTimeout, `  role: cli
  args: ['[ "$HOME" = "{home}" ] && [ "$YNH_HOME" = "{home}/.ynh" ] && [ -z "$YNH_VENDOR" ]']
  expect: {result: accepted}
`)
	if res.Status != StatusPass {
		t.Errorf("got %+v", res)
	}
}

func TestMalformedVectors(t *testing.T) {
	statements := map[string][]Statement{"marketplace": {{ID: "2.1", Vectors: []string{"V-A-1"}}}}
	good := "id: V-A-1\nstatements: ['2.1']\ncases:\n- {name: c, role: cli, expect: {result: accepted}}\n"
	load := func(path, body string) error {
		_, err := LoadVectors(fstest.MapFS{path: {Data: []byte(body)}}, statements)
		return err
	}
	if err := load("marketplace/V-A-1.yaml", good); err != nil {
		t.Fatal(err)
	}
	bad := map[string][2]string{
		"not yaml":             {"marketplace/V-A-1.yaml", "a: ["},
		"unknown key":          {"marketplace/V-A-1.yaml", good + "extra: 1\n"},
		"no expectation":       {"marketplace/V-A-1.yaml", strings.Replace(good, "expect: {result: accepted}", "expect: {}", 1)},
		"other id":             {"marketplace/V-B-1.yaml", good},
		"unknown spec":         {"nope/V-A-1.yaml", good},
		"not a yaml file":      {"marketplace/V-A-1.json", good},
		"unknown statement":    {"marketplace/V-A-1.yaml", strings.Replace(good, "2.1", "9.9", 1)},
		"path leaving work":    {"marketplace/V-A-1.yaml", strings.Replace(good, "role: cli", "role: cli, files: {../x: a}", 1)},
		"expected path above":  {"marketplace/V-A-1.yaml", strings.Replace(good, "result: accepted", "files: {/etc/passwd: absent}", 1)},
		"unknown schema":       {"marketplace/V-A-1.yaml", strings.Replace(good, "result: accepted", "stdout: {schema: cli/nope}", 1)},
		"unknown on stderr":    {"marketplace/V-A-1.yaml", strings.Replace(good, "result: accepted", "stderr: {schema: cli/nope}", 1)},
		"allow of no repo":     {"marketplace/V-A-1.yaml", strings.Replace(good, "role: cli", "role: cli, allow: [r]", 1)},
		"cases and checked_by": {"marketplace/V-A-1.yaml", good + "checked_by: x\n"},
		"neither":              {"marketplace/V-A-1.yaml", "id: V-A-1\nstatements: ['2.1']\n"},
		"unknown signal":       {"marketplace/V-A-1.yaml", strings.Replace(good, "result: accepted", "telemetry: {records: [{signal: x, name: y}]}", 1)},
		"telemetry word":       {"marketplace/V-A-1.yaml", strings.Replace(good, "result: accepted", "telemetry: some", 1)},
		"repository name":      {"marketplace/V-A-1.yaml", strings.Replace(good, "role: cli", "role: cli, repos: {../r: [{}]}", 1)},
	}
	for name, v := range bad {
		if err := load(v[0], v[1]); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

func TestRunErrors(t *testing.T) {
	base := Options{Docs: spec.FS, Vectors: embeddedVectors(t), Implementation: shell(t)}
	for name, change := range map[string]func(*Options){
		"unknown spec":      func(o *Options) { o.Specs = []string{"nope"} },
		"unknown vector":    func(o *Options) { o.ID = "marketplace/V-NOPE-1" },
		"vector of no spec": func(o *Options) { o.ID, o.Specs = "marketplace/V-SHAPE-1", []string{"telemetry"} },
		"missing program":   func(o *Options) { o.Implementation.Roles["validator"] = []CommandArg{{Words: []string{"/no/such"}}} },
		"no spec documents": func(o *Options) { o.Docs = fstest.MapFS{} },
	} {
		o := base
		o.Implementation = shell(t)
		change(&o)
		if _, err := Run(o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestReportMatchesItsSchema(t *testing.T) {
	report, err := Run(Options{Docs: spec.FS, Vectors: embeddedVectors(t), Implementation: shell(t)})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	sch, err := compileSchema("conformance-report")
	if err != nil {
		t.Fatal(err)
	}
	if err := sch.Validate(v); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltinRunsTheYnhBesideYnd(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ynh"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	impl, err := Builtin(filepath.Join(dir, "ynd"))
	if err != nil {
		t.Fatal(err)
	}
	argv, err := impl.argv(Call{Role: "launcher", With: map[string]string{"harness": "h"}}, func(s string) (string, error) { return s, nil })
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "ynh") + " run local/h"; strings.Join(argv, " ") != want {
		t.Errorf("argv = %v, want %s", argv, want)
	}
	if _, err := impl.argv(Call{Role: "validator"}, nil); err == nil {
		t.Error("a role missing its value built a command")
	}
}

// The built-in roles, run against the real ynh and ynd: a vector that names
// nothing of ynh's validates, installs, builds and launches on every vendor.
func TestBuiltinRolesRunOnEveryVendor(t *testing.T) {
	bin := t.TempDir()
	build := exec.Command("go", "build", "-o", bin+string(os.PathSeparator), "../../cmd/ynh", "../../cmd/ynd")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	impl, err := Builtin(filepath.Join(bin, "ynd"))
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r := runner{impl: impl, self: self, timeout: CaseTimeout}

	text := func(s string) File { return File{Text: &s} }
	// A hook makes the harness one that must be accepted before it runs.
	files := map[string]File{
		"h/.agents/harness/plugin.json": text(`{"name": "h", "version": "0.1.0",
			"hooks": {"before_tool": [{"command": "true"}]}}`),
		"m/.agents/harness/marketplace.json": text(`{"$schema": "https://eyelock.github.io/ynh/schema/marketplace.schema.json",
			"name": "m", "owner": {"name": "vector"}, "harnesses": []}`),
	}
	accepted := Expect{Result: "accepted"}
	install := Call{Role: "installer", With: map[string]string{"path": "{work}/h"}}
	cases := []Case{
		{Name: "validator", Files: files, Call: Call{Role: "validator", With: map[string]string{"path": "{work}/m"}}, Expect: accepted},
		{Name: "installer", Files: files, Call: install, Expect: accepted},
		{Name: "builder", Files: map[string]File{
			".agents/harness/marketplace.json": text(`{"$schema": "https://eyelock.github.io/ynh/schema/marketplace.schema.json",
				"name": "m", "owner": {"name": "vector"}, "harnesses": [], "plugins": [{"name": "h", "source": "./h"}]}`),
			"h/.agents/harness/plugin.json": files["h/.agents/harness/plugin.json"],
		}, Call: Call{Role: "builder"}, Expect: accepted},
		{Name: "cli", Call: Call{Role: "cli", Args: []string{"version"}}, Expect: accepted},
	}
	for vendor := range vendorPrograms {
		cases = append(cases, Case{
			Name: "launcher " + vendor, Files: files, Setup: []Call{install},
			Call:   Call{Role: "launcher", With: map[string]string{"harness": "h", "vendor": vendor}},
			Expect: Expect{Result: "accepted", Vendor: &ExpectedVendor{Name: vendor}},
		})
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got, err := r.runCase(c)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != StatusPass {
				t.Errorf("status %s: %v", got.Status, got.Failures)
			}
		})
	}
}

// allow writes the repositories' directories, and an empty list as [] rather
// than null, which would configure no list at all.
func TestAllowList(t *testing.T) {
	impl := shell(t)
	impl.AllowList = &AllowList{File: "{home}/a/list", Content: "allow={allow}"}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct{ allow, script string }{
		"named": {"[r]", `grep -q "allow=\\[\".*/repos/r\"\\]" "$HOME/a/list"`},
		"none":  {"[]", `[ "$(cat "$HOME/a/list")" = "allow=[]" ]`},
	} {
		t.Run(name, func(t *testing.T) {
			var v Vector
			doc := "id: V-T-1\nstatements: ['1.1']\ncases:\n- name: c\n  repos: {r: [{}]}\n  allow: " + tt.allow +
				"\n  role: cli\n  args: ['" + tt.script + "']\n  expect: {result: accepted}\n"
			if err := decodeYAML([]byte(doc), "conformance-vector", &v); err != nil {
				t.Fatal(err)
			}
			res, err := runner{impl: impl, self: self, timeout: CaseTimeout}.runCase(v.Cases[0])
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != StatusPass {
				t.Errorf("got %+v", res)
			}
		})
	}
}
