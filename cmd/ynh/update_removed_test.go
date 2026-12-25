package main

import (
	"errors"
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

// installGit installs a local Git repo through cmdInstall, so that install and
// update name the cache as they do for a remote one.
func installGit(t *testing.T, files map[string]string, args ...string) (src, id, dir string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("YNH_HOME", "")
	if err := config.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	src = t.TempDir()
	initGitRepo(t, src)
	for rel, body := range files {
		writeRepoFile(t, src, rel, body)
	}
	commitAll(t, src, "v1")
	if err := cmdInstall(append([]string{"file://" + src}, args...)); err != nil {
		t.Fatalf("cmdInstall: %v", err)
	}
	entries, err := harness.ListAll()
	if err != nil || len(entries) != 1 {
		t.Fatalf("installed = %v, %v", entries, err)
	}
	return src, canonicalIDForEntry(entries[0]), entries[0].Dir
}

const subManifest = `{"name":"sub","version":"0.1.0","default_vendor":"claude"}`

func replaceWithLink(t *testing.T, repo, rel, target string) {
	t.Helper()
	runGitInDir(t, repo, "rm", "-rq", rel)
	if err := os.Symlink(target, filepath.Join(repo, rel)); err != nil {
		t.Fatal(err)
	}
	commitAll(t, repo, "link "+rel)
}

// listTree lists a temp dir's files, to show nothing was added to it.
func listTree(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	if err := filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
		out = append(out, p)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, "\n")
}

func assertRefusedUnchanged(t *testing.T, id, dir, want string) {
	t.Helper()
	before, err := plugin.LoadInstalledJSON(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Twice: the record must not move, so a later update says it again.
	for range 2 {
		err := cmdUpdate([]string{id})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("cmdUpdate = %v, want %q", err, want)
		}
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		t.Fatalf("install is not a directory: %v %v", info, err)
	}
	after, err := plugin.LoadInstalledJSON(dir)
	if err != nil || after.SHA != before.SHA {
		t.Errorf("record = %+v, %v; want SHA %s", after, err, before.SHA)
	}
}

func TestCmdUpdate_PathLinkedOutsideRepository(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"a harness":         {".agents/harness/plugin.json": subManifest},
		"only an AGENTS.md": {"AGENTS.md": "hello\n"},
	} {
		t.Run(name, func(t *testing.T) {
			src, id, dir := installGit(t, map[string]string{"sub/.agents/harness/plugin.json": subManifest}, "--path", "sub")
			outside := t.TempDir()
			for rel, body := range files {
				writeRepoFile(t, outside, rel, body)
			}
			before := listTree(t, outside)
			replaceWithLink(t, src, "sub", outside)

			assertRefusedUnchanged(t, id, dir, "links outside the source repository")
			if after := listTree(t, outside); after != before {
				t.Errorf("the outside folder was written to:\n%s", after)
			}
		})
	}
}

func TestCmdInstall_PathLinkedOutsideRepository(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("YNH_HOME", "")
	if err := config.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	writeRepoFile(t, outside, "AGENTS.md", "hello\n")
	before := listTree(t, outside)
	src := t.TempDir()
	initGitRepo(t, src)
	if err := os.Symlink(outside, filepath.Join(src, "sub")); err != nil {
		t.Fatal(err)
	}
	commitAll(t, src, "v1")

	err := cmdInstall([]string{"file://" + src, "--path", "sub"})
	if err == nil || !strings.Contains(err.Error(), "links outside the source repository") {
		t.Fatalf("cmdInstall = %v", err)
	}
	if after := listTree(t, outside); after != before {
		t.Errorf("the outside folder was written to:\n%s", after)
	}
}

