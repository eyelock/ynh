package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/gate"
)

const baselineReadHarness = `{
  "name": "blr", "version": "0.1.0", "default_vendor": "claude",
  "sensors": {
    "lint":  {"tolerance": "blocking",
              "source": {"command": "printf 'a.go:1: unused x\\nb.go:3: shadowed\\n'; exit 1"},
              "output": {"format": "text"}},
    "clean": {"tolerance": "blocking", "source": {"command": "exit 0"}, "output": {"format": "text"}}
  }
}`

func baselineFixture(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	t.Setenv("CI", "")
	t.Setenv("YNH_AGENT_SESSION", "")
	installTrustedTestHarness(t, home, "blr", baselineReadHarness)
	work := t.TempDir()
	if err := cmdCheck([]string{"local/blr", "--cwd", work, "--update-baseline"}, io.Discard, io.Discard); err != nil {
		t.Fatalf("recording the baseline: %v", err)
	}
	return work
}

func readBaseline(t *testing.T, work string, extra ...string) gate.BaselineReport {
	t.Helper()
	var out bytes.Buffer
	args := append([]string{"local/blr", "--cwd", work, "--format", "json"}, extra...)
	if err := cmdBaseline(args, &out, io.Discard); err != nil {
		t.Fatalf("cmdBaseline: %v", err)
	}
	var env gate.BaselineReport
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("decoding: %v\n%s", err, out.String())
	}
	return env
}

// The ratchet had no read surface at all: learning what it forgave meant
// reading the JSON by hand.
func TestBaseline_ReportsRecordedDebt(t *testing.T) {
	env := readBaseline(t, baselineFixture(t))
	if env.Summary.Total != 2 || env.Summary.Recorded != 1 || env.Summary.Unrecorded != 1 {
		t.Errorf("summary = %+v", env.Summary)
	}
	if env.Summary.Forgiven != 2 {
		t.Errorf("forgiven = %d, want 2", env.Summary.Forgiven)
	}
	byName := map[string]gate.BaselineSensor{}
	for _, s := range env.Sensors {
		byName[s.Name] = s
	}
	// A sensor absent from the baseline was passing when it was taken. That is
	// different from one recording zero, and collapsing them would hide it.
	if byName["clean"].Recorded {
		t.Error("a passing sensor forgives nothing and must not read as recorded")
	}
	if !byName["lint"].Recorded || byName["lint"].RecordedAt == "" {
		t.Errorf("lint = %+v, want recorded with a timestamp", byName["lint"])
	}
}

// The point of the command: a fingerprint cannot be reversed, but current
// output can be hashed and matched — which turns twelve hex characters into
// the finding it forgives.
func TestBaseline_ExplainResolvesFingerprintsToFindings(t *testing.T) {
	work := baselineFixture(t)

	plain := readBaseline(t, work)
	for _, s := range plain.Sensors {
		if len(s.Findings) != 0 {
			t.Errorf("%s: findings present without --explain — that costs a sensor run", s.Name)
		}
	}

	explained := readBaseline(t, work, "--explain")
	var lint gate.BaselineSensor
	for _, s := range explained.Sensors {
		if s.Name == "lint" {
			lint = s
		}
	}
	if len(lint.Findings) != 2 {
		t.Fatalf("findings = %v, want the 2 lines the hashes forgive", lint.Findings)
	}
	joined := strings.Join(lint.Findings, "\n")
	for _, want := range []string{"unused x", "shadowed"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %v", want, lint.Findings)
		}
	}
}

func TestBaseline_RequiresAHarness(t *testing.T) {
	if err := cmdBaseline([]string{"--format", "json"}, io.Discard, io.Discard); err == nil {
		t.Error("a harness name is required")
	}
}

