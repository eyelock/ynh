package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/modeltier"
	"github.com/eyelock/ynh/internal/plugin"
)

// The delegate harness's model_tiers sit above the adapter's row and below
// the user's config, cell by cell.
func TestResolveDelegateModelLayers(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	h := &harness.Harness{Manifest: &plugin.HarnessJSON{ModelTiers: modeltier.Table{"codex": {"fast": "harness-fast"}}}}
	if got, err := resolveDelegateModel("codex", "fast", h); err != nil || got != "harness-fast" {
		t.Errorf("harness must win over the adapter row, got %q, %v", got, err)
	}
	if got, err := resolveDelegateModel("codex", "balanced", h); err != nil || got != "gpt-5.6-terra" {
		t.Errorf("a cell the harness leaves unset falls to the adapter row, got %q, %v", got, err)
	}
	if got, err := resolveDelegateModel("codex", "fast", nil); err != nil || got != "gpt-6-luna" {
		t.Errorf("no harness layer: the adapter row, got %q, %v", got, err)
	}
	if _, err := resolveDelegateModel("codex", "deep", h); err == nil || !strings.Contains(err.Error(), "model_tiers.codex.deep") {
		t.Errorf("an unset tier must be refused naming its key, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("YNH_HOME"), "config.json"), []byte(`{"model_tiers":{"codex":{"fast":"user-fast"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if cfg, err := config.Load(); err != nil || cfg.ModelTiers["codex"]["fast"] != "user-fast" {
		t.Fatalf("config not loaded: %v %v", cfg, err)
	}
	if got, err := resolveDelegateModel("codex", "fast", h); err != nil || got != "user-fast" {
		t.Errorf("the user's config must win over the harness, got %q, %v", got, err)
	}
}

// `ynh delegate-run start` for a delegate on Codex whose own harness sets
// model_tiers: a tier word named by the call or by the entry is written to the
// record as the mapped model, and the `ynh run` the supervisor launches is
// given that model as --model, never the word.
func TestDelegateRunStartStartsTheVendorOnTheMappedModel(t *testing.T) {
	for name, tt := range map[string]struct {
		entryModel, callModel string
		want                  string
	}{
		"the call names a tier":  {callModel: "fast", want: "harness-fast"},
		"the entry names a tier": {entryModel: `,"model":"balanced"`, want: "gpt-5.6-terra"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			t.Setenv("YNH_VENDOR", "codex")
			root := t.TempDir()
			writeIncludedHarness(t, root, "reviewer", mcpFields("r")+`,"model_tiers":{"codex":{"fast":"harness-fast"}}`)
			id := installLocalHarness(t, filepath.Join(root, "reviewer"), "reviewer")
			writeIncludedHarness(t, root, "parent", `,"delegates_to":[{"git":"..","path":"reviewer"`+tt.entryModel+`}]`)
			installLocalHarness(t, filepath.Join(root, "parent"), "parent")
			if err := saveTrustStore(accepted(t, id)); err != nil {
				t.Fatal(err)
			}
			args := []string{"start", "--parent", "local/parent", "--entry", "0", "--task", "go", "--folder", t.TempDir()}
			if tt.callModel != "" {
				args = append(args, "--model", tt.callModel)
			}
			t.Cleanup(func() {
				if es, _ := filepath.Glob(filepath.Join(delegation.Dir(), "*", "*", "*.json")); len(es) > 0 {
					for _, p := range es {
						rec, _ := delegation.Cancel(p)
						// Cancelling only signals the run; wait for its
						// supervisor to exit so it is not still writing into
						// the temp dirs when they are removed.
						if rec != nil && rec.Pid > 1 {
							for i := 0; i < 200 && syscall.Kill(rec.Pid, 0) == nil; i++ {
								time.Sleep(50 * time.Millisecond)
							}
						}
					}
				}
			})
			var out bytes.Buffer
			if err := cmdDelegateRunTo(args, &out); err != nil {
				t.Fatal(err)
			}
			var started map[string]string
			if err := json.Unmarshal(out.Bytes(), &started); err != nil {
				t.Fatal(err)
			}
			rec, err := delegation.Load(started["record"])
			if err != nil {
				t.Fatal(err)
			}
			if rec.Model != tt.want || rec.Vendor != "codex" {
				t.Fatalf("record model = %q on %q, want %q on codex", rec.Model, rec.Vendor, tt.want)
			}
			if got := delegateRunArgs(rec); !contains(got, "--model="+tt.want) {
				t.Errorf("the delegate's ynh run gets %v, want --model=%s", got, tt.want)
			}
		})
	}
}

// A tier the delegate's vendor has no model for is refused before a record
// exists.
func TestDelegateRunStartRefusesATierWithNoModel(t *testing.T) {
	delegateRunSetup(t, false)
	folder := t.TempDir()
	var out bytes.Buffer
	err := cmdDelegateRunTo([]string{"start", "--parent", "local/parent", "--entry", "0", "--task", "go", "--folder", folder, "--model", "deep"}, &out)
	if err == nil || !strings.Contains(err.Error(), "model_tiers.codex.deep") {
		t.Fatalf("want the tier refusal naming codex.deep, got %v", err)
	}
	if es, _ := os.ReadDir(delegation.Dir()); len(es) != 0 {
		t.Errorf("a refused start left records behind: %v", es)
	}
}

// The resolver reports the tier named and the layer of the table that set the
// cell, and nothing for a direct value.
func TestResolveDelegateModelFromReportsTierAndLayer(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	h := &harness.Harness{Manifest: &plugin.HarnessJSON{ModelTiers: modeltier.Table{"codex": {"fast": "harness-fast"}}}}
	for _, tt := range []struct {
		vendor, model string
		h             *harness.Harness
		want          modeltier.Resolution
	}{
		{"codex", "fast", h, modeltier.Resolution{Model: "harness-fast", Tier: "fast", TableFrom: modeltier.FromHarness}},
		{"codex", "fast", nil, modeltier.Resolution{Model: "gpt-6-luna", Tier: "fast", TableFrom: modeltier.FromBuiltin}},
		{"codex", "gpt-5.4", h, modeltier.Resolution{Model: "gpt-5.4"}},
	} {
		got, err := resolveDelegateModelFrom(tt.vendor, tt.model, tt.h)
		if err != nil || got != tt.want {
			t.Errorf("%s %s = %+v, %v; want %+v", tt.vendor, tt.model, got, err, tt.want)
		}
	}
}
