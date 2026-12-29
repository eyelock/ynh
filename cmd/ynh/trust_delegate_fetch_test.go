package main

import (
	"io"
	"strings"
	"testing"
)

// With an empty cache, --trust fetches a git native delegate, what that
// delegate includes and its own delegate, before it decides trust (ynh #1437).
func TestTrustFetchesUncachedNativeDelegates(t *testing.T) {
	for name, run := range map[string]func(t *testing.T, dir string) (string, error){
		"install": func(t *testing.T, dir string) (string, error) {
			return installOut(t, dir, "--trust")
		},
		"image --from": func(t *testing.T, dir string) (string, error) {
			var out strings.Builder
			err := cmdImageTo([]string{"team", "--from", dir, "--trust", "--dry-run"}, &out, io.Discard)
			return out.String(), err
		},
	} {
		t.Run(name, func(t *testing.T) {
			fakeHome(t)
			inc := gitRepoWith(t, map[string]string{
				".agents/harness/plugin.json": `{"name":"tools","version":"0.1.0","mcp_servers":{"db":{"command":"echo"}}}`,
			})
			nested := gitRepoWith(t, map[string]string{
				".agents/harness/plugin.json": `{"name":"deep","version":"0.1.0","default_vendor":"claude"}`,
			})
			deleg := gitRepoWith(t, map[string]string{
				".agents/harness/plugin.json": `{"name":"ops","version":"0.1.0","default_vendor":"claude",` +
					`"includes":[{"git":"file://` + inc + `","ref":"` + gitRevParse(t, inc) + `"}],` +
					`"delegates_to":[{"git":"file://` + nested + `","ref":"` + gitRevParse(t, nested) + `","transport":"native"}]}`,
			})
			dir := gitRepoWith(t, map[string]string{
				".agents/harness/plugin.json": `{"name":"team","version":"0.1.0","default_vendor":"claude",` +
					`"delegates_to":[{"git":"file://` + deleg + `","ref":"` + gitRevParse(t, deleg) + `","transport":"native"}]}`,
			})
			if out, err := run(t, dir); err != nil {
				t.Fatalf("--trust: %v\n%s", err, out)
			}
		})
	}
}

// A delegate's own unpinned include is not fetched by --trust: it is refused
// as unpinned, not as missing from the cache.
func TestTrustRefusesUnpinnedIncludeOfAnUncachedDelegate(t *testing.T) {
	fakeHome(t)
	inc := gitRepoWith(t, map[string]string{"AGENTS.md": "# tools\n"})
	deleg := gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"ops","version":"0.1.0","default_vendor":"claude",` +
			`"includes":[{"git":"file://` + inc + `","ref":"main"}]}`,
	})
	dir := gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"team","version":"0.1.0","default_vendor":"claude",` +
			`"delegates_to":[{"git":"file://` + deleg + `","ref":"` + gitRevParse(t, deleg) + `","transport":"native"}]}`,
	})
	out, err := installOut(t, dir, "--trust")
	if err == nil || !strings.Contains(err.Error(), "--trust refuses to accept this install") || !strings.Contains(err.Error(), "tag or branch") {
		t.Fatalf("err = %v, want a refusal naming the unpinned include\n%s", err, out)
	}
}
