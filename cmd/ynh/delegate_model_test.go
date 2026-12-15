package main

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/clischema"
	"github.com/eyelock/ynh/internal/harness"
)

// modelFixture installs three delegates and a parent that reaches each: one
// whose entry names a model and effort, one whose harness has its own default,
// and one with neither. Returns the parent's id.
func modelFixture(t *testing.T) (root string) {
	t.Helper()
	t.Setenv("YNH_HOME", t.TempDir())
	root = t.TempDir()
	writeIncludedHarness(t, root, "withentry", mcpFields("a")+`,"default_model":"dm-a","default_effort":"low"`)
	writeIncludedHarness(t, root, "withdefault", mcpFields("b")+`,"default_model":"dm-b","default_effort":"high"`)
	writeIncludedHarness(t, root, "plain", mcpFields("c"))
	for _, n := range []string{"withentry", "withdefault", "plain"} {
		installLocalHarness(t, filepath.Join(root, n), n)
	}
	writeIncludedHarness(t, root, "parent", `,"delegates_to":[
		{"git":"`+filepath.Join(root, "withentry")+`","model":"entry-m","effort":"medium"},
		{"git":"`+filepath.Join(root, "withdefault")+`"},
		{"git":"`+filepath.Join(root, "plain")+`"},
		{"git":"github.com/eyelock/not-installed"}
	]`)
	installLocalHarness(t, filepath.Join(root, "parent"), "parent")
	return root
}

