package marketplace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/vendor"
)

const registryFixture = "../../testdata/registry-build/marketplace.json"

// A golden per vendor: the index each vendor gets from the registry index
// (ynh #395). Regenerate with UPDATE_GOLDEN=1 and review the diff.
func TestBuildFromRegistryIndex_GoldenPerVendor(t *testing.T) {
	idx, err := LoadRegistryIndex(registryFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		vendor, rel string
		// refuses is the entry a vendor cannot carry, "" when it carries all.
		refuses string
	}{
		{"claude", ".claude-plugin/marketplace.json", ""},
		{"cursor", ".cursor-plugin/marketplace.json", ""},
		{"copilot", ".github/plugin/marketplace.json", ""},
		{"codex", ".agents/plugins/marketplace.json", "formatter"},
		{"opencode", "", ""},
	} {
		t.Run(tc.vendor, func(t *testing.T) {
			out := t.TempDir()
			entries := idx.Entries
			if tc.refuses != "" {
				// Codex lists local plugins only: give it the local entries.
				var local []vendor.MarketplacePluginInfo
				for _, e := range entries {
					if e.Source.Type == "local" {
						local = append(local, e)
					}
				}
				entries = local
			}
			sub := *idx
			sub.Entries = entries
			written, err := BuildFromRegistryIndex(&sub, RegistryBuildOptions{OutputDir: out, Vendors: []string{tc.vendor}})
			if err != nil {
				t.Fatal(err)
			}
			if tc.rel == "" {
				if len(written) != 0 {
					t.Errorf("%s has no index, wrote %v", tc.vendor, written)
				}
				return
			}
			got, err := os.ReadFile(filepath.Join(out, tc.rel))
			if err != nil {
				t.Fatal(err)
			}
			golden := filepath.Join("testdata", "registry-"+tc.vendor+".golden.json")
			if os.Getenv("UPDATE_GOLDEN") != "" {
				_ = os.MkdirAll("testdata", 0o755)
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("no golden (UPDATE_GOLDEN=1 writes it): %v", err)
			}
			if string(got) != string(want) {
				t.Errorf("%s index differs from its golden:\n%s\nwant:\n%s", tc.vendor, got, want)
			}
		})
	}
}

// A source a vendor cannot carry is refused, naming the entry and the vendor,
// and nothing is written (D4).
func TestBuildFromRegistryIndex_RefusesASourceAVendorCannotCarry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".agents", "harness", "marketplace.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"$schema":"https://eyelock.github.io/ynh/schema/marketplace.schema.json","name":"a","owner":{"name":"x"},"harnesses":[],
	"plugins":[{"name":"deep","source":{"type":"git-subdir","url":"https://git.test/r.git","path":"p/deep"}}]}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	idx, err := LoadRegistryIndex(path)
	if err != nil {
		t.Fatal(err)
	}
	// Copilot CLI cannot install from git-subdir.
	out := t.TempDir()
	_, err = BuildFromRegistryIndex(idx, RegistryBuildOptions{OutputDir: out, Vendors: []string{"claude", "copilot"}})
	var us *vendor.UnsupportedSourceError
	if !errors.As(err, &us) || us.Entry != "deep" || us.Vendor != "Copilot CLI" || !strings.Contains(err.Error(), `"deep"`) || !strings.Contains(err.Error(), "copilot") {
		t.Fatalf("err = %v, want a refusal naming the entry and the vendor", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Errorf("a refused build wrote %d entries, claude's among them", len(entries))
	}
	// Claude Code carries it.
	if _, err := BuildFromRegistryIndex(idx, RegistryBuildOptions{OutputDir: out, Vendors: []string{"claude"}}); err != nil {
		t.Errorf("claude: %v", err)
	}
	// Codex lists local plugins only.
	if _, err := BuildFromRegistryIndex(idx, RegistryBuildOptions{OutputDir: t.TempDir(), Vendors: []string{"codex"}}); !errors.As(err, &us) || us.Vendor != "Codex" {
		t.Errorf("codex: %v", err)
	}
}

