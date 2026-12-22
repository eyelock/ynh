package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
)

// unloadableInstall writes a tree-form Git install holding artifacts in both
// layouts, as an earlier ynh accepted it, and the repository it came from.
func unloadableInstall(t *testing.T) (src, installDir string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("YNH_HOME", "")
	if err := config.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	src = t.TempDir()
	initGitRepo(t, src)
	installDir = harness.InstalledDirByID("local/both")
	for _, dir := range []string{src, installDir} {
		for _, sub := range []string{".agents/harness", "skills/a", ".agents/skills/b"} {
			mkdirAll(t, filepath.Join(dir, sub))
		}
		writeTestFile(t, filepath.Join(dir, ".agents/harness/plugin.json"), `{"name":"both","version":"0.1.0","default_vendor":"claude"}`)
		writeTestFile(t, filepath.Join(dir, "skills/a/SKILL.md"), "---\nname: a\ndescription: a\n---\n")
		writeTestFile(t, filepath.Join(dir, ".agents/skills/b/SKILL.md"), "---\nname: b\ndescription: b\n---\n")
	}
	runGitInDir(t, src, "add", ".")
	runGitInDir(t, src, "commit", "-m", "v1")
	writeTestFile(t, filepath.Join(installDir, ".agents/harness/installed.json"),
		fmt.Sprintf(`{"source_type":"git","source":%q,"sha":%q,"installed_at":"2024-01-01T00:00:00Z"}`, src, gitRevParse(t, src)))

	if _, err := harness.LoadQualified("local/both"); err == nil {
		t.Fatal("fixture loads; it must not")
	}
	return src, installDir
}

func TestTrustLs_ListsUnloadableInstall(t *testing.T) {
	src, _ := unloadableInstall(t)

	var out bytes.Buffer
	if err := cmdTrustLs(nil, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"local/both", trustUnavailable, src} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("trust ls is missing %q:\n%s", want, out.String())
		}
	}
}

func TestCmdUninstall_UnloadableInstall(t *testing.T) {
	_, installDir := unloadableInstall(t)

	if err := cmdUninstall([]string{"local/both"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(installDir); !os.IsNotExist(err) {
		t.Errorf("install dir still there: %v", err)
	}
}

func TestCmdUpdate_UnloadableInstall(t *testing.T) {
	src, installDir := unloadableInstall(t)
	installedSkill := filepath.Join(installDir, ".agents/skills/b/SKILL.md")

	// The source is not fixed yet: refused, and the install is left alone.
	err := cmdUpdate([]string{"local/both"})
	if err == nil || !strings.Contains(err.Error(), "neither does its source") {
		t.Fatalf("update with an unfixed source: %v", err)
	}
	if _, err := os.Stat(installedSkill); err != nil {
		t.Fatalf("refused update changed the install: %v", err)
	}

	runGitInDir(t, src, "rm", "-r", "-q", ".agents/skills")
	runGitInDir(t, src, "commit", "-m", "one layout")
	if err := cmdUpdate([]string{"local/both"}); err != nil {
		t.Fatal(err)
	}

	if _, err := harness.LoadQualified("local/both"); err != nil {
		t.Fatalf("still does not load: %v", err)
	}
	if _, err := os.Stat(installedSkill); !os.IsNotExist(err) {
		t.Errorf("file removed upstream is still installed: %v", err)
	}
	ins, err := plugin.LoadInstalledJSON(installDir)
	if err != nil {
		t.Fatal(err)
	}
	if want := gitRevParse(t, src); ins.SHA != want {
		t.Errorf("recorded sha = %s, want %s", ins.SHA, want)
	}
	entries, err := os.ReadDir(config.HarnessesDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("staging left behind: %v", entries)
	}
}

// An update that fails after the installed copy was replaced must not leave the
// new content recorded at the accepted commit.
func TestCmdUpdate_UnloadableInstallStoppedIsNotAccepted(t *testing.T) {
	src, installDir := unloadableInstall(t)
	extra := filepath.Join(installDir, ".agents/skills")

	// Accepted while it still loaded, as by the earlier ynh.
	if err := os.Rename(extra, extra+".later"); err != nil {
		t.Fatal(err)
	}
	if err := cmdTrustAccept([]string{"local/both"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(extra+".later", extra); err != nil {
		t.Fatal(err)
	}

	// v2 loads, adds instructions, and includes a source that is cached but
	// not allowed, so the update fails after the swap.
	inc := t.TempDir()
	initGitRepo(t, inc)
	mkdirAll(t, filepath.Join(inc, "skills/c"))
	writeTestFile(t, filepath.Join(inc, "skills/c/SKILL.md"), "---\nname: c\ndescription: c\n---\n")
	runGitInDir(t, inc, "add", ".")
	runGitInDir(t, inc, "commit", "-m", "v1")
	if _, err := resolver.EnsureRepo("file://"+inc, ""); err != nil {
		t.Fatal(err)
	}
	runGitInDir(t, src, "rm", "-r", "-q", ".agents/skills")
	writeTestFile(t, filepath.Join(src, "AGENTS.md"), "new instructions\n")
	writeTestFile(t, filepath.Join(src, ".agents/harness/plugin.json"),
		fmt.Sprintf(`{"name":"both","version":"0.2.0","default_vendor":"claude","includes":[{"git":%q}]}`, "file://"+inc))
	runGitInDir(t, src, "add", ".")
	runGitInDir(t, src, "commit", "-m", "v2")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.AllowedRemoteSources = []string{src}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	err = cmdUpdate([]string{"local/both"})
	if err == nil || !strings.Contains(err.Error(), "allowed sources") {
		t.Fatalf("update with a disallowed include: %v", err)
	}
	if _, err := os.Stat(filepath.Join(installDir, "AGENTS.md")); err != nil {
		t.Fatalf("the copy was not replaced: %v", err)
	}
	ins, err := plugin.LoadInstalledJSON(installDir)
	if err != nil {
		t.Fatal(err)
	}
	if want := gitRevParse(t, src); ins.SHA != want {
		t.Errorf("recorded sha = %s, want %s", ins.SHA, want)
	}
	if got := trustStateOf("local/both"); got != trustChanged {
		t.Errorf("trust state = %q, want %q", got, trustChanged)
	}
}
