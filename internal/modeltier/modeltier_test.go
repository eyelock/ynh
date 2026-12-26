package modeltier

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestResolveLayers(t *testing.T) {
	builtin := map[string]string{Fast: "b-fast", Balanced: "b-bal", Deep: "b-deep"}
	harness := Table{"claude": {Fast: "h-fast", Balanced: "h-bal"}}
	user := Table{"claude": {Fast: "u-fast"}}
	cases := []struct{ model, want string }{
		{"fast", "u-fast"},    // user wins over harness and built-in
		{"balanced", "h-bal"}, // harness wins over built-in
		{"deep", "b-deep"},    // built-in
		{"opus", "opus"},      // direct value unchanged
		{"", ""},              // none named
		{"Fast", "Fast"},      // reserved words are exact
		{"gpt-5", "gpt-5"},
	}
	for _, c := range cases {
		got, err := Resolve("claude", c.model, builtin, harness, user)
		if err != nil || got != c.want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", c.model, got, err, c.want)
		}
	}
}

func TestResolveOtherVendorIgnoresTables(t *testing.T) {
	harness := Table{"claude": {Fast: "h-fast"}}
	got, err := Resolve("codex", "fast", map[string]string{Fast: "c-fast"}, harness, nil)
	if err != nil || got != "c-fast" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResolveUnmappedRefused(t *testing.T) {
	_, err := Resolve("opencode", "deep", nil, Table{"claude": {Deep: "x"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "opencode") || !strings.Contains(err.Error(), "deep") {
		t.Fatalf("want a refusal naming vendor and tier, got %v", err)
	}
}

func TestResolveHarnessFillsMissingBuiltinRow(t *testing.T) {
	got, err := Resolve("opencode", "fast", nil, Table{"opencode": {Fast: "o/mini"}}, nil)
	if err != nil || got != "o/mini" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestCheck(t *testing.T) {
	if err := Check(Table{"claude": {Fast: "haiku"}}, "model_tiers"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Table{
		{"claude": {"quick": "haiku"}},
		{"claude": {Fast: ""}},
		{"claude": {Fast: "-x"}},
		{"claude": {Fast: "a b"}},
		{"": {Fast: "x"}},
	} {
		if err := Check(bad, "model_tiers"); err == nil {
			t.Errorf("Check(%v) = nil, want an error", bad)
		}
	}
}

func TestConfigAndManifestDecode(t *testing.T) {
	// The table is plain JSON: vendor, tier, model.
	var tbl Table
	if err := json.Unmarshal([]byte(`{"claude":{"fast":"haiku"}}`), &tbl); err != nil {
		t.Fatal(err)
	}
	if err := Check(tbl, "model_tiers"); err != nil {
		t.Fatal(err)
	}
}
