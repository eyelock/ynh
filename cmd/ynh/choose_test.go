package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/vendor"
)

// recordingVendors puts a stand-in for every vendor CLI first on PATH. Each
// records its name and arguments, one per line, and fails; the returned
// function reads the first start, nil when none started.
func recordingVendors(t *testing.T) func() []string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell stub is POSIX-only")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	for _, name := range vendorCLINames(t) {
		script := "#!/bin/sh\n[ -e '" + log + "' ] || { echo " + name + "; for a in \"$@\"; do printf '%s\\n' \"$a\"; done; } > '" + log + "'\nexit 1\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string { return readLines(t, log) }
}

// chooseHome is a YNH_HOME with one accepted harness, local/choose, holding
// the given extra manifest fields, and the given default_vendor in the config.
func chooseHome(t *testing.T, fields, configVendor string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	t.Setenv("YNH_VENDOR", "")
	t.Setenv("YNH_AGENT_SESSION", "")
	if configVendor != "" {
		if err := os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"default_vendor":"`+configVendor+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	installTrustedTestHarness(t, home, "choose", `{"name":"choose","version":"0.1.0"`+fields+`}`)
}

// flagValue is the argument after flag in a recorded start, "" when absent.
func flagValue(args []string, flag string) string {
	if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}

func startedEffort(args []string) string {
	if e := flagValue(args, "--effort"); e != "" {
		return e
	}
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "model_reasoning_effort="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

// agent run chooses vendor, model and effort as the other commands do, and
// starts the vendor program it chose (ynh #1335).
func TestCmdAgentRun_ChoosesVendorModelAndEffort(t *testing.T) {
	const (
		codex    = `,"default_vendor":"codex"`
		defaults = `,"default_model":"hm","default_effort":"high","agent":{"effort":"low"}`
	)
	tests := []struct {
		name                string
		fields, config, env string
		args                []string
		cli, model, effort  string
		refused             string
	}{
		{name: "claude last", cli: "claude"},
		{name: "configured default", config: "codex", cli: "codex"},
		{name: "harness beats configured", fields: codex, config: "claude", cli: "codex"},
		{name: "YNH_VENDOR beats harness", fields: codex, env: "claude", cli: "claude"},
		{name: "--vendor beats YNH_VENDOR", env: "claude", args: []string{"--vendor", "codex"}, cli: "codex"},
		{name: "-v", fields: codex, args: []string{"-v", "claude"}, cli: "claude"},
		{name: "--backend", fields: codex, args: []string{"--backend", "claude"}, cli: "claude"},
		{name: "both spellings agree", args: []string{"--vendor", "codex", "--backend", "codex"}, cli: "codex"},
		{name: "spellings differ", args: []string{"--vendor", "codex", "--backend", "claude"}, refused: "name different vendors"},
		{name: "harness vendor it cannot drive", fields: `,"default_vendor":"copilot"`,
			refused: `the harness's default_vendor is "copilot", which ynh agent run cannot drive (supported: claude, codex, cursor, opencode)`},
		{name: "YNH_VENDOR it cannot drive", env: "copilot", refused: `YNH_VENDOR is "copilot"`},
		{name: "configured local model backend", config: "ollama/claude/qwen3", refused: `the configured default_vendor is "ollama/claude/qwen3"`},
		{name: "flag over a vendor it cannot drive", fields: `,"default_vendor":"copilot"`, args: []string{"-v", "claude"}, cli: "claude"},
		{name: "flags", fields: defaults, args: []string{"--model", "fm", "--effort", "medium"}, cli: "claude", model: "fm", effort: "medium"},
		{name: "harness defaults beat agent.effort", fields: defaults, cli: "claude", model: "hm", effort: "high"},
		{name: "harness defaults on codex", fields: codex + defaults, cli: "codex", model: "hm", effort: "high"},
		{name: "agent.effort", fields: `,"agent":{"effort":"low"}`, cli: "claude", effort: "low"},
		{name: "default_model tier word", fields: `,"default_model":"fast","model_tiers":{"claude":{"fast":"tm"}}`, cli: "claude", model: "tm"},
		{name: "default_effort the vendor lacks", fields: `,"default_effort":"high"`, args: []string{"-v", "cursor"},
			refused: "harness default_effort: cursor has no reasoning effort setting"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chooseHome(t, tt.fields, tt.config)
			t.Setenv("YNH_VENDOR", tt.env)
			started := recordingVendors(t)
			var stdout, stderr strings.Builder
			args := append([]string{"--harness", "local/choose", "--task", "t", "--no-plan", "--worktree", t.TempDir()}, tt.args...)
			err := cmdAgentRun(args, &stdout, &stderr, strings.NewReader(""))
			got := started()
			if tt.refused != "" {
				if out := stderr.String() + errorText(err); !strings.Contains(out, tt.refused) {
					t.Fatalf("want a refusal with %q, got %s", tt.refused, out)
				}
				if got != nil {
					t.Fatalf("a refused run started %v", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("nothing started: %v\n%s", err, stderr.String())
			}
			if got[0] != tt.cli || flagValue(got, "--model") != tt.model || startedEffort(got) != tt.effort {
				t.Errorf("started %v, want %s model %q effort %q", got, tt.cli, tt.model, tt.effort)
			}
		})
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// A resume keeps its checkpoint's vendor whatever YNH_VENDOR and the harness
// name.
func TestCmdAgentRun_ResumeKeepsItsVendor(t *testing.T) {
	chooseHome(t, `,"default_vendor":"codex"`, "")
	t.Setenv("YNH_VENDOR", "codex")
	started := recordingVendors(t)
	dir := t.TempDir()
	writeAgentCheckpoint(t, dir, map[string]any{"backend": "claude", "harness_name": "local/choose", "task": "t", "phase": "act", "plan_finalized": true, "pending_message": "go"})
	var stdout, stderr strings.Builder
	err := cmdAgentRun([]string{"--resume", dir, "--worktree", t.TempDir()}, &stdout, &stderr, strings.NewReader(""))
	if got := started(); got == nil || got[0] != "claude" {
		t.Fatalf("started %v: %v\n%s", got, err, stderr.String())
	}
}

// Every command that starts an agent takes its vendor in the same order, and
// its model and effort from the flags: `ynh run`, `ynh agent run` (above) and
// a delegation (`ynh delegate-run start`, which has no vendor flag).
func TestEveryStartingCommandChoosesTheSameWay(t *testing.T) {
	const harnessCodex = `,"default_vendor":"codex"`
	tests := []struct {
		name                string
		fields, config, env string
		flag, want          string
	}{
		{name: "configured default", config: "codex", want: "codex"},
		{name: "harness beats configured", fields: harnessCodex, config: "claude", want: "codex"},
		{name: "YNH_VENDOR beats harness", fields: harnessCodex, env: "claude", want: "claude"},
		{name: "flag beats YNH_VENDOR", env: "claude", flag: "codex", want: "codex"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateRun(t)
			chooseHome(t, tt.fields, tt.config)
			t.Setenv("YNH_VENDOR", tt.env)
			t.Chdir(t.TempDir())

			var ran string
			var ranArgs []string
			old := launchSessionFn
			t.Cleanup(func() { launchSessionFn = old })
			launchSessionFn = func(a vendor.Adapter, _, _ string, _ runArgs, _, _ string, args []string, _ io.Writer) error {
				ran, ranArgs = a.Name(), args
				return nil
			}
			flags := []string{"--model", "fm", "--effort", "medium"}
			run := []string{"local/choose"}
			if tt.flag != "" {
				run = append(run, "--vendor", tt.flag)
			}
			if err := cmdRun(append(append(run, flags...), "--", "hi")); err != nil {
				t.Fatalf("ynh run: %v", err)
			}
			if ran != tt.want || flagValue(ranArgs, "--model") != "fm" || flagValue(ranArgs, "--effort") != "medium" {
				t.Errorf("ynh run started %s %v, want %s", ran, ranArgs, tt.want)
			}

			started := recordingVendors(t)
			agentArgs := []string{"--harness", "local/choose", "--task", "t", "--no-plan", "--worktree", t.TempDir()}
			if tt.flag != "" {
				agentArgs = append(agentArgs, "--vendor", tt.flag)
			}
			_ = cmdAgentRun(append(agentArgs, flags...), io.Discard, io.Discard, strings.NewReader(""))
			got := started()
			if got == nil || got[0] != tt.want || flagValue(got, "--model") != "fm" || startedEffort(got) != "medium" {
				t.Errorf("ynh agent run started %v, want %s", got, tt.want)
			}

			if tt.flag != "" {
				return
			}
			h, err := harness.LoadByID("local/choose")
			if err != nil {
				t.Fatal(err)
			}
			if v, err := delegateVendor(h); err != nil || v != tt.want {
				t.Errorf("a delegation runs on %q (%v), want %s", v, err, tt.want)
			}
			m, e := chooseModelAndEffort("fm", "medium", &resolvedDelegate{Harness: h})
			if m.Value != "fm" || e.Value != "medium" {
				t.Errorf("a delegation opens with %q %q", m.Value, e.Value)
			}
		})
	}
}

// ynh vendors says, for every vendor, what agent run and an effort support and
// which key variables it reads.
func TestVendorEntriesSayWhatEachVendorTakes(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	entries, err := vendorEntries()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.KeyEnv == nil {
			t.Errorf("%s: no key_env", e.Name)
		}
		if want := e.Name != "copilot"; e.SupportsAgentRun != want {
			t.Errorf("%s: supports_agent_run = %v", e.Name, e.SupportsAgentRun)
		}
		if want := e.Name == "claude" || e.Name == "codex"; e.SupportsEffort != want {
			t.Errorf("%s: supports_effort = %v", e.Name, e.SupportsEffort)
		}
	}
}
