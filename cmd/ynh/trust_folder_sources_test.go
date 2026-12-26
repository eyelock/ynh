package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
)

// A folder run requires acceptance for everything it brings from other
// repositories: its includes in every profile, and what a native delegate
// brings, itself or through what it includes (ynh #1327).

// sourceRepo makes a git repository holding a harness with these manifest
// fields, and returns its URL and commit.
func sourceRepo(t *testing.T, dir, name, fields string) (url, sha string) {
	t.Helper()
	if err := writePluginJSONFile(dir, []byte(`{"name":"`+name+`","version":"1.0.0"`+fields+`}`)); err != nil {
		t.Fatal(err)
	}
	commitRepo(t, dir)
	return "file://" + dir, gitRevParse(t, dir)
}

func commitRepo(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		runGitInDir(t, dir, "init", "-q", "-b", "main")
	}
	runGitInDir(t, dir, "add", "-A")
	runGitInDir(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "c")
}

func warm(t *testing.T, url, sha string) {
	t.Helper()
	if _, err := resolver.EnsureRepo(url, sha); err != nil {
		t.Fatal(err)
	}
}

func mcpField(server string) string {
	return `,"mcp_servers":{"` + server + `":{"command":"` + server + `-bin"}}`
}

func gitEntry(url, sha string) string { return `{"git":"` + url + `","ref":"` + sha + `"}` }

func nativeEntry(url, sha string) string {
	return `{"git":"` + url + `","ref":"` + sha + `","transport":"native"}`
}

// folderShape is a folder harness that brings the MCP server "far-server" from
// another repository by one route. cached says whether what it reaches is put
// in the include cache first.
type folderShape struct {
	name  string
	build func(t *testing.T, root, folder string, cached bool)
}

func folderShapes() []folderShape {
	far := func(t *testing.T, root string, cached bool) (string, string) {
		url, sha := sourceRepo(t, filepath.Join(root, "far"), "far", mcpField("far-server"))
		if cached {
			warm(t, url, sha)
		}
		return url, sha
	}
	manifest := func(t *testing.T, folder, fields string) {
		if err := writePluginJSONFile(folder, []byte(`{"name":"fld","version":"0.1.0","default_vendor":"claude"`+fields+`}`)); err != nil {
			t.Fatal(err)
		}
	}
	inTree := func(t *testing.T, folder, rel, name, fields string) {
		if err := writePluginJSONFile(filepath.Join(folder, rel), []byte(`{"name":"`+name+`","version":"1.0.0"`+fields+`}`)); err != nil {
			t.Fatal(err)
		}
	}
	return []folderShape{
		{"shape 1", func(t *testing.T, root, folder string, cached bool) {
			url, sha := far(t, root, cached)
			manifest(t, folder, `,"delegates_to":[`+nativeEntry(url, sha)+`]`)
		}},
		{"shape 2", func(t *testing.T, root, folder string, cached bool) {
			url, sha := far(t, root, cached)
			mid, midSHA := sourceRepo(t, filepath.Join(root, "mid"), "mid", `,"includes":[`+gitEntry(url, sha)+`]`)
			if cached {
				warm(t, mid, midSHA)
			}
			manifest(t, folder, `,"delegates_to":[`+nativeEntry(mid, midSHA)+`]`)
		}},
		{"shape 3", func(t *testing.T, root, folder string, cached bool) {
			url, sha := far(t, root, cached)
			inTree(t, folder, "sub", "sub", `,"includes":[`+gitEntry(url, sha)+`]`)
			manifest(t, folder, `,"delegates_to":[{"git":"./sub","transport":"native"}]`)
			commitRepo(t, folder)
		}},
		{"shape 4", func(t *testing.T, root, folder string, cached bool) {
			url, sha := far(t, root, cached)
			inTree(t, folder, "sub", "sub", `,"delegates_to":[`+nativeEntry(url, sha)+`]`)
			manifest(t, folder, `,"delegates_to":[{"git":"./sub","transport":"native"}]`)
			commitRepo(t, folder)
		}},
		{"shape 5", func(t *testing.T, root, folder string, cached bool) {
			url, sha := far(t, root, cached)
			manifest(t, folder, `,"profiles":{"x":{"includes":[`+gitEntry(url, sha)+`]}}`)
		}},
		{"shape 6", func(t *testing.T, root, folder string, cached bool) {
			url, sha := far(t, root, cached)
			inTree(t, folder, "mine", "mine", `,"profiles":{"x":{"includes":[`+gitEntry(url, sha)+`]}}`)
			manifest(t, folder, `,"includes":[{"local":"mine"}]`)
		}},
		{"shape 7", func(t *testing.T, root, folder string, cached bool) {
			url, sha := far(t, root, cached)
			inTree(t, folder, "outer/inner", "inner", `,"profiles":{"y":{"includes":[`+gitEntry(url, sha)+`]}}`)
			inTree(t, folder, "outer", "outer", `,"includes":[{"local":"inner"}]`)
			manifest(t, folder, `,"profiles":{"x":{"includes":[{"local":"outer"}]}}`)
		}},
	}
}

