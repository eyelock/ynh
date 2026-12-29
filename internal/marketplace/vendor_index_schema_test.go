package marketplace

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/docs/schema"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The vendor index schema is the one the marketplace spec publishes
// (docs/spec/marketplace.md): every index the build writes must match it.
func TestBuiltVendorIndexesMatchSchema(t *testing.T) {
	data, err := schema.FS.ReadFile("vendor-index.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	const id = "https://eyelock.github.io/ynh/schema/vendor-index.schema.json"
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(id, doc); err != nil {
		t.Fatal(err)
	}
	compiled, err := c.Compile(id)
	if err != nil {
		t.Fatal(err)
	}

	// Each set holds only the source forms every listed vendor can carry.
	local := vendor.MarketplaceSource{Type: "local", Path: "./p"}
	cases := []struct {
		name    string
		vendors []string
		source  vendor.MarketplaceSource
	}{
		{"local, every vendor", nil, local},
		{"github", []string{"claude", "cursor", "copilot"}, vendor.MarketplaceSource{Type: "github", Repo: "github.com/o/r"}},
		{"url", []string{"claude", "cursor", "copilot"}, vendor.MarketplaceSource{Type: "url", URL: "https://example.com/r.git"}},
		{"git-subdir", []string{"claude", "cursor"}, vendor.MarketplaceSource{Type: "git-subdir", URL: "https://example.com/r.git", Path: "p"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			written, err := BuildFromRegistryIndex(&RegistryIndex{
				Name: "m", OwnerName: "o",
				Entries: []vendor.MarketplacePluginInfo{{Name: "p", Source: &tc.source}},
			}, RegistryBuildOptions{OutputDir: out, Vendors: tc.vendors})
			if err != nil {
				t.Fatal(err)
			}
			if len(written) == 0 {
				t.Fatal("no index written")
			}
			for _, rel := range written {
				raw, err := os.ReadFile(filepath.Join(out, rel))
				if err != nil {
					t.Fatal(err)
				}
				var v any
				if err := json.Unmarshal(raw, &v); err != nil {
					t.Fatal(err)
				}
				if err := compiled.Validate(v); err != nil {
					t.Errorf("%s: %v\n%s", rel, err, raw)
				}
			}
		})
	}
}
