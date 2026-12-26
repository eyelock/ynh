package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// networkGitCalls reads a git trace2 log and counts the commands that reach a
// remote, keyed by the command and the repository it ran for.
func networkGitCalls(t *testing.T, trace string) map[string]int {
	t.Helper()
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, line := range strings.Split(string(data), "\n") {
		var e struct {
			Event string   `json:"event"`
			Argv  []string `json:"argv"`
		}
		if json.Unmarshal([]byte(line), &e) != nil || e.Event != "start" {
			continue
		}
		args, repo := e.Argv[1:], ""
		if len(args) > 2 && args[0] == "-C" {
			repo, args = args[1], args[2:]
		}
		switch args[0] {
		case "clone":
			got["clone "+args[len(args)-1]]++
		case "fetch", "ls-remote":
			got[args[0]+" "+repo]++
		}
	}
	return got
}

// An update with nothing new reaches each distinct remote once, however many
// times its sources are declared and walked (ynh #1398).
func TestCmdUpdate_ChecksEachRemoteOnce(t *testing.T) {
	fakeHome(t)
	shared := includeRepo(t, "shared")
	// A delegate that includes what the root includes too.
	delegate := t.TempDir()
	initGitRepo(t, delegate)
	writeRepoFile(t, delegate, ".agents/harness/plugin.json",
		`{"name":"helper","version":"1.0.0","default_vendor":"claude","includes":[{"git":"file://`+shared+`"}]}`)
	commitAll(t, delegate, "v1")
	root := t.TempDir()
	initGitRepo(t, root)
	writeRepoFile(t, root, ".agents/harness/plugin.json",
		`{"name":"consumer","version":"1.0.0","default_vendor":"claude",`+
			`"includes":[{"git":"file://`+shared+`"}],`+
			`"delegates_to":[{"git":"file://`+delegate+`"}],`+
			`"profiles":{"retro":{"includes":[{"git":"file://`+shared+`"}]}}}`)
	commitAll(t, root, "v1")
	runInstallAndUpdate(t, func() error { return cmdInstall([]string{"file://" + root}) })
	// The first update after an install fetches the harness source under the
	// branch name the install recorded, which is a cache entry of its own.
	runInstallAndUpdate(t, func() error { return cmdUpdate([]string{"local/consumer"}) })
	before := resolvedOf(t, "local/consumer")

	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE2_EVENT", trace)
	out := runInstallAndUpdate(t, func() error { return cmdUpdate([]string{"local/consumer"}) })

	calls := networkGitCalls(t, trace)
	if len(calls) == 0 {
		t.Fatal("no network calls traced")
	}
	for call, n := range calls {
		if n != 1 {
			t.Errorf("%s ran %d times, want once", call, n)
		}
	}
	if !strings.Contains(out, "0 updated") {
		t.Errorf("want nothing updated:\n%s", out)
	}
	if after := resolvedOf(t, "local/consumer"); !slices.Equal(before, after) {
		t.Errorf("record changed: %+v, was %+v", after, before)
	}
}
