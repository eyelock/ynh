package main

import (
	"io"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

// An include or delegate ref that can move is refused by install, image
// --from, update and include add with --trust however deep it sits, with the
// source already in the cache: no fetch is
// there to refuse it. The same shapes pinned are accepted.
func TestTrustRefusesCachedUnpinnedSourceAtAnyDepth(t *testing.T) {
	manifest := func(json string) map[string]string {
		return map[string]string{".agents/harness/plugin.json": json}
	}
	include := func(repo, ref string) string {
		return `{"git":"file://` + repo + `","ref":"` + ref + `"}`
	}
	pinned := func(t *testing.T, body string) string {
		t.Helper()
		repo := gitRepoWith(t, manifest(`{"name":"mid","version":"0.1.0","default_vendor":"claude",`+body+`}`))
		return include(repo, gitRevParse(t, repo))
	}
	// The ref the shapes reach tools at: "main", or its commit for the control.
	var ref string
	ownProfile := func(t *testing.T, tools string) string {
		return `"profiles":{"db":{"includes":[` + include(tools, ref) + `]}}`
	}
	includedProfile := func(t *testing.T, tools string) string {
		return `"includes":[` + pinned(t, ownProfile(t, tools)) + `]`
	}
	delegate := func(t *testing.T, transport, body string) string {
		entry := strings.TrimSuffix(pinned(t, body), "}")
		return `"delegates_to":[` + entry + `,"transport":"` + transport + `"}]`
	}
	shapes := map[string]func(t *testing.T, tools string) string{
		"own profile":      ownProfile,
		"included profile": includedProfile,
		"native delegate include": func(t *testing.T, tools string) string {
			return delegate(t, "native", `"includes":[`+include(tools, ref)+`]`)
		},
		"native delegate under a selected profile": func(t *testing.T, tools string) string {
			entry := strings.TrimSuffix(pinned(t, ownProfile(t, tools)), "}")
			return `"delegates_to":[` + entry + `,"transport":"native","profile":"db"}]`
		},
		"native delegate of a delegate": func(t *testing.T, tools string) string {
			entry := strings.TrimSuffix(include(tools, ref), "}")
			return delegate(t, "native", `"delegates_to":[`+entry+`,"transport":"native"}]`)
		},
		"a2a delegate profile": func(t *testing.T, tools string) string {
			return delegate(t, "a2a", ownProfile(t, tools))
		},
		"a2a delegate included profile": func(t *testing.T, tools string) string {
			return delegate(t, "a2a", includedProfile(t, tools))
		},
	}

	for name, shape := range shapes {
		for _, route := range []string{
			"install git", "install folder", "image git", "image folder",
			"update git", "include add git",
		} {
			a2a := strings.HasPrefix(name, "a2a ")
			// image builds an a2a delegate in a home of its own, whose empty
			// cache refuses the include before its ref is judged.
			if a2a && strings.HasPrefix(route, "image ") {
				continue
			}
			check := func(t *testing.T, floating bool) {
				fakeHome(t)
				tools := gitRepoWith(t, manifest(`{"name":"tools","version":"0.1.0","mcp_servers":{"db":{"command":"echo"}}}`))
				ref = gitRevParse(t, tools)
				if floating {
					ref = "main"
				}
				if _, err := resolver.EnsureRepo("file://"+tools, ref); err != nil {
					t.Fatal(err)
				}
				dir := gitRepoWith(t, manifest(`{"name":"team","version":"0.1.0","default_vendor":"claude",`+shape(t, tools)+`}`))

				var err error
				// update and include add act on a harness that is already
				// installed, here without --trust.
				installed := func() {
					if out, ierr := installOut(t, "file://"+dir, "--ref", gitRevParse(t, dir)); ierr != nil {
						t.Fatalf("install: %v\n%s", ierr, out)
					}
				}
				switch route {
				case "update git":
					installed()
					err = cmdUpdate([]string{"local/team", "--trust"})
				case "include add git":
					installed()
					extra := gitRepoWith(t, manifest(`{"name":"extra","version":"0.1.0","default_vendor":"claude"}`))
					err = cmdIncludeTo([]string{"add", "local/team", "file://" + extra, "--ref", gitRevParse(t, extra), "--trust"}, io.Discard)
				case "install git":
					_, err = installOut(t, "file://"+dir, "--ref", gitRevParse(t, dir), "--trust")
				case "install folder":
					_, err = installOut(t, dir, "--trust")
				default:
					p, lerr := harness.LoadIDOrPath(dir)
					if lerr != nil {
						t.Fatal(lerr)
					}
					cfg, cerr := config.Load()
					if cerr != nil {
						t.Fatal(cerr)
					}
					_, _, err = imageFromTrustRecord(p, cfg, imageArgs{name: "team", from: dir, trust: true}, route == "image folder", gitRevParse(t, dir))
				}
				if !floating {
					if err != nil {
						t.Fatalf("pinned: %v", err)
					}
					return
				}
				if err == nil || !strings.Contains(err.Error(), "not pinned to a full commit SHA") || !strings.Contains(err.Error(), "tag or branch") {
					t.Fatalf("err = %v, want a refusal naming the unpinned ref", err)
				}
			}
			t.Run(name+"/"+route+"/floating", func(t *testing.T) { check(t, true) })
			// --trust cannot yet accept an a2a delegate that brings a remote
			// include of its own, pinned or not.
			if !a2a {
				t.Run(name+"/"+route+"/pinned", func(t *testing.T) { check(t, false) })
			}
		}
	}
}

// The include that include add --trust brings in is judged the same way: here
// the floating ref is in a profile of the added harness.
func TestIncludeAddTrustRefusesCachedUnpinnedProfileOfTheAddedInclude(t *testing.T) {
	fakeHome(t)
	manifest := func(json string) map[string]string {
		return map[string]string{".agents/harness/plugin.json": json}
	}
	tools := gitRepoWith(t, manifest(`{"name":"tools","version":"0.1.0","mcp_servers":{"db":{"command":"echo"}}}`))
	if _, err := resolver.EnsureRepo("file://"+tools, "main"); err != nil {
		t.Fatal(err)
	}
	mid := gitRepoWith(t, manifest(`{"name":"mid","version":"0.1.0","default_vendor":"claude","profiles":{"db":{"includes":[{"git":"file://`+tools+`","ref":"main"}]}}}`))
	dir := gitRepoWith(t, manifest(`{"name":"team","version":"0.1.0","default_vendor":"claude"}`))
	if out, err := installOut(t, "file://"+dir, "--ref", gitRevParse(t, dir), "--trust"); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}

	err := cmdIncludeTo([]string{"add", "local/team", "file://" + mid, "--ref", gitRevParse(t, mid), "--trust"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "not pinned to a full commit SHA") || !strings.Contains(err.Error(), "was not made") {
		t.Fatalf("err = %v, want a refusal that leaves the harness unchanged", err)
	}
}
