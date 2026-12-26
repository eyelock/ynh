package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

// TestCmdUpdate_FetchesNestedIncludes reproduces ynh #1214: include A is a
// harness that itself includes remote B. The trust gate reads B from the
// cache, so 'ynh update' must fetch it, not only A.
func TestCmdUpdate_FetchesNestedIncludes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("YNH_HOME", "")

	bDir := t.TempDir()
	initGitRepo(t, bDir)
	writeTestFile(t, filepath.Join(bDir, "SKILL.md"), "---\nname: skill\ndescription: b\n---\n")
	runGitInDir(t, bDir, "add", ".")
	runGitInDir(t, bDir, "commit", "-m", "b")

	aDir := t.TempDir()
	initGitRepo(t, aDir)
	if err := os.MkdirAll(filepath.Join(aDir, ".agents/harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(aDir, ".agents/harness", "plugin.json"),
		fmt.Sprintf(`{"name":"incA","version":"0.1.0","default_vendor":"claude","includes":[{"git":%q}]}`, bDir))
	runGitInDir(t, aDir, "add", ".")
	runGitInDir(t, aDir, "commit", "-m", "a")

	if err := config.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	installDir := harness.InstalledDirByID("local/nested")
	if err := os.MkdirAll(filepath.Join(installDir, ".agents/harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(installDir, ".agents/harness", "plugin.json"),
		fmt.Sprintf(`{"name":"nested","version":"0.1.0","default_vendor":"claude","includes":[{"git":%q}]}`, aDir))
	writeTestFile(t, filepath.Join(installDir, ".agents/harness", "installed.json"),
		`{"source_type":"local","installed_at":"2024-01-01T00:00:00Z"}`)

	if _, ok := resolver.LookupCache(bDir, ""); ok {
		t.Fatal("precondition: B must not be cached before update")
	}
	if err := cmdUpdate([]string{"local/nested"}); err != nil {
		t.Fatalf("cmdUpdate: %v", err)
	}
	if _, ok := resolver.LookupCache(bDir, ""); !ok {
		t.Fatal("B not fetched by 'ynh update'")
	}
}
