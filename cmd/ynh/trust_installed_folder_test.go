package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// ynh #1467: an installed copy of a Git harness holds its folders without the
// repository, so a "./sub" native delegate or include of it is read from the
// copy. A parent with that harness as an a2a delegate is accepted, recording
// what it showed, and the harness updates and bakes into an image.
func TestAcceptA2ADelegateThatDeclaresItsOwnFolders(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("YNH_HOME", t.TempDir())
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(dir, name string, hj *plugin.HarnessJSON) {
		t.Helper()
		hj.Name, hj.Version = name, "0.1.0"
		if err := plugin.SavePluginJSON(filepath.Join(repo, dir), hj); err != nil {
			t.Fatal(err)
		}
	}
	write("", "child", &plugin.HarnessJSON{
		DelegatesTo: []plugin.DelegateMeta{{Git: "./sub", Transport: harness.TransportNative}},
		Includes:    []plugin.IncludeMeta{{Git: "./inc"}},
	})
	write("sub", "sub", &plugin.HarnessJSON{MCPServers: map[string]plugin.MCPServer{"s": {Command: "echo sub"}}})
	write("inc", "inc", &plugin.HarnessJSON{MCPServers: map[string]plugin.MCPServer{"i": {Command: "echo inc"}}})
	initGitRepo(t, repo)
	runGitInDir(t, repo, "add", ".")
	runGitInDir(t, repo, "commit", "-m", "init")

	parentDir := t.TempDir()
	if err := plugin.SavePluginJSON(parentDir, &plugin.HarnessJSON{
		Name: "parent", Version: "0.1.0",
		DelegatesTo: []plugin.DelegateMeta{{Git: "file://" + repo, Ref: gitRevParse(t, repo), Transport: harness.TransportA2A}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := cmdInstall([]string{parentDir}); err != nil {
		t.Fatalf("install: %v", err)
	}
	parent := mustLoad(t, "local/parent")
	shown := planA2ATree(parent)

	var out, errb bytes.Buffer
	if err := cmdTrustAccept([]string{"local/parent"}, &out, &errb); err != nil {
		t.Fatalf("accept: %v\n%s", err, errb.String())
	}
	store, _ := loadTrustStore()
	child := mustLoad(t, "local/child")
	if len(shown) != 1 || store.Harnesses["local/child"].Digest != executablesDigest(shown[0].Set) {
		t.Errorf("recorded %q, not what was shown: %+v", store.Harnesses["local/child"].Digest, shown)
	}
	if set := harnessExecutables(child); len(set.Problems) > 0 || len(set.MCPServers) != 2 {
		t.Errorf("the installed child lists the servers of its folders: %+v, problems %v", set.MCPServers, set.Problems)
	}
	if bad := unpinnedDelegates(child); len(bad) > 0 {
		t.Errorf("its own folder needs no pin: %v", bad)
	}
	if err := cmdUpdate([]string{"local/child"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if set := harnessExecutables(mustLoad(t, "local/child")); len(set.Problems) > 0 {
		t.Errorf("after update: %v", set.Problems)
	}

	home := t.TempDir()
	if err := bakeIncludeCache(child, child.Includes, home, imageHarnessDir("child")); err != nil {
		t.Fatalf("bake: %v", err)
	}
	if baked, _ := os.ReadDir(filepath.Join(home, "cache")); len(baked) != 0 {
		t.Errorf("the folders are baked with the harness, not as clones: %v", baked)
	}
}
