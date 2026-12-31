package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

// toolsHarness is a harness with a top-level deny and one server carrying both
// lists, each given as raw JSON.
func toolsHarness(sessionDeny, serverTools string) string {
	return `{"name":"tooled","version":"0.1.0","default_vendor":"claude",` +
		`"tools":{"deny":` + sessionDeny + `},` +
		`"mcp_servers":{"probe":{"command":"probe-bin"` + serverTools + `}}}`
}

const (
	baseDeny  = `["Bash","Write"]`
	baseTools = `,"tools":{"deny":["deny_me","also_me"],"allow":["keep_me","read"]}`
)

func rewriteManifest(t *testing.T, id, manifest string) {
	t.Helper()
	if err := writePluginJSONFile(harness.InstalledDirByID(id), []byte(manifest)); err != nil {
		t.Fatal(err)
	}
}

func stateOf(t *testing.T, id string) trustStatus {
	t.Helper()
	store, err := loadTrustStore()
	if err != nil {
		t.Fatal(err)
	}
	return trustStatusFor(id, mustLoad(t, id), store, nil)
}

func mustAccept(t *testing.T, ref string) {
	t.Helper()
	if err := cmdTrustTo([]string{"accept", ref}, io.Discard, io.Discard); err != nil {
		t.Fatalf("accepting %s: %v", ref, err)
	}
}

// Each row of the behaviour table of ynh #1503.
func TestToolLists_ChangeSinceAccept(t *testing.T) {
	const removed = "it no longer denies tools it denied when you accepted it on "
	const wider = "it allows more tools than when you accepted it on "
	for _, tc := range []struct {
		name, deny, tools string
		want              []string // what the refusal says; nil: stays accepted
	}{
		{"unchanged", baseDeny, baseTools, nil},
		{"top-level entry removed", `["Bash"]`, baseTools, []string{removed, ": Write"}},
		{"top-level entry replaced by a wider one", `["Bash(git push:*)","Write"]`, baseTools, []string{removed, ": Bash"}},
		{"top-level entry added", `["Bash","Write","Edit"]`, baseTools, nil},
		{"top-level list reordered", `["Write","Bash"]`, baseTools, nil},
		{"server entry removed", baseDeny, `,"tools":{"deny":["also_me"],"allow":["keep_me","read"]}`, []string{removed, "deny_me (MCP server probe)"}},
		{"server entry replaced", baseDeny, `,"tools":{"deny":["deny_me","other"],"allow":["keep_me","read"]}`, []string{removed, "also_me (MCP server probe)"}},
		{"server entry added and reordered", baseDeny, `,"tools":{"deny":["also_me","deny_me","more"],"allow":["read","keep_me"]}`, nil},
		{"allow gains an entry", baseDeny, `,"tools":{"deny":["deny_me","also_me"],"allow":["keep_me","read","write"]}`, []string{wider, "write (MCP server probe)"}},
		{"allow entry replaced", baseDeny, `,"tools":{"deny":["deny_me","also_me"],"allow":["keep_me","write"]}`, []string{wider, "write (MCP server probe)"}},
		{"allow removed", baseDeny, `,"tools":{"deny":["deny_me","also_me"]}`, []string{wider, "all tools (MCP server probe)"}},
		{"allow emptied", baseDeny, `,"tools":{"deny":["deny_me","also_me"],"allow":[]}`, []string{wider, "all tools (MCP server probe)"}},
		{"allow loses an entry", baseDeny, `,"tools":{"deny":["deny_me","also_me"],"allow":["keep_me"]}`, nil},
		{"both", `["Bash"]`, `,"tools":{"deny":["deny_me","also_me"]}`, []string{removed, wider}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			id := installTrustedTestHarness(t, home, "tooled", toolsHarness(baseDeny, baseTools))
			before := stateOf(t, id).Digest
			rewriteManifest(t, id, toolsHarness(tc.deny, tc.tools))

			st := stateOf(t, id)
			if st.Digest != before {
				t.Errorf("the lists moved the digest")
			}
			err := gateErr(id, mustLoad(t, id), io.Discard)
			if tc.want == nil {
				if st.State != trustAccepted || err != nil {
					t.Fatalf("state %s, gate %v: want accepted", st.State, err)
				}
				return
			}
			if st.State != trustChanged || !isUntrusted(err) {
				t.Fatalf("state %s, gate %v: want changed and refused", st.State, err)
			}
			for _, want := range append(tc.want, "refusing to run "+id+": ", "ynh trust accept "+id) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("refusal lacks %q:\n%s", want, err)
				}
			}
			text := showText(t, st)
			for _, want := range tc.want {
				if !strings.Contains(text, want) {
					t.Errorf("trust show lacks %q:\n%s", want, text)
				}
			}
			// A new accept records the lists as they are now.
			mustAccept(t, id)
			if got := stateOf(t, id).State; got != trustAccepted {
				t.Errorf("after accepting again: %s", got)
			}
		})
	}
}