// ynh info shows the model and effort each delegate opens with when a call
// names none, and where each came from.
func TestInfoShowsEachDelegatesModelAndEffortAndWhereTheyCameFrom(t *testing.T) {
	modelFixture(t)

	var out bytes.Buffer
	if err := cmdInfoTo([]string{"local/parent"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	lines := infoSection(out.String(), "Delegates to")
	for i, want := range []string{
		"  model=entry-m (entry)  effort=medium (entry)",
		"  model=dm-b (delegate default)  effort=high (delegate default)",
		"  model=(vendor default)  effort=(vendor default)",
	} {
		if !strings.HasSuffix(lines[i], want) {
			t.Errorf("line %d = %q, want it to end %q", i, lines[i], want)
		}
	}
	if strings.Contains(lines[3], "model=") || strings.Contains(lines[3], "effort=") {
		t.Errorf("a delegate ynh cannot read must show nothing, not a guess: %q", lines[3])
	}

	out.Reset()
	if err := cmdInfoTo([]string{"local/parent", "--format", "json"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	schema, err := clischema.Get("info")
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(any(v)); err != nil {
		t.Errorf("does not validate: %v\n%s", err, out.String())
	}
	dels := v["harness"].(map[string]any)["delegates_to"].([]any)
	type want struct{ model, modelFrom, effort, effortFrom string }
	for i, w := range []want{
		{"entry-m", "entry", "medium", "entry"},
		{"dm-b", "delegate_default", "high", "delegate_default"},
		{"", "vendor_default", "", "vendor_default"},
		{"", "", "", ""},
	} {
		d := dels[i].(map[string]any)
		get := func(k string) string { s, _ := d[k].(string); return s }
		if get("model") != w.model || get("model_from") != w.modelFrom || get("effort") != w.effort || get("effort_from") != w.effortFrom {
			t.Errorf("delegate %d = %v, want %+v", i, d, w)
		}
	}
}

// The endpoint a run opens for an entry carries what the layers need: the
// entry's own model and effort, the delegate harness's default and the vendor.
func TestEndpointCarriesTheEntrysAndTheDelegatesModelAndEffort(t *testing.T) {
	root := modelFixture(t)
	parent, err := harness.LoadByID("local/parent")
	if err != nil {
		t.Fatal(err)
	}
	parent.DelegatesTo = parent.DelegatesTo[:2]
	store := accepted(t, "local/withentry")
	for id, rec := range accepted(t, "local/withdefault").Harnesses {
		store.Harnesses[id] = rec
	}
	t.Setenv("YNH_VENDOR", "codex")
	o, err := openEndpointsWith(parent, "local/parent", t.TempDir(), &store, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer o.close()
	if len(o.eps) != 2 {
		t.Fatalf("endpoints = %d", len(o.eps))
	}
	a, b := o.eps[0].Opts, o.eps[1].Opts
	if a.Model != "entry-m" || a.Effort != "medium" || a.DefaultModel != "dm-a" || a.DefaultEffort != "low" || a.Vendor != "codex" {
		t.Errorf("first endpoint: %+v", a)
	}
	if b.Model != "" || b.Effort != "" || b.DefaultModel != "dm-b" || b.DefaultEffort != "high" {
		t.Errorf("second endpoint: %+v", b)
	}
	_ = root
}

// tierFixture installs delegates that exercise tier words: an entry naming
// one, a delegate harness whose default_model is one with its own table cell,
// and a direct value. The parent's own default_model is a tier word with a
// harness-layer cell.
func tierFixture(t *testing.T, parentDefault string) {
	t.Helper()
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	writeIncludedHarness(t, root, "tiered", mcpFields("a"))
	writeIncludedHarness(t, root, "dflt", mcpFields("b")+`,"default_model":"balanced","model_tiers":{"claude":{"balanced":"h-bal"}}`)
	writeIncludedHarness(t, root, "direct", mcpFields("c"))
	for _, n := range []string{"tiered", "dflt", "direct"} {
		installLocalHarness(t, filepath.Join(root, n), n)
	}
	writeIncludedHarness(t, root, "parent", `,"default_model":"`+parentDefault+`","model_tiers":{"claude":{"fast":"p-fast"}},"delegates_to":[
		{"git":"`+filepath.Join(root, "tiered")+`","model":"fast"},
		{"git":"`+filepath.Join(root, "dflt")+`"},
		{"git":"`+filepath.Join(root, "direct")+`","model":"entry-m"}
	]`)
	installLocalHarness(t, filepath.Join(root, "parent"), "parent")
}

func infoJSON(t *testing.T, id string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := cmdInfoTo([]string{id, "--format", "json"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	schema, err := clischema.Get("info")
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(any(v)); err != nil {
		t.Errorf("does not validate: %v\n%s", err, out.String())
	}
	return v
}

// A tier word, on an entry or as a harness's default_model, shows as the model
// it resolves to with the tier and the layer of the table cell, in text and
// JSON; a direct value shows none.
func TestInfoShowsTierWordsResolvedWithTierAndTableLayer(t *testing.T) {
	tierFixture(t, "fast")
	t.Setenv("YNH_VENDOR", "claude")

	var out bytes.Buffer
	if err := cmdInfoTo([]string{"local/parent"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Model:        p-fast (tier fast, harness table)\n") {
		t.Errorf("Model line missing the harness-layer tier:\n%s", out.String())
	}
	lines := infoSection(out.String(), "Delegates to")
	for i, want := range []string{
		"  model=haiku (entry; tier fast, builtin table)",
		"  model=h-bal (delegate default; tier balanced, harness table)",
		"  model=entry-m (entry)",
	} {
		if !strings.Contains(lines[i], want) {
			t.Errorf("line %d = %q, want it to contain %q", i, lines[i], want)
		}
	}
	if strings.Contains(lines[2], "tier") {
		t.Errorf("a direct value carries no tier: %q", lines[2])
	}

	v := infoJSON(t, "local/parent")
	h := v["harness"].(map[string]any)
	get := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	if get(h, "default_model") != "p-fast" || get(h, "default_model_tier") != "fast" || get(h, "default_model_table_from") != "harness" {
		t.Errorf("harness default fields = %v", h)
	}
	dels := h["delegates_to"].([]any)
	type want struct{ model, from, tier, tableFrom string }
	for i, w := range []want{
		{"haiku", "entry", "fast", "builtin"},
		{"h-bal", "delegate_default", "balanced", "harness"},
		{"entry-m", "entry", "", ""},
	} {
		d := dels[i].(map[string]any)
		if get(d, "model") != w.model || get(d, "model_from") != w.from || get(d, "model_tier") != w.tier || get(d, "model_table_from") != w.tableFrom {
			t.Errorf("delegate %d = %v, want %+v", i, d, w)
		}
	}
}

// A harness default_model with no cell on its vendor stays as named, with no
// tier fields, and a direct default_model carries none.
func TestInfoTierWordWithNoCellStaysAsNamedWithNoTierFields(t *testing.T) {
	for _, tc := range []struct{ model, vendor string }{
		{"deep", "opencode"}, // no cell for the vendor: unresolved
		{"my-model", "claude"},
	} {
		tierFixture(t, tc.model)
		t.Setenv("YNH_VENDOR", tc.vendor)
		var out bytes.Buffer
		if err := cmdInfoTo([]string{"local/parent"}, &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "Model:        "+tc.model+"\n") {
			t.Errorf("%s: want a bare Model line:\n%s", tc.model, out.String())
		}
		h := infoJSON(t, "local/parent")["harness"].(map[string]any)
		if h["default_model"] != tc.model || h["default_model_tier"] != nil || h["default_model_table_from"] != nil {
			t.Errorf("%s: harness default fields = %v", tc.model, h)
		}
	}
}