func buildShape(t *testing.T, s folderShape, cached bool) (folder string) {
	t.Helper()
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	folder = filepath.Join(root, "folder")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	s.build(t, root, folder, cached)
	return folder
}

func folderRefusal(t *testing.T, folder string) error {
	t.Helper()
	p, err := harness.LoadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	return gateErr("", p, io.Discard)
}

// Each shape is refused until accepted; trust show lists it, trust accept
// records it, and the run then passes.
func TestFolderSources_RefusedUntilAccepted(t *testing.T) {
	for _, s := range folderShapes() {
		t.Run(s.name, func(t *testing.T) {
			folder := buildShape(t, s, true)

			err := folderRefusal(t, folder)
			if !isUntrusted(err) || !strings.Contains(err.Error(), "far-server") || !strings.Contains(err.Error(), "ynh trust accept "+folder) {
				t.Fatalf("err = %v, want a refusal naming the server and the accept command", err)
			}

			var shown bytes.Buffer
			if serr := cmdTrustTo([]string{"show", folder}, &shown, io.Discard); serr != nil {
				t.Fatalf("show: %v", serr)
			}
			if !strings.Contains(shown.String(), "far-server") || !strings.Contains(shown.String(), "unreviewed") {
				t.Errorf("trust show does not list it:\n%s", shown.String())
			}

			if aerr := cmdTrustTo([]string{"accept", folder}, io.Discard, io.Discard); aerr != nil {
				t.Fatalf("accept: %v", aerr)
			}
			if err := folderRefusal(t, folder); err != nil {
				t.Fatalf("after accepting: %v", err)
			}
		})
	}
}

// --trust fetches, lists and records each shape on a machine that has none of
// it, so the refusal's fix line works.
func TestFolderSources_RunTrustFetchesAndRecords(t *testing.T) {
	for _, s := range folderShapes() {
		t.Run(s.name, func(t *testing.T) {
			folder := buildShape(t, s, false)

			if err := folderRefusal(t, folder); !isUntrusted(err) || !strings.Contains(err.Error(), "--trust") {
				t.Fatalf("err = %v, want a refusal whose fix line names --trust", err)
			}
			p, err := harness.LoadDir(folder)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := acceptFolderRun(folder, p, &out); err != nil {
				t.Fatalf("--trust: %v", err)
			}
			if !strings.Contains(out.String(), "far-server") {
				t.Errorf("--trust does not list it:\n%s", out.String())
			}
			if err := folderRefusal(t, folder); err != nil {
				t.Fatalf("after --trust: %v", err)
			}
		})
	}
}

// A local folder install accepted by its id covers a run of the folder by path.
func TestFolderSources_AcceptingTheInstallCoversTheFolderRun(t *testing.T) {
	for _, s := range folderShapes() {
		t.Run(s.name, func(t *testing.T) {
			folder := buildShape(t, s, true)
			if out, err := installOut(t, folder); err != nil {
				t.Fatalf("install: %v\n%s", err, out)
			}
			if err := cmdTrustTo([]string{"accept", "local/fld"}, io.Discard, io.Discard); err != nil {
				t.Fatalf("accept: %v", err)
			}
			if err := folderRefusal(t, folder); err != nil {
				t.Fatalf("folder run after accepting the install: %v", err)
			}
		})
	}
}