// A list on a server the harness no longer has is left to the digest, which
// moves; no tool reason is given.
func TestToolLists_ServerRemovedIsTheDigestsToDecide(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id := installTrustedTestHarness(t, home, "tooled", toolsHarness(baseDeny, baseTools))
	rewriteManifest(t, id, `{"name":"tooled","version":"0.1.0","default_vendor":"claude","tools":{"deny":["Bash","Write"]}}`)
	st := stateOf(t, id)
	if st.State != trustChanged || len(st.toolReasons()) != 0 {
		t.Errorf("state %s, reasons %v", st.State, st.toolReasons())
	}
}

// When the digest changed too, the reasons are added to the refusal.
func TestToolLists_ReasonsBesideAChangedDigest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id := installTrustedTestHarness(t, home, "tooled", toolsHarness(baseDeny, baseTools))
	rewriteManifest(t, id, strings.Replace(toolsHarness(`["Bash"]`, baseTools), "probe-bin", "other-bin", 1))
	err := gateErr(id, mustLoad(t, id), io.Discard)
	for _, want := range []string{"differ from what you accepted", "other-bin", "Also, it no longer denies tools"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("refusal lacks %q:\n%v", want, err)
		}
	}
}

// A harness that denies a tool and executes nothing has a record once
// accepted, and removing the deny refuses it.
func TestToolLists_HarnessWithNothingButADeny(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id := installTrustedTestHarness(t, home, "tooled", `{"name":"tooled","version":"0.1.0","tools":{"deny":["Bash"]}}`)
	rewriteManifest(t, id, `{"name":"tooled","version":"0.1.0"}`)
	st := stateOf(t, id)
	if st.State != trustChanged {
		t.Fatalf("state = %s", st.State)
	}
	if text := showText(t, st); !strings.Contains(text, "it no longer denies") {
		t.Errorf("trust show:\n%s", text)
	}
}

// A record from before the lists (v0.19) stays accepted, with a note, under
// the digest the earlier ynh computed for this manifest.
func TestToolLists_OldRecordStaysAccepted(t *testing.T) {
	for name, manifest := range map[string]string{
		"a deny":        toolsHarness(baseDeny, ""),
		"an allow list": toolsHarness(`[]`, `,"tools":{"allow":["keep_me"]}`),
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			id := installListTestHarness(t, home, "tooled", manifest)
			// Written by ynh before this change (develop a916ff28).
			old := `{"version":1,"harnesses":{"local/tooled":{"digest":"` + digestBeforeToolLists +
				`","commands":1,"scheme":4,"via":"accept","accepted_at":"2026-12-01T00:00:00Z"}}}`
			if err := os.WriteFile(filepath.Join(config.HomeDir(), trustFile), []byte(old), 0o600); err != nil {
				t.Fatal(err)
			}
			st := stateOf(t, id)
			if st.State != trustAccepted {
				t.Fatalf("state = %s, digest %s", st.State, st.Digest)
			}
			if text := showText(t, st); !strings.Contains(text, unrecordedListsNote) {
				t.Errorf("trust show lacks the note:\n%s", text)
			}
			// Saving the store does not turn the absence into an empty list.
			store, err := loadTrustStore()
			if err != nil {
				t.Fatal(err)
			}
			if err := saveTrustStore(store); err != nil {
				t.Fatal(err)
			}
			if !stateOf(t, id).listsUnrecorded {
				t.Error("rewriting the store recorded lists nobody reviewed")
			}
			mustAccept(t, id)
			if text := showText(t, stateOf(t, id)); strings.Contains(text, unrecordedListsNote) {
				t.Errorf("note after a new accept:\n%s", text)
			}
		})
	}
}

// Both fields are written as [] when there is nothing, so absent means old.
func TestToolLists_EmptyListsAreWritten(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installTrustedTestHarness(t, home, "hooked", hookedHarness)
	data, err := os.ReadFile(trustStorePath())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"tools_deny": []`, `"tools_allow": []`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("record lacks %s:\n%s", want, data)
		}
	}
}

func TestToolLists_ShowJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id := installTrustedTestHarness(t, home, "tooled", toolsHarness(baseDeny, baseTools))
	rewriteManifest(t, id, toolsHarness(`["Bash"]`, `,"tools":{"deny":["deny_me","also_me"]}`))
	data, err := json.Marshal(stateOf(t, id))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"tools_deny":[{"session":["Bash"],"servers":{"probe":["also_me","deny_me"]}}]`,
		`"tools_deny_removed":[{"tool":"Write"}]`,
		`"tools_allow_widened":[{"server":"probe","all":true}]`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("JSON lacks %s:\n%s", want, data)
		}
	}
}

