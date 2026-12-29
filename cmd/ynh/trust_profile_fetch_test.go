package main

import (
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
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

// includedProfileHarness is a harness whose own profiles add nothing, and which
// includes a harness that has one: that profile includes a third, at ref ("" for
// its commit), which brings an MCP server. kind is "local" for an include
// inside the harness's own tree, "remote" for one from another repository.
func includedProfileHarness(t *testing.T, kind, ref string) string {
	t.Helper()
	tools := gitRepoWith(t, map[string]string{
		".agents/harness/plugin.json": `{"name":"tools","version":"0.1.0","mcp_servers":{"db":{"command":"echo"}}}`,
	})
	if ref == "" {
		ref = gitRevParse(t, tools)
	}
	mid := `{"name":"mid","version":"0.1.0",` +
		`"profiles":{"db":{"includes":[{"git":"file://` + tools + `","ref":"` + ref + `"}]}}}`
	files := map[string]string{}
	include := `{"local":"./mid"}`
	if kind == "remote" {
		repo := gitRepoWith(t, map[string]string{".agents/harness/plugin.json": mid})
		include = `{"git":"file://` + repo + `","ref":"` + gitRevParse(t, repo) + `"}`
	} else {
		files["mid/.agents/harness/plugin.json"] = mid
	}
	files[".agents/harness/plugin.json"] = `{"name":"team","version":"0.1.0","default_vendor":"claude","includes":[` + include + `]}`
	return gitRepoWith(t, files)
}

// The gate reads the profiles of included harnesses too, so install --trust
// fetches what those include: nothing is installed for 'ynh update' to fetch
// (ynh #1443).
func TestInstallTrustFetchesIncludedHarnessProfileInclude(t *testing.T) {
	for _, source := range []string{"folder", "git"} {
		for _, kind := range []string{"local", "remote"} {
			t.Run(source+"/"+kind, func(t *testing.T) {
				fakeHome(t)
				dir := includedProfileHarness(t, kind, "")
				args := []string{dir, "--trust"}
				if source == "git" {
					args = []string{"file://" + dir, "--ref", gitRevParse(t, dir), "--trust"}
				}
				if out, err := installOut(t, args...); err != nil {
					t.Fatalf("--trust: %v\n%s", err, out)
				}
			})
		}
	}
}

// An included harness's profile include that can move is not fetched, and the
// refusal says to pin it, not to run 'ynh update' (ynh #1443).
func TestInstallTrustRefusesUnpinnedIncludedHarnessProfileInclude(t *testing.T) {
	for _, kind := range []string{"local", "remote"} {
		t.Run(kind, func(t *testing.T) {
			fakeHome(t)
			out, err := installOut(t, includedProfileHarness(t, kind, "main"), "--trust")
			if err == nil || !strings.Contains(err.Error(), "--trust refuses to accept this install") || !strings.Contains(err.Error(), "Pin it to a 40-character commit SHA") {
				t.Fatalf("err = %v, want a refusal that says to pin\n%s", err, out)
			}
			if strings.Contains(err.Error(), "ynh update") {
				t.Errorf("the refusal names ynh update, which cannot work before the install:\n%v", err)
			}
		})
	}
}

// image --from --trust fetches the same, for the same reason (ynh #1443).
func TestImageFromTrustFetchesIncludedHarnessProfileInclude(t *testing.T) {
	fakeHome(t)
	dir := includedProfileHarness(t, "local", "")
	p, err := harness.LoadIDOrPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := imageFromTrustRecord(p, cfg, imageArgs{name: "team", from: dir, trust: true}, true, ""); err != nil {
		t.Fatalf("--trust: %v", err)
	}
}