// `ynh baseline --explain` runs the harness's sensors, so it passes the trust gate first: a harness
// whose sensor changed since it was accepted runs nothing (ynh #1058).
func TestBaselineExplainRefusesAnUnacceptedHarness(t *testing.T) {
	work := baselineFixture(t)
	marker := filepath.Join(t.TempDir(), "ran")
	changed := strings.Replace(baselineReadHarness, "printf 'a.go:1: unused x", "touch "+marker+"; printf 'a.go:1: unused x", 1)
	installListTestHarness(t, os.Getenv("YNH_HOME"), "blr", changed)

	// Without --explain nothing runs, so nothing is refused.
	if err := cmdBaseline([]string{"local/blr", "--cwd", work, "--format", "json"}, io.Discard, io.Discard); err != nil {
		t.Fatalf("reading the baseline needs no gate: %v", err)
	}
	var errb bytes.Buffer
	err := cmdBaseline([]string{"local/blr", "--cwd", work, "--explain", "--format", "json"}, io.Discard, &errb)
	if err == nil || !strings.Contains(errb.String(), "untrusted") {
		t.Fatalf("--explain must be refused as untrusted, got %v\n%s", err, errb.String())
	}
	if _, serr := os.Stat(marker); serr == nil {
		t.Error("the unaccepted harness's sensor ran")
	}
}

// A harness that cannot be loaded is refused, never waved through: check, sensors run and baseline
// --explain run nothing for a folder whose manifest does not load (ynh #1058).
func TestGatedCommandsFailClosedWhenTheHarnessCannotBeLoaded(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	// Valid JSON that is not a harness the loader accepts: a sensor command that would touch the marker.
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{"name":"bad","sensors":{"s":{"source":{"command":"touch `+marker+`"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"check", dir},
		{"sensors", "run", dir, "s"},
		{"baseline", dir, "--explain"},
	} {
		var out, errb bytes.Buffer
		var err error
		switch args[0] {
		case "check":
			err = cmdCheck(args[1:], &out, &errb)
		case "sensors":
			err = cmdSensors(args[1:])
		default:
			err = cmdBaseline(args[1:], &out, &errb)
		}
		if err == nil {
			t.Errorf("ynh %s of a harness that cannot be loaded must fail", strings.Join(args, " "))
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a sensor ran for a harness that could not be loaded")
	}
}

// baselineFolder writes the fixture harness as a folder and returns its path.
func baselineFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, ".agents/harness")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(baselineReadHarness), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// `ynh baseline` takes a folder as `ynh check` does, and reports the same as for the installed
// harness, in JSON and text, with and without --explain (ynh #1082).
func TestBaseline_AcceptsAFolder(t *testing.T) {
	work := baselineFixture(t)
	folder := baselineFolder(t)

	for _, extra := range [][]string{nil, {"--explain"}} {
		for _, format := range []string{"json", "text"} {
			run := func(ref string) string {
				var out bytes.Buffer
				args := append([]string{ref, "--cwd", work, "--format", format}, extra...)
				if err := cmdBaseline(args, &out, io.Discard); err != nil {
					t.Fatalf("cmdBaseline(%v): %v", args, err)
				}
				return out.String()
			}
			installed, fromFolder := run("local/blr"), run(folder)
			if installed != fromFolder {
				t.Errorf("%s %v: folder report differs from the installed one\ninstalled:\n%s\nfolder:\n%s",
					format, extra, installed, fromFolder)
			}
		}
	}

	explained := readBaselineRef(t, folder, work, "--explain")
	if len(explained.Sensors) != 2 || explained.Summary.Forgiven != 2 {
		t.Errorf("folder --explain summary = %+v", explained.Summary)
	}
}

func readBaselineRef(t *testing.T, ref, work string, extra ...string) gate.BaselineReport {
	t.Helper()
	var out bytes.Buffer
	args := append([]string{ref, "--cwd", work, "--format", "json"}, extra...)
	if err := cmdBaseline(args, &out, io.Discard); err != nil {
		t.Fatalf("cmdBaseline: %v", err)
	}
	var env gate.BaselineReport
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("decoding: %v\n%s", err, out.String())
	}
	return env
}

// An argument `ynh check` refuses, `ynh baseline` refuses with the same message.
func TestBaseline_RefusesAsCheckDoes(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	empty := t.TempDir()
	for _, ref := range []string{empty, "no-such-harness", "./does-not-exist"} {
		var checkErr, baseErr bytes.Buffer
		cerr := cmdCheck([]string{ref, "--format", "json"}, io.Discard, &checkErr)
		berr := cmdBaseline([]string{ref, "--format", "json"}, io.Discard, &baseErr)
		if cerr == nil || berr == nil {
			t.Fatalf("%q: check err %v, baseline err %v; both must refuse", ref, cerr, berr)
		}
		if checkErr.String() != baseErr.String() {
			t.Errorf("%q: messages differ\ncheck:    %s\nbaseline: %s", ref, checkErr.String(), baseErr.String())
		}
	}
}
