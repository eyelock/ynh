package main

import (
	"strings"
	"testing"
)

// profileIncludeHarness is a harness whose only include is one a profile adds,
// at ref ("" for the include's commit), and that include brings an MCP server.
func profileIncludeHarness(t *testing.T, ref string) string {
	t.Helper()
	inc := gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"tools","version":"0.1.0","mcp_servers":{"db":{"command":"echo"}}}`,
	})
	if ref == "" {
		ref = gitRevParse(t, inc)
	}
	return gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"team","version":"0.1.0","default_vendor":"claude",` +
			`"profiles":{"db":{"includes":[{"git":"file://` + inc + `","ref":"` + ref + `"}]}}}`,
	})
}

// With an empty cache, install --trust fetches what a profile includes before
// it decides trust (ynh #1433).
func TestInstallTrustFetchesUncachedProfileInclude(t *testing.T) {
	for _, source := range []string{"folder", "git"} {
		t.Run(source, func(t *testing.T) {
			fakeHome(t)
			dir := profileIncludeHarness(t, "")
			args := []string{dir, "--trust"}
			if source == "git" {
				args = []string{"file://" + dir, "--ref", gitRevParse(t, dir), "--trust"}
			}
			out, err := installOut(t, args...)
			if err != nil {
				t.Fatalf("--trust: %v\n%s", err, out)
			}
			if !strings.Contains(out, "(profile db)") {
				t.Fatalf("the profile include's server is not in the acceptance:\n%s", out)
			}
		})
	}
}

// A profile include that can move is refused, fetched or not.
func TestInstallTrustRefusesUnpinnedProfileInclude(t *testing.T) {
	for _, source := range []string{"folder", "git"} {
		t.Run(source, func(t *testing.T) {
			fakeHome(t)
			dir := profileIncludeHarness(t, "main")
			args := []string{dir, "--trust"}
			if source == "git" {
				args = []string{"file://" + dir, "--ref", gitRevParse(t, dir), "--trust"}
			}
			out, err := installOut(t, args...)
			if err == nil || !strings.Contains(err.Error(), "--trust refuses to accept this install") || !strings.Contains(err.Error(), "tag or branch") {
				t.Fatalf("err = %v, want a refusal naming the unpinned include\n%s", err, out)
			}
		})
	}
}
