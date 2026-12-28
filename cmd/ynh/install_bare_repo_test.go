package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
)

// bareRepo makes a git repository whose root holds only an AGENTS.md (the
// repository's own guide) and one harness under sub/<name>.
func bareRepo(t *testing.T, withSub bool) string {
	t.Helper()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "AGENTS.md"), []byte("# contributor guide\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if withSub {
		sub := filepath.Join(src, "harnesses", "researcher")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writePluginJSONFile(sub, []byte(`{"name":"researcher","version":"0.1.0"}`)); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, src, "init", "-q", "-b", "main")
	gitIn(t, src, "add", ".")
	gitIn(t, src, "commit", "-qm", "init")
	return src
}

func cacheEntries(t *testing.T) []string {
	t.Helper()
	ents, err := os.ReadDir(config.CacheDir())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		// A repo lock file is left in place on purpose: peers may hold it.
		if strings.HasSuffix(e.Name(), ".lock") {
			continue
		}
		names = append(names, e.Name())
	}
	return names
}

// A repository named with no harness and no --path, whose root is not a
// harness, lists what it holds, installs nothing and leaves no cache.
func TestInstall_BareRepoRootRefusedWithList(t *testing.T) {
	fakeHome(t)
	src := bareRepo(t, true)

	err := cmdInstall([]string{"file://" + src})
	if err == nil {
		t.Fatal("want a refusal, got nil")
	}
	want := "ynh install file://" + src + " --path harnesses/researcher"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error should list the install command %q, got:\n%v", want, err)
	}
	if got := cacheEntries(t); len(got) != 0 {
		t.Errorf("a refused install must leave the cache empty, got %v", got)
	}
	if list, _ := harness.ListAll(); len(list) != 0 {
		t.Errorf("nothing should be installed, got %v", list)
	}
}

func TestInstall_BareRepoRootNoHarnessesRefused(t *testing.T) {
	fakeHome(t)
	src := bareRepo(t, false)

	err := cmdInstall([]string{"file://" + src})
	if err == nil || !strings.Contains(err.Error(), "No harnesses were found") {
		t.Fatalf("want a refusal saying none were found, got %v", err)
	}
	if got := cacheEntries(t); len(got) != 0 {
		t.Errorf("cache should be empty, got %v", got)
	}
}

// A root that has a manifest installs as before.
func TestInstall_RepoRootWithManifestInstalls(t *testing.T) {
	fakeHome(t)
	src := t.TempDir()
	if err := writePluginJSONFile(src, []byte(`{"name":"rooted","version":"0.1.0"}`)); err != nil {
		t.Fatal(err)
	}
	gitIn(t, src, "init", "-q", "-b", "main")
	gitIn(t, src, "add", ".")
	gitIn(t, src, "commit", "-qm", "init")

	if err := cmdInstall([]string{"file://" + src}); err != nil {
		t.Fatalf("a repository with a root manifest should install: %v", err)
	}
	if list, _ := harness.ListAll(); len(list) != 1 {
		t.Errorf("want one installed harness, got %v", list)
	}
}

// --path into a repository with a bare root is not a bare-repository install.
func TestInstall_BareRepoWithPathStillInstalls(t *testing.T) {
	fakeHome(t)
	src := bareRepo(t, true)
	if err := cmdInstall([]string{"file://" + src, "--path", "harnesses/researcher"}); err != nil {
		t.Fatalf("--path install should work: %v", err)
	}
}

// A local folder holding only AGENTS.md still installs, synthesized.
func TestInstall_LocalBareAgentsMdStillSynthesizes(t *testing.T) {
	fakeHome(t)
	dir := filepath.Join(t.TempDir(), "plain")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdInstall([]string{dir}); err != nil {
		t.Fatalf("local bare AGENTS.md folder should install: %v", err)
	}
}

// gitRepoWith commits the given files (path -> content) into a new repository.
func gitRepoWith(t *testing.T, files map[string]string) string {
	t.Helper()
	src := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, src, "init", "-q", "-b", "main")
	gitIn(t, src, "add", ".")
	gitIn(t, src, "commit", "-qm", "init")
	return src
}

// A remote root in the legacy .ynh-plugin layout is converted first and so is
// a harness: it installs as it did before the bare-repository refusal.
func TestInstall_BareRepoLegacyPluginDirRootStillInstalls(t *testing.T) {
	fakeHome(t)
	src := gitRepoWith(t, map[string]string{
		".ynh-plugin/plugin.json": `{"name":"legacyroot","version":"0.1.0"}`,
		"AGENTS.md":               "# legacy\n",
	})
	if err := cmdInstall([]string{"file://" + src}); err != nil {
		t.Fatalf("a legacy-layout root should install: %v", err)
	}
	if list, _ := harness.ListAll(); len(list) != 1 {
		t.Errorf("want one installed harness, got %v", list)
	}
}

// Every refusal of a fresh clone removes it, including the refusal of an
// old-style manifest, which used to return before the removal.
func TestInstall_BareRepoOldStyleManifestRefusedLeavesNoClone(t *testing.T) {
	fakeHome(t)
	src := gitRepoWith(t, map[string]string{
		".harness.json": `{"name":"old","version":"0.1.0"}`,
		"AGENTS.md":     "# old\n",
	})
	if err := cmdInstall([]string{"file://" + src}); err == nil {
		t.Fatal("want a refusal for an old-style manifest, got nil")
	}
	if got := cacheEntries(t); len(got) != 0 {
		t.Errorf("a refused install must leave no clone, got %v", got)
	}
}

// A refusal never prints an empty list: a root that is the only thing found
// says nothing was found.
func TestRefuseBareRepoRoot_NeverEmptyList(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# guide\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := refuseBareRepoRoot("file://x", dir)
	if err == nil || strings.HasSuffix(strings.TrimSpace(err.Error()), "install one with:") {
		t.Fatalf("want a non-empty refusal, got %v", err)
	}
}

// install refuses http://, git:// and other schemes before any fetch, with the
// shared message, and leaves the cache empty and nothing installed (ynh #1179).
func TestInstall_RefusesUnacceptedSchemes(t *testing.T) {
	fakeHome(t)
	for _, src := range []string{
		"http://example.com/org/repo.git",
		"git://example.com/org/repo.git",
		"ftp://example.com/org/repo.git",
	} {
		err := cmdInstall([]string{src})
		if err == nil || !strings.Contains(err.Error(), "not accepted") ||
			!strings.Contains(err.Error(), "git@host:owner/repo.git") {
			t.Errorf("%q: expected refusal naming the accepted forms, got: %v", src, err)
		}
	}
	if got := cacheEntries(t); len(got) != 0 {
		t.Errorf("a refused install must leave the cache empty, got %v", got)
	}
	if list, _ := harness.ListAll(); len(list) != 0 {
		t.Errorf("nothing should be installed, got %v", list)
	}
}
