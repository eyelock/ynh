// Package modeltier gives the three reserved model words, fast, balanced and
// deep, a meaning on every vendor.
//
// Wherever a model is named (a call, a delegates_to entry, a delegate's
// default_model, `ynh run --model`, `ynh agent run --model`) one of the words
// stands for "a model of that tier", and the vendor model it becomes is read
// from a table: vendor, then tier, then vendor model. Any other value is a
// direct vendor value and passes through unchanged.
//
// The table has three layers, and a later one wins for the one cell it sets:
//
//  1. the built-in row the vendor's adapter owns (vendor.Adapter.ModelTiers);
//  2. the harness manifest's model_tiers;
//  3. the user's ynh config model_tiers.
//
// "Model tier" is always written in full: ynh #881 has support tiers.
package modeltier

import (
	"fmt"
	"sort"
	"strings"
)

// The reserved words.
const (
	Fast     = "fast"
	Balanced = "balanced"
	Deep     = "deep"
)

// Tiers is every reserved word, cheapest first.
var Tiers = []string{Fast, Balanced, Deep}

// Table is vendor, then model tier, then the vendor's model.
type Table = map[string]map[string]string

// Is reports whether v is a reserved model tier word.
func Is(v string) bool {
	switch v {
	case Fast, Balanced, Deep:
		return true
	}
	return false
}

// Check refuses a table that names a tier that is not fast, balanced or deep,
// or a vendor model that could not be one (empty, a leading "-", white space).
// where names the table in the error ("model_tiers", "config.json model_tiers").
func Check(t Table, where string) error {
	vendors := make([]string, 0, len(t))
	for v := range t {
		vendors = append(vendors, v)
	}
	sort.Strings(vendors)
	for _, v := range vendors {
		if v == "" {
			return fmt.Errorf("%s: a vendor name is empty", where)
		}
		for tier, model := range t[v] {
			if !Is(tier) {
				return fmt.Errorf("%s.%s: %q is not a model tier (fast, balanced or deep)", where, v, tier)
			}
			if err := checkVendorModel(model); err != nil {
				return fmt.Errorf("%s.%s.%s: %w", where, v, tier, err)
			}
		}
	}
	return nil
}

func checkVendorModel(m string) error {
	if m == "" {
		return fmt.Errorf("the model is empty")
	}
	if strings.HasPrefix(m, "-") {
		return fmt.Errorf("model %q starts with \"-\"", m)
	}
	for _, r := range m {
		if r <= ' ' || r == 0x7f {
			return fmt.Errorf("model %q holds white space or a control character", m)
		}
	}
	return nil
}

// The layers of the table a cell can come from, as model_table_from reports.
const (
	FromBuiltin = "builtin"
	FromHarness = "harness"
	FromUser    = "user"
)

// Resolution is a model resolved through the table: Model is the vendor model;
// Tier is the tier word that was named and TableFrom the layer whose cell
// supplied it, both empty when a direct value was named.
type Resolution struct {
	Model     string
	Tier      string
	TableFrom string
}

// Resolve is the vendor model for model on vendorName. A value that is not a
// model tier word comes back unchanged (and an empty one stays empty). A model
// tier word is looked up in user, then harness, then builtin, the first that
// has a cell for the vendor and tier; with no cell anywhere it is an error
// that says why, never an empty value and never a guess.
func Resolve(vendorName, model string, builtin map[string]string, harness, user Table) (string, error) {
	r, err := ResolveFrom(vendorName, model, builtin, harness, user)
	return r.Model, err
}

// ResolveFrom is Resolve that also says which tier was named and which layer
// of the table set the cell.
func ResolveFrom(vendorName, model string, builtin map[string]string, harness, user Table) (Resolution, error) {
	if !Is(model) {
		return Resolution{Model: model}, nil
	}
	if m := user[vendorName][model]; m != "" {
		return Resolution{m, model, FromUser}, nil
	}
	if m := harness[vendorName][model]; m != "" {
		return Resolution{m, model, FromHarness}, nil
	}
	if m := builtin[model]; m != "" {
		return Resolution{m, model, FromBuiltin}, nil
	}
	return Resolution{}, fmt.Errorf("model tier %q has no model for vendor %s: its adapter has no built-in row for it, and neither the harness's model_tiers nor the config's model_tiers sets %s.%s; name a model directly, or set model_tiers.%s.%s", model, vendorName, vendorName, model, vendorName, model)
}