func TestLoadRegistryIndex_Checks(t *testing.T) {
	write := func(body string) string {
		p := filepath.Join(t.TempDir(), "marketplace.json")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for name, tc := range map[string]struct{ body, want string }{
		"no name":     {`{"owner":{"name":"x"},"harnesses":[{"name":"h","source":"./h"}]}`, "name is required"},
		"no owner":    {`{"name":"a","harnesses":[{"name":"h","source":"./h"}]}`, "owner.name"},
		"empty":       {`{"name":"a","owner":{"name":"x"},"harnesses":[]}`, "at least one"},
		"twice":       {`{"name":"a","owner":{"name":"x"},"harnesses":[{"name":"h","source":"./h"}],"plugins":[{"name":"h","source":"./p"}]}`, "listed twice"},
		"no dotslash": {`{"name":"a","owner":{"name":"x"},"plugins":[{"name":"h","source":"h"}]}`, "must start with ./"},
		"bad type":    {`{"name":"a","owner":{"name":"x"},"plugins":[{"name":"h","source":{"type":"npm"}}]}`, "not github"},
	} {
		if _, err := LoadRegistryIndex(write(tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

// The build writes plugin entries only: harnesses stay in the registry index
// for ynh and reach no vendor index, whatever their source (ynh #1218).
func TestLoadRegistryIndex_HarnessesAreLeftOut(t *testing.T) {
	idx, err := LoadRegistryIndex(registryFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range idx.Entries {
		if e.Name == "reviewer" || e.Name == "remote-reviewer" {
			t.Errorf("harness %q is in the vendor entries", e.Name)
		}
	}
	// The github-with-path harness would be refused by Copilot and Codex as a
	// plugin; as a harness the build passes for both.
	out := t.TempDir()
	sub := *idx
	sub.Entries = idx.Entries[:1] // lint-tools, local
	if _, err := BuildFromRegistryIndex(&sub, RegistryBuildOptions{OutputDir: out, Vendors: []string{"copilot", "codex"}}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".github/plugin/marketplace.json", ".agents/plugins/marketplace.json"} {
		b, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "reviewer") {
			t.Errorf("%s lists a harness:\n%s", rel, b)
		}
	}
}

// A registry index of harnesses alone is still a registry index (ynh search and
// ynh install read it), so it loads; the build refuses it (below).
func TestLoadRegistryIndex_HarnessesOnlyIsAccepted(t *testing.T) {
	p := filepath.Join(t.TempDir(), "marketplace.json")
	body := `{"name":"a","owner":{"name":"x"},"harnesses":[{"name":"h","source":{"type":"github","repo":"github.com/a/b","path":"h"}}]}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRegistryIndex(p); err != nil {
		t.Fatal(err)
	}
}

// metadata.harnessRoot applies to harnesses, which the build leaves out; a
// plugin's path is relative to the repository root and takes no prefix.
func TestLoadRegistryIndex_HarnessRootDoesNotPrefixPlugins(t *testing.T) {
	idx, err := LoadRegistryIndex(registryFixture)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range idx.Entries {
		if e.Source.Type == "local" {
			got[e.Name] = e.Source.Path
		}
	}
	if got["lint-tools"] != "./plugins/lint-tools" {
		t.Errorf("local paths = %v", got)
	}
}

// A default build over every vendor still refuses when one cannot carry an
// entry, naming the entry, the vendor and the -v fix.
func TestBuildFromRegistryIndex_DefaultAllVendorsRefusesAndNamesTheFix(t *testing.T) {
	idx, err := LoadRegistryIndex(registryFixture)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	_, err = BuildFromRegistryIndex(idx, RegistryBuildOptions{OutputDir: out})
	if err == nil || !strings.Contains(err.Error(), `"formatter"`) || !strings.Contains(err.Error(), "-v") {
		t.Fatalf("err = %v, want a refusal naming the entry, the vendor and the -v fix", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Errorf("a refused build wrote %d entries", len(entries))
	}
}

// A harnesses-only index has no plugins to write: the build refuses it and
// writes nothing, so a hand-kept vendor index is never overwritten (ynh #1255).
func TestBuildFromRegistryIndex_HarnessesOnlyRefusesAndKeepsHandKeptIndexes(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "marketplace.json")
	body := `{"name":"a","owner":{"name":"x"},"harnesses":[{"name":"h","source":{"type":"github","repo":"github.com/a/b","path":"h"}}]}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	idx, err := LoadRegistryIndex(p)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	kept := filepath.Join(out, ".claude-plugin", "marketplace.json")
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		t.Fatal(err)
	}
	const handKept = `{"plugins":[{"name":"mine"}]}`
	if err := os.WriteFile(kept, []byte(handKept), 0o644); err != nil {
		t.Fatal(err)
	}
	written, err := BuildFromRegistryIndex(idx, RegistryBuildOptions{OutputDir: out, Vendors: []string{"claude", "codex"}})
	if err == nil || !strings.Contains(err.Error(), "lists no plugins") {
		t.Fatalf("want a no-plugins refusal, got %v", err)
	}
	if len(written) != 0 {
		t.Errorf("written = %v, want none", written)
	}
	if got, _ := os.ReadFile(kept); string(got) != handKept {
		t.Errorf("hand-kept index changed: %s", got)
	}
	if _, err := os.Stat(filepath.Join(out, ".agents", "plugins", "marketplace.json")); err == nil {
		t.Error("a codex index was written")
	}
}
