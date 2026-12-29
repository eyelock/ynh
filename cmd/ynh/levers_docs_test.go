package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/modeltier"
	"github.com/eyelock/ynh/internal/vendor"
)

const (
	leverRefused = "refused"
	leverIgnored = "ignored"
)

// leverProbe is what one route gives a vendor for a setting: the arguments,
// the variable or the line, or leverRefused or leverIgnored.
type leverProbe func(t *testing.T, vendorName, kind, value string) string

// leverRows are the settings each table of docs/levers.md has a row for.
// placeholder, where set, stands in the page for every one of values.
var leverRows = []struct {
	kind, placeholder string
	values            []string
}{
	{kind: "model", placeholder: "<name>", values: []string{"m1"}},
	{kind: "model", values: []string{modeltier.Fast}},
	{kind: "model", values: []string{modeltier.Balanced}},
	{kind: "model", values: []string{modeltier.Deep}},
	{kind: "effort", placeholder: "<level>", values: []string{delegation.EffortLow, delegation.EffortMedium, delegation.EffortHigh}},
	{kind: "context", values: []string{"small"}},
	{kind: "context", values: []string{"medium"}},
	{kind: "context", values: []string{"large"}},
	{kind: "memory", placeholder: "<size>", values: []string{"small", "medium", "large"}},
}

// TestLeversPageMatchesCode holds the model, effort, context and memory cells of
// docs/levers.md to what ynh hands each vendor (ynh #1363). The two commands
// are run, with the vendor's program replaced, for one level and one size: a
// launch is slow, and they pass the word on as it is. A delegate's level reaches
// its vendor as `ynh run --context`, so the delegate tables have no context row.
func TestLeversPageMatchesCode(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "levers.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	vendors := vendor.Available()

	routes := []struct {
		heading string
		label   func(kind, value string) string
		command bool // a command that is run; else a delegate, whose table has no memory row
		setup   func(t *testing.T) leverProbe
	}{
		{"### ynh run", func(k, v string) string { return "`--" + k + "=" + v + "`" }, true, leverRun},
		{"### ynh agent run", func(k, v string) string { return "`--" + k + " " + v + "`" }, true, leverAgentRun},
		{"### A delegate session", func(k, v string) string { return "`" + k + "`: `" + v + "`" }, false, leverDelegateSession},
		{"### A native delegate", func(k, v string) string { return "`" + k + "`: `" + v + "`" }, false, leverNativeDelegate},
	}
	for _, r := range routes {
		t.Run(strings.TrimPrefix(r.heading, "### "), func(t *testing.T) {
			header, rows := leverTable(t, page, r.heading)
			if len(header) != len(vendors) {
				t.Fatalf("columns %v, want one for each of %v", header, vendors)
			}
			for i, v := range vendors {
				a, err := vendor.Get(v)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasSuffix(a.DisplayName(), header[i]) {
					t.Fatalf("column %d is %q, want %s", i+1, header[i], a.DisplayName())
				}
			}
			got := r.setup(t)
			want := 0
			for _, row := range leverRows {
				if (row.kind == "memory" || row.kind == "context") && !r.command {
					continue
				}
				want++
				shown := row.placeholder
				if shown == "" {
					shown = row.values[0]
				}
				label := r.label(row.kind, shown)
				cells, ok := rows[label]
				if !ok {
					t.Errorf("no row %s", label)
					continue
				}
				values := row.values
				if r.command {
					values = values[:1]
				}
				for i, v := range vendors {
					for _, value := range values {
						// A note in brackets after the value is prose.
						doc, _, _ := strings.Cut(cells[i], " (")
						doc = strings.Trim(doc, "`")
						if row.placeholder != "" {
							doc = strings.ReplaceAll(doc, row.placeholder, value)
						}
						if got := got(t, v, row.kind, value); got != doc {
							t.Errorf("%s with %s, on %s: the page says %q, the code gives %q", label, value, v, doc, got)
						}
					}
				}
			}
			if len(rows) != want {
				t.Errorf("%d rows, want %d: a row this test does not know is not checked", len(rows), want)
			}
		})
	}
}

