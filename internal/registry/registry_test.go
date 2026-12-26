package registry

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"

	"github.com/eyelock/ynh/internal/migration"
)

func createTestRegistry(t *testing.T, name string, entries []Entry) string {
	t.Helper()
	dir := t.TempDir()

	reg := Registry{
		Name:        name,
		Description: "Test registry: " + name,
		Entries:     entries,
	}

	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	// Written the way an older ynh did, then converted the way ynd migrate
	// does: LoadFromDir reads only the converted marketplace.json.
	if err := os.WriteFile(filepath.Join(dir, "registry.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := migration.MigrateChain().Run(dir); err != nil {
		t.Fatal(err)
	}

	return dir
}

// A registry still on registry.json is refused with the fix, not converted.
func TestLoadFromDir_LegacyRegistryRefused(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := t.TempDir()
	body := `{"name":"old","entries":[{"name":"h","repo":"github.com/example-org/h"}]}`
	if err := os.WriteFile(filepath.Join(dir, "registry.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadFromDir(dir)
	if err == nil || !strings.Contains(err.Error(), "ynd migrate "+dir) {
		t.Fatalf("LoadFromDir error = %v, want one naming ynd migrate %s", err, dir)
	}
	got, readErr := os.ReadFile(filepath.Join(dir, "registry.json"))
	if readErr != nil || string(got) != body {
		t.Errorf("registry.json changed: %q, %v", got, readErr)
	}
}

func TestLoadFromDir(t *testing.T) {
	dir := createTestRegistry(t, "test-reg", []Entry{
		{
			Name:        "my-harness",
			Description: "A test harness",
			Keywords:    []string{"go", "testing"},
			Repo:        "github.com/test/repo",
			Path:        "personas/mine",
			Vendors:     []string{"claude", "cursor"},
			Version:     "1.0.0",
		},
	})

	reg, err := LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}

	if reg.Name != "test-reg" {
		t.Errorf("name = %q, want test-reg", reg.Name)
	}
	if len(reg.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(reg.Entries))
	}

	e := reg.Entries[0]
	if e.Name != "my-harness" {
		t.Errorf("entry name = %q", e.Name)
	}
	if e.Repo != "github.com/test/repo" {
		t.Errorf("entry repo = %q", e.Repo)
	}
	if e.Path != "personas/mine" {
		t.Errorf("entry path = %q", e.Path)
	}
}

// TestLoadFromDirCarriesEntryRef ensures a per-entry ref pinned in
// marketplace.json's RemoteSource is preserved on the parsed Entry so the
// install path can pass it to the cloner. Regression test: the ref was
// previously dropped, causing pinned entries to silently install from the
// default branch.
func TestLoadFromDirCarriesEntryRef(t *testing.T) {
	dir := t.TempDir()
	mj := `{
  "name": "test-reg",
  "owner": {"name": "test"},
  "harnesses": [
    {
      "name": "pinned",
      "source": {"type": "github", "repo": "eyelock/assistants", "path": "ynh/david", "ref": "develop", "sha": "0123456789abcdef0123456789abcdef01234567"}
    },
    {
      "name": "unpinned",
      "source": {"type": "github", "repo": "eyelock/assistants", "path": "ynh/david"}
    }
  ]
}`
	pluginDir := filepath.Join(dir, ".agents/harness")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "marketplace.json"), []byte(mj), 0o644); err != nil {
		t.Fatal(err)
	}

	reg, err := LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if len(reg.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(reg.Entries))
	}

	pinned := reg.Entries[0]
	if pinned.Name != "pinned" {
		t.Fatalf("entries[0].Name = %q", pinned.Name)
	}
	if pinned.Ref != "develop" {
		t.Errorf("entries[0].Ref = %q, want %q", pinned.Ref, "develop")
	}
	if pinned.SHA != "0123456789abcdef0123456789abcdef01234567" {
		t.Errorf("entries[0].SHA = %q", pinned.SHA)
	}
	if pinned.Repo != "eyelock/assistants" {
		t.Errorf("entries[0].Repo = %q", pinned.Repo)
	}

	unpinned := reg.Entries[1]
	if unpinned.Ref != "" {
		t.Errorf("entries[1].Ref = %q, want empty", unpinned.Ref)
	}
	if unpinned.SHA != "" {
		t.Errorf("entries[1].SHA = %q, want empty", unpinned.SHA)
	}
}

func TestLoadFromDirMissing(t *testing.T) {
	_, err := LoadFromDir(t.TempDir())
	if err == nil {
		t.Fatal("expected error for missing marketplace.json")
	}
}

func TestSearchByName(t *testing.T) {
	regs := []Registry{
		{
			Name: "reg1",
			Entries: []Entry{
				{Name: "david", Description: "Go developer harness"},
				{Name: "alice", Description: "Python data science"},
			},
		},
	}

	results := Search(regs, "david")
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	if results[0].Entry.Name != "david" {
		t.Errorf("name = %q", results[0].Entry.Name)
	}
}

func TestSearchByDescription(t *testing.T) {
	regs := []Registry{
		{
			Name: "reg1",
			Entries: []Entry{
				{Name: "david", Description: "Go developer harness"},
				{Name: "alice", Description: "Python data science"},
			},
		},
	}

	results := Search(regs, "python")
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	if results[0].Entry.Name != "alice" {
		t.Errorf("name = %q", results[0].Entry.Name)
	}
}