// What a delegate brings is asked about again when it brings something else.
func TestFolderSources_ChangedDelegateIsRefused(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	far := filepath.Join(root, "far")
	url, _ := sourceRepo(t, far, "far", mcpField("far-server"))
	warm(t, url, "main")
	folder := filepath.Join(root, "folder")
	if err := writePluginJSONFile(folder, []byte(`{"name":"fld","version":"0.1.0","delegates_to":[{"git":"`+url+`","ref":"main","transport":"native"}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := cmdTrustTo([]string{"accept", folder}, io.Discard, io.Discard); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if err := folderRefusal(t, folder); err != nil {
		t.Fatalf("after accepting: %v", err)
	}

	sourceRepo(t, far, "far", mcpField("other-server"))
	if err := resolver.PurgeCacheDirsForURL(url); err != nil {
		t.Fatal(err)
	}
	warm(t, url, "main")

	if err := folderRefusal(t, folder); !isUntrusted(err) || !strings.Contains(err.Error(), "other-server") {
		t.Fatalf("err = %v, want the changed delegate refused", err)
	}
	var shown bytes.Buffer
	if err := cmdTrustTo([]string{"show", folder, "--format", "json"}, &shown, io.Discard); err != nil {
		t.Fatalf("show: %v", err)
	}
	var doc struct {
		Includes []includeShow `json:"includes"`
	}
	if err := json.Unmarshal(shown.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Includes) != 1 || doc.Includes[0].State != trustChanged || !strings.HasPrefix(doc.Includes[0].Key, "delegate:") {
		t.Errorf("show = %+v, want one changed delegate", doc.Includes)
	}
}

// --trust still accepts only what is pinned to a full SHA, at any depth.
func TestFolderSources_RunTrustRefusesAFloatingEntry(t *testing.T) {
	cases := map[string]func(url string) string{
		"shape 5": func(url string) string {
			return `"profiles":{"x":{"includes":[{"git":"` + url + `","ref":"main"}]}}`
		},
		"shape 4": func(string) string {
			return `"delegates_to":[{"git":"./sub","transport":"native"}]`
		},
	}
	for name, fields := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			root := t.TempDir()
			url, _ := sourceRepo(t, filepath.Join(root, "far"), "far", mcpField("far-server"))
			warm(t, url, "main")
			folder := filepath.Join(root, "folder")
			if err := writePluginJSONFile(filepath.Join(folder, "sub"), []byte(`{"name":"sub","version":"1.0.0","delegates_to":[{"git":"`+url+`","ref":"main","transport":"native"}]}`)); err != nil {
				t.Fatal(err)
			}
			if err := writePluginJSONFile(folder, []byte(`{"name":"fld","version":"0.1.0",`+fields(url)+`}`)); err != nil {
				t.Fatal(err)
			}
			commitRepo(t, folder)
			p, err := harness.LoadDir(folder)
			if err != nil {
				t.Fatal(err)
			}
			err = acceptFolderRun(folder, p, io.Discard)
			if err == nil || !strings.Contains(err.Error(), "full commit SHA") {
				t.Fatalf("err = %v, want --trust refused for what floats", err)
			}
		})
	}
}

// What a delegate inside the folder declares itself is the folder's own, and
// is not trust-checked, like the folder's own commands.
func TestFolderSources_AFoldersOwnDelegateNeedsNoRecord(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	folder := filepath.Join(t.TempDir(), "folder")
	if err := writePluginJSONFile(filepath.Join(folder, "sub"), []byte(`{"name":"sub","version":"1.0.0"`+mcpField("own-server")+`}`)); err != nil {
		t.Fatal(err)
	}
	if err := writePluginJSONFile(folder, []byte(`{"name":"fld","version":"0.1.0","delegates_to":[{"git":"./sub","transport":"native"}]}`)); err != nil {
		t.Fatal(err)
	}
	commitRepo(t, folder)
	if err := folderRefusal(t, folder); err != nil {
		t.Fatalf("the folder's own delegate: %v", err)
	}
}

// A --harness-file run names no folder to hand to trust accept, so its refusal
// points at --trust, which works.
func TestFolderSources_HarnessFileFixLine(t *testing.T) {
	shapes := folderShapes()
	for _, shape := range []folderShape{shapes[0], shapes[4]} {
		t.Run(shape.name, func(t *testing.T) {
			folder := buildShape(t, shape, true)
			p, err := harness.LoadFile(filepath.Join(folder, plugin.PluginDir, plugin.PluginFile))
			if err != nil {
				t.Fatal(err)
			}
			err = gateErr("", p, io.Discard)
			if !isUntrusted(err) || !strings.Contains(err.Error(), "--trust") || strings.Contains(err.Error(), "ynh trust accept") {
				t.Fatalf("err = %v, want a refusal whose fix line is --trust", err)
			}
			if err := acceptFolderRunOf(p, io.Discard); err != nil {
				t.Fatalf("--trust: %v", err)
			}
			if err := gateErr("", p, io.Discard); err != nil {
				t.Fatalf("after --trust: %v", err)
			}
		})
	}
}