// leverTable is the first table under heading: its vendor columns, and its
// cells by the row's first cell.
func leverTable(t *testing.T, page, heading string) (header []string, rows map[string][]string) {
	t.Helper()
	_, section, ok := strings.Cut(page, "\n"+heading)
	if !ok {
		t.Fatalf("docs/levers.md has no %q section", heading)
	}
	rows = map[string][]string{}
	for line := range strings.SplitSeq(section, "\n") {
		if !strings.HasPrefix(line, "|") {
			if header != nil {
				break
			}
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		switch {
		case header == nil:
			header = cells[1:]
		case strings.HasPrefix(cells[0], "---"):
		case len(cells) != len(header)+1:
			t.Fatalf("row %s has %d cells, want %d", cells[0], len(cells), len(header)+1)
		default:
			rows[cells[0]] = cells[1:]
		}
	}
	if header == nil {
		t.Fatalf("%q has no table", heading)
	}
	return header, rows
}

// leverArgs is the model and effort settings in a vendor's arguments, as they
// were given.
func leverArgs(args []string) string {
	var out []string
	for i, a := range args {
		switch {
		case a == "--autocompact" && i+1 < len(args):
			out = append(out, a+" "+args[i+1])
		case strings.HasPrefix(a, "--model="), strings.HasPrefix(a, "--effort="):
			out = append(out, a)
		case (a == "--model" || a == "-m" || a == "--effort" || a == "--reasoning-effort") && i+1 < len(args):
			out = append(out, a+" "+args[i+1])
		case a == "-c" && i+1 < len(args) && strings.HasPrefix(args[i+1], "model"):
			out = append(out, a+" "+args[i+1])
		}
	}
	return strings.Join(out, " ")
}

// leverRun probes `ynh run --<kind>=<value>`.
func leverRun(t *testing.T) leverProbe {
	isolateRun(t)
	work := t.TempDir()
	t.Chdir(work)
	dir := filepath.Join(work, "h")
	writeSkillHarness(t, dir, "h")
	return func(t *testing.T, vendorName, kind, value string) string {
		t.Setenv(harness.MemorySizeEnv, "")
		got := leverRefused
		stubLaunchArgs(t, func(args []string) error {
			got = leverArgs(args)
			if kind == "memory" {
				got = harness.MemorySizeEnv + "=" + os.Getenv(harness.MemorySizeEnv)
			}
			return nil
		})
		if err := cmdRun([]string{dir, "-v", vendorName, "--" + kind + "=" + value}); (err != nil) != (got == leverRefused) {
			t.Fatalf("ynh run on %s: launched with %q, error %v", vendorName, got, err)
		}
		return got
	}
}

// leverAgentRun probes `ynh agent run --<kind> <value>`, with a stand-in for
// every vendor's program that records its memory size and its arguments.
func leverAgentRun(t *testing.T) leverProbe {
	if runtime.GOOS == "windows" {
		t.Skip("shell stub is POSIX-only")
	}
	isolateRun(t)
	chooseHome(t, "", "")
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	// ynh asks OpenCode for its version first, and refuses 1.x.
	// Cursor's worker also asks whether the folder is trusted, with an empty
	// prompt.
	script := "#!/bin/sh\n[ \"$*\" = --version ] && { echo 2.5.1; exit 0; }\n" +
		"[ \"$*\" = '-p ' ] && { echo 'No prompt provided for print mode'; exit 1; }\n" +
		"printf '%s\\n' \"$" + harness.MemorySizeEnv + "\" \"$@\" > '" + log + "'\nexit 1\n"
	for _, name := range vendorCLINames(t) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func(t *testing.T, vendorName, kind, value string) string {
		if err := os.RemoveAll(log); err != nil {
			t.Fatal(err)
		}
		err := cmdAgentRun([]string{"--harness", "local/choose", "--task", "t", "--no-plan", "--worktree", t.TempDir(),
			"--vendor", vendorName, "--" + kind, value}, io.Discard, io.Discard, strings.NewReader(""))
		started := readLines(t, log)
		switch {
		case len(started) == 0 && err == nil:
			t.Fatalf("ynh agent run on %s started nothing and reported no error", vendorName)
		case len(started) == 0:
			return leverRefused
		case kind == "memory":
			return harness.MemorySizeEnv + "=" + started[0]
		}
		return leverArgs(started[1:])
	}
}

// leverDelegateSession is what an a2a delegate's `ynh run` is given for the
// vendor, or refused when the delegation would not start.
func leverDelegateSession(t *testing.T) leverProbe {
	t.Setenv("YNH_HOME", t.TempDir())
	return delegateSessionLever
}

func delegateSessionLever(t *testing.T, vendorName, kind, value string) string {
	h := &harness.Harness{Name: "d"}
	if delegateRefusal(h, vendorName) != "" {
		return leverRefused
	}
	rec := &delegation.Record{Delegate: "local/d", Task: "t", Vendor: vendorName}
	if kind == "model" {
		m, err := resolveDelegateModel(vendorName, value, h)
		if err != nil {
			return leverRefused
		}
		rec.Model = m
	} else {
		if _, err := delegation.VendorEffortArgs(vendorName, value); err != nil {
			return leverRefused
		}
		rec.Effort = value
	}
	return leverArgs(delegateRunArgs(rec))
}

// leverNativeDelegate is the line ynh writes into a native delegate's subagent
// definition: refused when the vendor has no native subagents, so the harness
// does not start, and ignored when its adapter writes no settings.
func leverNativeDelegate(*testing.T) leverProbe { return nativeDelegateLever }

func nativeDelegateLever(t *testing.T, vendorName, kind, value string) string {
	a, err := vendor.Get(vendorName)
	if err != nil {
		t.Fatal(err)
	}
	parent := &harness.Harness{Name: "p", DelegatesTo: []harness.Delegate{
		{GitSource: harness.GitSource{Local: "./d"}, Transport: harness.TransportNative},
	}}
	if parent.CheckDelegateTransports(vendorName) != nil {
		return leverRefused
	}
	carrier, _ := a.(assembler.DelegateSettingsCarrier)
	encoder, _ := a.(assembler.DelegateSettingsEncoder)
	if carrier == nil && encoder == nil {
		return leverIgnored
	}
	var model, effort string
	if kind == "effort" {
		effort = value
	} else if model, err = vendor.ResolveModel(vendorName, value, nil, nil); err != nil {
		return leverRefused
	}
	if carrier != nil {
		return strings.Join(carrier.DelegateSettingsFrontmatter(model, effort), "\n")
	}
	_, file, err := encoder.DelegateAgentFileWith("d", "d", "p", model, effort)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(file), "\n") {
		if strings.HasPrefix(line, "model") {
			return line
		}
	}
	return ""
}