func TestSearchByKeyword(t *testing.T) {
	regs := []Registry{
		{
			Name: "reg1",
			Entries: []Entry{
				{Name: "david", Keywords: []string{"go", "backend"}},
				{Name: "alice", Keywords: []string{"python", "ml"}},
			},
		},
	}

	results := Search(regs, "backend")
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	if results[0].Entry.Name != "david" {
		t.Errorf("name = %q", results[0].Entry.Name)
	}
}

func TestSearchCaseInsensitive(t *testing.T) {
	regs := []Registry{
		{
			Name: "reg1",
			Entries: []Entry{
				{Name: "David", Description: "GO Developer"},
			},
		},
	}

	results := Search(regs, "david")
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}

	results = Search(regs, "go developer")
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
}

func TestSearchNoMatch(t *testing.T) {
	regs := []Registry{
		{
			Name: "reg1",
			Entries: []Entry{
				{Name: "david", Description: "Go developer"},
			},
		},
	}

	results := Search(regs, "nonexistent")
	if len(results) != 0 {
		t.Errorf("results = %d, want 0", len(results))
	}
}

func TestSearchMultipleRegistries(t *testing.T) {
	regs := []Registry{
		{
			Name: "reg1",
			Entries: []Entry{
				{Name: "david", Description: "Go developer"},
			},
		},
		{
			Name: "reg2",
			Entries: []Entry{
				{Name: "alice", Description: "Go specialist"},
			},
		},
	}

	results := Search(regs, "go")
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	if results[0].RegistryName != "reg1" || results[1].RegistryName != "reg2" {
		t.Error("registry names not preserved")
	}
}

func TestLookupExact(t *testing.T) {
	regs := []Registry{
		{
			Name: "reg1",
			Entries: []Entry{
				{Name: "david"},
				{Name: "alice"},
			},
		},
		{
			Name: "reg2",
			Entries: []Entry{
				{Name: "david"},
			},
		},
	}

	// All registries
	results := LookupExact(regs, "david", "")
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}

	// Scoped to reg2
	results = LookupExact(regs, "david", "reg2")
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	if results[0].RegistryName != "reg2" {
		t.Errorf("registry = %q, want reg2", results[0].RegistryName)
	}

	// No match
	results = LookupExact(regs, "bob", "")
	if len(results) != 0 {
		t.Errorf("results = %d, want 0", len(results))
	}
}

func TestLookupExactCaseInsensitive(t *testing.T) {
	regs := []Registry{
		{
			Name:    "reg1",
			Entries: []Entry{{Name: "David"}},
		},
	}

	results := LookupExact(regs, "david", "")
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
}

// A plugin listed in the registry index's plugins array is neither listed nor
// installable by ynh: search and install read the harnesses only (ynh #395, M2).
func TestPluginEntriesAreNeitherListedNorInstallable(t *testing.T) {
	dir := t.TempDir()
	idx := `{"$schema":"https://eyelock.github.io/ynh/schema/marketplace.schema.json","name":"acme","owner":{"name":"Acme"},
	"harnesses":[{"name":"reviewer","source":"./reviewer","description":"Code reviewer"}],
	"plugins":[{"name":"lint-tools","source":"./lint-tools","description":"Linters","keywords":["lint"]}]}`
	if err := os.MkdirAll(filepath.Join(dir, ".agents", "harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".agents", "harness", "marketplace.json"), []byte(idx), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := LoadFromDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Entries) != 1 || reg.Entries[0].Name != "reviewer" {
		t.Fatalf("entries = %+v, want the harness only", reg.Entries)
	}
	regs := []Registry{reg}
	if got := Search(regs, "lint"); len(got) != 0 {
		t.Errorf("search found the plugin: %+v", got)
	}
	if got := Search(regs, "reviewer"); len(got) != 1 {
		t.Errorf("search lost the harness: %+v", got)
	}
	if got := LookupExact(regs, "lint-tools", ""); len(got) != 0 {
		t.Errorf("install can resolve the plugin: %+v", got)
	}
	if got := LookupExact(regs, "reviewer", ""); len(got) != 1 {
		t.Errorf("install lost the harness: %+v", got)
	}
}

// A registry entry's URL is fetched through the resolver, which refuses
// http:// and git:// before fetching (ynh #1185).
func TestFetch_RefusesUnsafeScheme(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	for _, u := range []string{"http://example.com/o/r", "git://example.com/o/r"} {
		_, err := Fetch(config.RegistrySource{URL: u})
		if err == nil || !strings.Contains(err.Error(), "is not accepted") {
			t.Errorf("Fetch(%q) = %v, want the scheme refusal", u, err)
		}
	}
}

func TestFetch_AcceptsFileURL(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := createTestRegistry(t, "r", nil)
	for _, args := range [][]string{{"init"}, {"config", "user.email", "t@t.com"}, {"config", "user.name", "T"}, {"add", "."}, {"commit", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if _, err := Fetch(config.RegistrySource{URL: "file://" + dir}); err != nil {
		t.Errorf("Fetch(file://) refused: %v", err)
	}
}