// A deny on a server of an included harness, and of a server only a profile
// adds, is compared too.
func TestToolLists_IncludedAndProfileServers(t *testing.T) {
	server := func(name, tools string) string {
		return `"mcp_servers":{"` + name + `":{"command":"` + name + `-bin"` + tools + `}}`
	}
	const denies = `,"tools":{"deny":["deny_me"]}`
	for _, tc := range []struct {
		name string
		body func(included, profiled string) (manifest, incFields string)
		want string
	}{
		{"an included harness's server", func(d, _ string) (string, string) {
			return `{"name":"tooled","version":"0.1.0","includes":[{"local":"inc"}]}`, "," + server("far", d)
		}, "deny_me (MCP server far)"},
		{"a profile's server", func(d, _ string) (string, string) {
			return `{"name":"tooled","version":"0.1.0","profiles":{"tight":{` + server("extra", d) + `}}}`, ""
		}, "deny_me (MCP server extra) (profile tight)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			manifest, fields := tc.body(denies, "")
			id := installListTestHarness(t, home, "tooled", manifest)
			dir := harness.InstalledDirByID(id)
			if fields != "" {
				writeIncludedHarness(t, dir, "inc", fields)
			}
			mustAccept(t, id)

			manifest, fields = tc.body("", "")
			rewriteManifest(t, id, manifest)
			if fields != "" {
				writeIncludedHarness(t, dir, "inc", fields)
			}
			err := gateErr(id, mustLoad(t, id), io.Discard)
			if !isUntrusted(err) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// An a2a delegate has its own record, and a delegation to it is refused with
// the reason once its deny is gone.
func TestToolLists_A2ADelegate(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	fields := func(tools string) string { return `,"mcp_servers":{"probe":{"command":"probe-bin"` + tools + `}}` }
	id := installGitHarness(t, "github.com/o/a", "", sha1, "a", fields(`,"tools":{"deny":["deny_me"]}`))
	p := a2aParent(a2aEntry("github.com/o/a", sha1, ""))
	if _, err := acceptA2ATree(p, "local/team", viaAccept, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	installGitHarness(t, "github.com/o/a", "", sha1, "a", fields(""))

	store, _ := loadTrustStore()
	if got := a2aDelegateReports(p, store)[0].State; got != trustChanged {
		t.Fatalf("delegate %s state = %s", id, got)
	}
	_, err := resolveDelegateEntry(p, p.DelegatesTo[0], store)
	if err == nil || !strings.Contains(err.Error(), "it no longer denies tools") || !strings.Contains(err.Error(), "deny_me (MCP server probe)") {
		t.Errorf("err = %v", err)
	}
}

// A remote include of a folder run is accepted by trust accept and by --trust,
// and each refuses once the include's server no longer denies the tool. An
// install from the folder writes the same records.
func TestToolLists_RemoteIncludeOfAFolderRun(t *testing.T) {
	const tooled = `,"tools":{"deny":["Bash"]},"mcp_servers":{"far":{"command":"far-bin","tools":{"deny":["deny_me"],"allow":["keep_me"]}}}`
	const loose = `,"mcp_servers":{"far":{"command":"far-bin"}}`
	for _, route := range []string{"trust accept", "run --trust"} {
		t.Run(route, func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			url, sha := sourceRepo(t, filepath.Join(t.TempDir(), "far"), "far", tooled)
			warm(t, url, sha)
			folder := t.TempDir()
			if err := writePluginJSONFile(folder, []byte(`{"name":"fld","version":"0.1.0","includes":[`+gitEntry(url, sha)+`]}`)); err != nil {
				t.Fatal(err)
			}
			p, err := harness.LoadDir(folder)
			if err != nil {
				t.Fatal(err)
			}
			if route == "trust accept" {
				mustAccept(t, folder)
			} else if err := acceptFolderRunOf(p, io.Discard); err != nil {
				t.Fatal(err)
			}
			store, _ := loadTrustStore()
			if len(store.Harnesses) != 1 {
				t.Fatalf("records: %v", store.Harnesses)
			}
			for key, rec := range store.Harnesses {
				// The include's own top-level deny is not applied by a run.
				if len(rec.ToolsDeny) != 1 || len(rec.ToolsDeny[0].Session) != 0 || !slices.Equal(rec.ToolsDeny[0].Servers["far"], []string{"deny_me"}) || len(rec.ToolsAllow) != 1 {
					t.Errorf("%s: deny %+v allow %+v", key, rec.ToolsDeny, rec.ToolsAllow)
				}
			}
			if err := gateErr("", p, io.Discard); err != nil {
				t.Fatalf("accepted: %v", err)
			}

			cached, ok := resolver.LookupCache(url, sha)
			if !ok {
				t.Fatal("include not cached")
			}
			if err := writePluginJSONFile(cached.Path, []byte(`{"name":"far","version":"1.0.0"`+loose+`}`)); err != nil {
				t.Fatal(err)
			}
			err = gateErr("", p, io.Discard)
			for _, want := range []string{"Changed: it no longer denies", "deny_me (MCP server far)", "all tools (MCP server far)"} {
				if !isUntrusted(err) || !strings.Contains(err.Error(), want) {
					t.Errorf("refusal lacks %q:\n%v", want, err)
				}
			}
			show := func() string {
				t.Helper()
				var out strings.Builder
				if err := cmdTrustTo([]string{"show", folder}, &out, io.Discard); err != nil {
					t.Fatal(err)
				}
				return out.String()
			}
			// The include lists no tool now, so there is only the reason.
			text := show()
			for _, want := range []string{"state:    changed", "Changed since you accepted it: it no longer denies", "deny_me (MCP server far)", "all tools (MCP server far)"} {
				if !strings.Contains(text, want) {
					t.Errorf("trust show lacks %q:\n%s", want, text)
				}
			}
			// With the include as it was, its lists are shown and nothing changed.
			if err := writePluginJSONFile(cached.Path, []byte(`{"name":"far","version":"1.0.0"`+tooled+`}`)); err != nil {
				t.Fatal(err)
			}
			text = show()
			for _, want := range []string{"Tools denied", "MCP server far: deny_me", "Tools allowed", "MCP server far: keep_me"} {
				if !strings.Contains(text, want) {
					t.Errorf("trust show lacks %q:\n%s", want, text)
				}
			}
			if strings.Contains(text, "Changed since") || strings.Contains(text, unrecordedListsNote) {
				t.Errorf("trust show reports a change:\n%s", text)
			}
			// A record from before the lists gets the note.
			for key, rec := range store.Harnesses {
				rec.ToolsDeny, rec.ToolsAllow = nil, nil
				store.Harnesses[key] = rec
			}
			if err := saveTrustStore(store); err != nil {
				t.Fatal(err)
			}
			if text = show(); !strings.Contains(text, unrecordedListsNote) {
				t.Errorf("trust show lacks the note:\n%s", text)
			}
		})
	}
}

// Every other route that writes a record writes the lists: an install from a
// folder, and the three records ynh image bakes.
func TestToolLists_EveryRouteRecords(t *testing.T) {
	check := func(t *testing.T, route string, rec trustRecord) {
		t.Helper()
		if len(rec.ToolsDeny) != 1 || len(rec.ToolsAllow) != 1 {
			t.Errorf("%s: deny %+v allow %+v", route, rec.ToolsDeny, rec.ToolsAllow)
		}
	}
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id := installTrustedTestHarness(t, home, "tooled", toolsHarness(baseDeny, baseTools))
	p := mustLoad(t, id)

	rec, err := imageTrustRecord(id, p)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "image", *rec)

	from, _, err := imageFromTrustRecord(p, &config.Config{}, imageArgs{name: "img", from: p.Dir, trust: true}, true, "")
	if err != nil {
		t.Fatal(err)
	}
	check(t, "image --from --trust", *from)

	// The record for a harness that executes nothing.
	quiet := installListTestHarness(t, home, "quiet", `{"name":"quiet","version":"0.1.0","tools":{"deny":["Bash"]}}`)
	bare, _, err := bakeNoCommandsRecord(mustLoad(t, quiet), stateOf(t, quiet), imageArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if len(bare.ToolsDeny) != 1 || bare.ToolsAllow == nil {
		t.Errorf("image, no commands: %+v", bare)
	}

	url, sha := sourceRepo(t, filepath.Join(t.TempDir(), "far"), "far",
		`,"mcp_servers":{"far":{"command":"far-bin","tools":{"deny":["deny_me"],"allow":["keep_me"]}}}`)
	warm(t, url, sha)
	folder := t.TempDir()
	if err := writePluginJSONFile(folder, []byte(`{"name":"fld","version":"0.1.0","includes":[`+gitEntry(url, sha)+`]}`)); err != nil {
		t.Fatal(err)
	}
	fp, err := harness.LoadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	fp.InstalledFrom = &harness.Provenance{SourceType: "local", Source: folder}
	records := map[string]trustRecord{}
	if err := addFolderIncludeRecords(records, fp, viaInstallTrus, "2026-12-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("records: %v", records)
	}
	for _, r := range records {
		check(t, "install from a folder", r)
	}
}

// digestBeforeToolLists is what ynh at develop a916ff28 recorded for the
// manifests of TestToolLists_OldRecordStaysAccepted.
const digestBeforeToolLists = "sha256:80a447729f3eff8668621eea5f797c7ed5db2fb94dcf20485297c09d39ba8f1f"
