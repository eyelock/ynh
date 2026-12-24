package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
)

const removedID = "local/moved"

// installMoved installs, from a local Git repo, a harness with its skill in the
// root skills/ folder, and returns the repo and the installed copy. Everything
// is under temp dirs the test owns.
func installMoved(t *testing.T) (src, installDir string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("YNH_HOME", "")
	if err := config.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	src = t.TempDir()
	initGitRepo(t, src)
	writeRepoFile(t, src, ".agents/harness/plugin.json", `{"name":"moved","version":"0.1.0","default_vendor":"claude"}`)
	writeRepoFile(t, src, "skills/hello/SKILL.md", "---\nname: hello\ndescription: hello\n---\n")
	commitAll(t, src, "v1")

	installDir = harness.InstalledDirByID(removedID)
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, installDir, ".agents/harness/plugin.json", `{"name":"moved","version":"0.1.0","default_vendor":"claude"}`)
	writeRepoFile(t, installDir, "skills/hello/SKILL.md", "---\nname: hello\ndescription: hello\n---\n")
	if err := plugin.SaveInstalledJSON(installDir, &plugin.InstalledJSON{
		SourceType: "git", Source: "file://" + src, SHA: gitRevParse(t, src), InstalledAt: "2024-01-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	// Warm the cache at v1, as an install does.
	if _, err := resolver.EnsureRepo("file://"+src, ""); err != nil {
		t.Fatal(err)
	}
	return src, installDir
}

func writeRepoFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, path, body)
}

func commitAll(t *testing.T, repo, msg string) {
	t.Helper()
	runGitInDir(t, repo, "add", "-A")
	runGitInDir(t, repo, "commit", "-m", msg)
}

func moveSkillToAgentsDir(t *testing.T, src string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(src, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGitInDir(t, src, "mv", "skills", ".agents/skills")
	commitAll(t, src, "move to .agents")
}

func assertMoved(t *testing.T, src, installDir string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(installDir, "skills")); !os.IsNotExist(err) {
		t.Errorf("skills/ deleted upstream is still installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(installDir, ".agents", "skills", "hello", "SKILL.md")); err != nil {
		t.Errorf("moved skill is not installed: %v", err)
	}
	if _, err := harness.LoadQualified(removedID); err != nil {
		t.Errorf("harness does not load after update: %v", err)
	}
	ins, err := plugin.LoadInstalledJSON(installDir)
	if err != nil {
		t.Fatal(err)
	}
	if ins.SHA != gitRevParse(t, src) || ins.InstalledAt != "2024-01-01T00:00:00Z" {
		t.Errorf("install record = %+v", ins)
	}
	entries, err := os.ReadDir(config.HarnessesDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".update-") {
			t.Errorf("staging directory %s left behind", e.Name())
		}
	}
}

func TestCmdUpdate_RemovesFilesDeletedUpstream(t *testing.T) {
	src, installDir := installMoved(t)
	// A link in the installed copy that leaves it: replacing the copy removes
	// the link and never what it points at.
	outside := t.TempDir()
	writeRepoFile(t, outside, "keep.txt", "keep")
	if err := os.Symlink(outside, filepath.Join(installDir, "linked")); err != nil {
		t.Fatal(err)
	}
	moveSkillToAgentsDir(t, src)

	if err := cmdUpdate([]string{removedID}); err != nil {
		t.Fatalf("cmdUpdate: %v", err)
	}
	assertMoved(t, src, installDir)
	if _, err := os.Stat(filepath.Join(outside, "keep.txt")); err != nil {
		t.Errorf("update reached outside the installed copy: %v", err)
	}
}

// Another harness from the same repo can advance the shared cache first: the
// installed copy is still the old one and must be replaced.
func TestCmdUpdate_RefreshesCopyWhenCacheAlreadyFresh(t *testing.T) {
	src, installDir := installMoved(t)
	moveSkillToAgentsDir(t, src)
	if _, err := resolver.EnsureRepo("file://"+src, ""); err != nil {
		t.Fatal(err)
	}

	if err := cmdUpdate([]string{removedID}); err != nil {
		t.Fatalf("cmdUpdate: %v", err)
	}
	assertMoved(t, src, installDir)
}

func TestCmdUpdate_UnloadableSourceKeepsInstalledCopy(t *testing.T) {
	src, installDir := installMoved(t)
	before, err := plugin.LoadInstalledJSON(installDir)
	if err != nil {
		t.Fatal(err)
	}
	// Both layouts upstream, which ynh refuses to read.
	writeRepoFile(t, src, ".agents/skills/other/SKILL.md", "---\nname: other\ndescription: other\n---\n")
	commitAll(t, src, "both layouts")

	err = cmdUpdate([]string{removedID})
	if err == nil || !strings.Contains(err.Error(), "installed copy is unchanged") {
		t.Fatalf("cmdUpdate: %v", err)
	}
	if _, err := harness.LoadQualified(removedID); err != nil {
		t.Errorf("installed copy no longer loads: %v", err)
	}
	after, err := plugin.LoadInstalledJSON(installDir)
	if err != nil {
		t.Fatal(err)
	}
	if after.SHA != before.SHA {
		t.Errorf("record moved to %s without the content", after.SHA)
	}
}

// refuseToReplace only reads, so it is the one function handed paths that must
// never be replaced. All of them are temp dirs.
func TestRefuseToReplace(t *testing.T) {
	root := t.TempDir()
	harnesses := filepath.Join(root, "harnesses")
	outside := t.TempDir()
	for _, dir := range []string{
		filepath.Join(harnesses, "ok"),
		filepath.Join(harnesses, "clone", ".git"),
		filepath.Join(outside, "inner"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"link": outside, "linkedparent": outside} {
		if err := os.Symlink(to, filepath.Join(harnesses, link)); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name, dir string
		refused   bool
	}{
		{"installed copy", filepath.Join(harnesses, "ok"), false},
		{"harnesses dir itself", harnesses, true},
		{"its parent", root, true},
		{"a source folder outside", outside, true},
		{"a link to one", filepath.Join(harnesses, "link"), true},
		{"through a linked parent", filepath.Join(harnesses, "linkedparent", "inner"), true},
		{"a git working copy", filepath.Join(harnesses, "clone"), true},
		{"missing", filepath.Join(harnesses, "gone"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := refuseToReplace(harnesses, tt.dir); (got != "") != tt.refused {
				t.Errorf("refuseToReplace = %q, want refused %v", got, tt.refused)
			}
		})
	}
}