func TestCmdUpdate_PathLinkedInsideRepository(t *testing.T) {
	src, id, dir := installGit(t, map[string]string{"real/.agents/harness/plugin.json": subManifest, "sub/.agents/harness/plugin.json": subManifest}, "--path", "sub")
	writeRepoFile(t, src, "real/skills/hello/SKILL.md", "---\nname: hello\ndescription: hello\n---\n")
	commitAll(t, src, "skill")
	replaceWithLink(t, src, "sub", "real")

	if err := cmdUpdate([]string{id}); err != nil {
		t.Fatalf("cmdUpdate: %v", err)
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		t.Fatalf("install is not a directory: %v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "skills", "hello", "SKILL.md")); err != nil {
		t.Error(err)
	}
}

func TestCmdUpdate_PathRemovedUpstream(t *testing.T) {
	src, id, dir := installGit(t, map[string]string{"sub/.agents/harness/plugin.json": subManifest, "README.md": "x\n"}, "--path", "sub")
	runGitInDir(t, src, "rm", "-rq", "sub")
	commitAll(t, src, "remove sub")
	assertRefusedUnchanged(t, id, dir, "not found in source")
}

func TestCmdUpdate_RenamedUpstream(t *testing.T) {
	src, id, dir := installGit(t, map[string]string{".agents/harness/plugin.json": subManifest})
	writeRepoFile(t, src, ".agents/harness/plugin.json", `{"name":"other","version":"0.2.0","default_vendor":"claude"}`)
	commitAll(t, src, "rename")
	assertRefusedUnchanged(t, id, dir, `its source is now named "other"`)
}

func TestCmdUpdate_ManifestDroppedUpstream(t *testing.T) {
	src, id, dir := installGit(t, map[string]string{".agents/harness/plugin.json": subManifest})
	runGitInDir(t, src, "rm", "-rq", ".agents")
	writeRepoFile(t, src, "AGENTS.md", "guide\n")
	commitAll(t, src, "drop manifest")
	assertRefusedUnchanged(t, id, dir, "no longer has a harness manifest")
}

// An earlier ynh named a harness made from a repository with no manifest after
// its cache folder. An update keeps that name.
func TestCmdUpdate_NoManifestKeepsItsCacheName(t *testing.T) {
	src, installDir := installMoved(t)
	const name = "owner--repo--0123abcd"
	writeRepoFile(t, installDir, ".agents/harness/plugin.json", `{"name":"`+name+`","version":"0.0.0"}`)
	runGitInDir(t, src, "rm", "-rq", ".agents", "skills")
	writeRepoFile(t, src, "AGENTS.md", "v2\n")
	commitAll(t, src, "v2")

	if err := cmdUpdate([]string{removedID}); err != nil {
		t.Fatalf("cmdUpdate: %v", err)
	}
	after, err := harness.LoadQualified(removedID)
	if err != nil || after.Name != name {
		t.Fatalf("after = %+v, %v", after, err)
	}
	if got, err := os.ReadFile(filepath.Join(installDir, "AGENTS.md")); err != nil || string(got) != "v2\n" {
		t.Errorf("AGENTS.md = %q, %v", got, err)
	}
}

func TestReplaceInstalledCopy_FailedSwapAndRestoreKeepsTheOldCopy(t *testing.T) {
	_, installDir := installMoved(t)
	source := t.TempDir()
	writeRepoFile(t, source, ".agents/harness/plugin.json", subManifest)
	ins, err := plugin.LoadInstalledJSON(installDir)
	if err != nil {
		t.Fatal(err)
	}
	moved := false
	renameInstall = func(from, to string) error {
		if moved {
			return errors.New("no")
		}
		moved = true
		return os.Rename(from, to)
	}
	t.Cleanup(func() { renameInstall = os.Rename })

	err = replaceInstalledCopy(installDir, source, ins)
	if err == nil || !strings.Contains(err.Error(), "the old copy is at ") {
		t.Fatalf("replaceInstalledCopy = %v", err)
	}
	_, old, _ := strings.Cut(err.Error(), "the old copy is at ")
	if _, err := os.Stat(filepath.Join(old, "skills", "hello", "SKILL.md")); err != nil {
		t.Errorf("old copy was lost: %v", err)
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
