package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// includeRepo is a git repo holding one skill.
func includeRepo(t *testing.T, skill string) string {
	t.Helper()
	dir := t.TempDir()
	initGitRepo(t, dir)
	writeRepoFile(t, dir, "skills/"+skill+"/SKILL.md", "---\nname: "+skill+"\ndescription: "+skill+"\n---\n")
	commitAll(t, dir, "v1")
	return dir
}

func profileManifest(t *testing.T, top []string, profile []string) string {
	t.Helper()
	list := func(repos []string) []any {
		out := []any{}
		for _, r := range repos {
			out = append(out, map[string]any{"git": "file://" + r})
		}
		return out
	}
	data, err := json.Marshal(map[string]any{
		"name": "consumer", "version": "1.0.0", "default_vendor": "claude",
		"includes": list(top),
		"profiles": map[string]any{"retro": map[string]any{"includes": list(profile)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func resolvedOf(t *testing.T, id string) []plugin.ResolvedSourceJSON {
	t.Helper()
	p, err := harness.LoadQualified(id)
	if err != nil {
		t.Fatal(err)
	}
	ins, err := harness.LoadInstalledRecord(id, p)
	if err != nil {
		t.Fatal(err)
	}
	return ins.Resolved
}

func runInstallAndUpdate(t *testing.T, fn func() error) string {
	t.Helper()
	var out bytes.Buffer
	var err error
	captureStdout(t, &out, func() { err = fn() })
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	return out.String()
}

// Update records what install recorded, profile includes included, whether or
// not the harness has a top-level include, and the fetch line counts them.
func TestCmdUpdate_KeepsProfileIncludes(t *testing.T) {
	for _, tc := range []struct {
		name string
		top  bool
		want int
	}{{"top and profile", true, 2}, {"profile only", false, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			fakeHome(t)
			topRepo, profRepo := includeRepo(t, "a"), includeRepo(t, "b")
			var top []string
			if tc.top {
				top = []string{topRepo}
			}
			dir := filepath.Join(t.TempDir(), "consumer")
			if err := writePluginJSONFile(dir, []byte(profileManifest(t, top, []string{profRepo}))); err != nil {
				t.Fatal(err)
			}

			out := runInstallAndUpdate(t, func() error { return cmdInstall([]string{dir}) })
			if want := "Fetching " + []string{"", "1", "2"}[tc.want] + " include(s)"; !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%s", want, out)
			}
			installed := resolvedOf(t, "local/consumer")
			if len(installed) != tc.want {
				t.Fatalf("install recorded %v, want %d sources", installed, tc.want)
			}

			out = runInstallAndUpdate(t, func() error { return cmdUpdate([]string{"local/consumer"}) })
			if got := resolvedOf(t, "local/consumer"); !slices.Equal(got, installed) {
				t.Errorf("after update resolved = %v, want %v", got, installed)
			}
			if !strings.Contains(out, "0 updated") {
				t.Errorf("nothing moved, but update reports a change:\n%s", out)
			}

			// A moved profile include is counted, and its new commit recorded.
			writeRepoFile(t, profRepo, "NOTE.md", "v2\n")
			commitAll(t, profRepo, "v2")
			out = runInstallAndUpdate(t, func() error { return cmdUpdate([]string{"local/consumer"}) })
			if !strings.Contains(out, "1 updated") {
				t.Errorf("want 1 updated:\n%s", out)
			}
			got := resolvedOf(t, "local/consumer")
			if want := gitRevParse(t, profRepo); len(got) != tc.want || got[len(got)-1].SHA != want {
				t.Errorf("resolved = %v, want the profile include at %s", got, want)
			}
		})
	}
}

// An include with no ref beside a pinned one of the same repo and path is
// compared with its own recorded commit, so nothing moved reports no change.
func TestCmdUpdate_FloatingBesidePinnedInclude(t *testing.T) {
	for _, tc := range []struct{ name, manifest string }{
		{"the floating one in a profile", `"includes":[{"git":"%[1]s","ref":"v1"}],` +
			`"profiles":{"retro":{"includes":[{"git":"%[1]s"}]}}`},
		{"both top-level", `"includes":[{"git":"%[1]s","ref":"v1"},{"git":"%[1]s"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeHome(t)
			repo := includeRepo(t, "a")
			gitRun(t, repo, "tag", "v1")
			writeRepoFile(t, repo, "NOTE.md", "v2\n")
			commitAll(t, repo, "v2")
			dir := filepath.Join(t.TempDir(), "consumer")
			manifest := `{"name":"consumer","version":"1.0.0","default_vendor":"claude",` +
				fmt.Sprintf(tc.manifest, "file://"+repo) + `}`
			if err := writePluginJSONFile(dir, []byte(manifest)); err != nil {
				t.Fatal(err)
			}
			runInstallAndUpdate(t, func() error { return cmdInstall([]string{dir}) })
			installed := resolvedOf(t, "local/consumer")

			for range 2 {
				out := runInstallAndUpdate(t, func() error { return cmdUpdate([]string{"local/consumer"}) })
				if !strings.Contains(out, "0 updated") {
					t.Errorf("nothing moved, but update reports a change:\n%s", out)
				}
			}
			if got := resolvedOf(t, "local/consumer"); !slices.Equal(got, installed) {
				t.Errorf("after update resolved = %v, want %v", got, installed)
			}
		})
	}
}

// A reinstall that is refused after its sources are fetched leaves the previous
// install, its record and its launcher as they were.
func TestInstall_RefusedReinstallKeepsPreviousInstall(t *testing.T) {
	for _, tc := range []struct{ name, include string }{
		{"a sensor collision", ""},
		{"an include that cannot be fetched", "/nonexistent/repo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := fakeHome(t)
			pub := twoRefRepo(t)
			src := t.TempDir()
			initGitRepo(t, src)
			good := `{"name":"consumer","version":"1.0.0","default_vendor":"claude"}`
			writeRepoFile(t, src, ".agents/harness/plugin.json", good)
			commitAll(t, src, "v1")
			runInstallAndUpdate(t, func() error { return cmdInstall([]string{"file://" + src}) })

			entries, err := harness.ListAll()
			if err != nil || len(entries) != 1 {
				t.Fatalf("installed = %v, %v", entries, err)
			}
			manifest := filepath.Join(entries[0].Dir, ".agents", "harness", "plugin.json")
			record := filepath.Join(entries[0].Dir, ".agents", "harness", "installed.json")
			before, err := os.ReadFile(record)
			if err != nil {
				t.Fatal(err)
			}

			bad := `{"name":"consumer","version":"2.0.0","default_vendor":"claude",` +
				`"includes":[{"git":"file://` + pub + `","ref":"v1"}],` +
				`"profiles":{"retro":{"includes":[{"git":"file://` + pub + `","ref":"v2"}]}}}`
			if tc.include != "" {
				bad = `{"name":"consumer","version":"2.0.0","default_vendor":"claude",` +
					`"includes":[{"git":"file://` + tc.include + `"}]}`
			}
			writeRepoFile(t, src, ".agents/harness/plugin.json", bad)
			commitAll(t, src, "v2")

			var out bytes.Buffer
			captureStdout(t, &out, func() { err = cmdInstall([]string{"file://" + src}) })
			if err == nil {
				t.Fatalf("reinstall succeeded; want a refusal\n%s", out.String())
			}
			if got, rerr := os.ReadFile(manifest); rerr != nil || string(got) != good {
				t.Errorf("installed manifest = %q, %v; want the previous one", got, rerr)
			}
			if got, rerr := os.ReadFile(record); rerr != nil || !bytes.Equal(got, before) {
				t.Errorf("install record changed: %q, %v", got, rerr)
			}
			if _, serr := os.Stat(filepath.Join(home, "bin", "consumer")); serr != nil {
				t.Errorf("launcher: %v", serr)
			}
		})
	}
}
