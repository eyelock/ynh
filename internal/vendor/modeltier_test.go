package vendor

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/modeltier"
)

func TestModelTierRowsAreValid(t *testing.T) {
	for _, name := range Available() {
		a, _ := Get(name)
		row := a.ModelTiers()
		if err := modeltier.Check(modeltier.Table{name: row}, "ModelTiers"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestModelTierDefaults(t *testing.T) {
	c, _ := Get("claude")
	want := map[string]string{"fast": "haiku", "balanced": "sonnet", "deep": "opus"}
	for k, v := range want {
		if c.ModelTiers()[k] != v {
			t.Errorf("claude %s = %q, want %q", k, c.ModelTiers()[k], v)
		}
	}
	x, _ := Get("codex")
	// Codex's cells follow the vendor's own descriptions in `codex debug
	// models` (codex-cli 0.177.1), which describe no model as a deep one, so
	// deep is unset and refused with a reason.
	wantCodex := map[string]string{"fast": "gpt-6-luna", "balanced": "gpt-5.6-terra"}
	if got := x.ModelTiers(); !reflect.DeepEqual(got, wantCodex) {
		t.Errorf("codex row = %v, want %v (deep unset)", got, wantCodex)
	}
	if _, err := ResolveModel("codex", "deep", nil, nil); err == nil || !strings.Contains(err.Error(), "codex") || !strings.Contains(err.Error(), "model_tiers.codex.deep") {
		t.Errorf("codex deep must be refused naming the key that sets it, got %v", err)
	}
	if got, err := ResolveModel("codex", "deep", modeltier.Table{"codex": {"deep": "gpt-x"}}, nil); err != nil || got != "gpt-x" {
		t.Errorf("a harness may set codex deep, got %q, %v", got, err)
	}
}

// TestModelTierDocsMatchAdapters holds the table in docs/delegates-reference.md
// to the adapters' built-in rows, in both directions.
func TestModelTierDocsMatchAdapters(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "delegates-reference.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	_, section, ok := strings.Cut(text, "## Model tiers")
	if !ok {
		t.Fatal("docs/delegates-reference.md has no Model tiers section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	rowRe := regexp.MustCompile("(?m)^\\| `([a-z]+)` \\| (.+?) \\| (.+?) \\| (.+?) \\|$")
	cell := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "none" {
			return ""
		}
		return strings.Trim(s, "`")
	}
	docs := map[string]map[string]string{}
	for _, m := range rowRe.FindAllStringSubmatch(section, -1) {
		docs[m[1]] = map[string]string{"fast": cell(m[2]), "balanced": cell(m[3]), "deep": cell(m[4])}
	}
	for _, name := range Available() {
		a, _ := Get(name)
		got, listed := docs[name]
		if !listed {
			t.Errorf("docs/delegates-reference.md does not list %s in Model tiers", name)
			continue
		}
		for _, tier := range modeltier.Tiers {
			if got[tier] != a.ModelTiers()[tier] {
				t.Errorf("%s %s: docs say %q, adapter has %q", name, tier, got[tier], a.ModelTiers()[tier])
			}
		}
	}
	for name := range docs {
		if _, err := Get(name); err != nil {
			t.Errorf("docs list %s, which is not an adapter", name)
		}
	}
}

func TestResolveModelLayers(t *testing.T) {
	cfg := &config.Config{ModelTiers: modeltier.Table{"claude": {"fast": "user-fast"}}}
	harness := modeltier.Table{"claude": {"fast": "harness-fast", "balanced": "harness-balanced"}}
	for model, want := range map[string]string{
		"fast": "user-fast", "balanced": "harness-balanced", "deep": "opus", "sonnet": "sonnet", "": "",
	} {
		got, err := ResolveModel("claude", model, harness, cfg)
		if err != nil || got != want {
			t.Errorf("ResolveModel(%q) = %q, %v; want %q", model, got, err, want)
		}
	}
	if got, err := ResolveModel("codex", "fast", harness, cfg); err != nil || got != "gpt-6-luna" {
		t.Errorf("codex fast = %q, %v", got, err)
	}
	if _, err := ResolveModel("copilot", "deep", harness, cfg); err == nil || !strings.Contains(err.Error(), "copilot") {
		t.Errorf("an unmapped vendor must be refused with a reason, got %v", err)
	}
	if got, err := ResolveModel("copilot", "gpt-5.4", nil, nil); err != nil || got != "gpt-5.4" {
		t.Errorf("a direct value passes unchanged, got %q, %v", got, err)
	}
	if got, err := ResolveModel("copilot", "deep", nil, &config.Config{ModelTiers: modeltier.Table{"copilot": {"deep": "x"}}}); err != nil || got != "x" {
		t.Errorf("config fills a missing row, got %q, %v", got, err)
	}
}
