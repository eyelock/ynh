package a2aserve

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/modeltier"

	"github.com/a2aproject/a2a-go/v2/a2a"

	"github.com/eyelock/ynh/internal/delegation"
)

// tierResolver stands in for cmd/ynh's resolveDelegateModel: it maps the
// reserved words and passes anything else through.
func tierResolver(m string) (modeltier.Resolution, error) {
	switch m {
	case "fast":
		return modeltier.Resolution{Model: "mapped-fast", Tier: "fast", TableFrom: modeltier.FromBuiltin}, nil
	case "deep":
		return modeltier.Resolution{}, errors.New("model tier \"deep\" has no model for vendor codex")
	}
	return modeltier.Resolution{Model: m}, nil
}

// A delegation naming a model tier word (on the call, the entry or the
// delegate's default) starts with the vendor model the word maps to, and the
// record keeps which layer named it.
func TestAModelTierWordStartsTheDelegateOnTheMappedModel(t *testing.T) {
	for name, tt := range map[string]struct {
		call, entry, def string
		from             string
	}{
		"the call":     {call: "fast", from: delegation.FromCall},
		"the entry":    {entry: "fast", from: delegation.FromEntry},
		"the delegate": {def: "fast", from: delegation.FromDelegateDefault},
	} {
		t.Run(name, func(t *testing.T) {
			folder := setup(t)
			e := openFor(t, folder, "eno", "local/parent", func(o *Options) {
				o.Model, o.DefaultModel, o.Vendor = tt.entry, tt.def, "codex"
				o.ResolveModel = tierResolver
			})
			task := sendWith(t, e, tt.call, "")
			if task.Status.State != a2a.TaskStateCompleted {
				t.Fatalf("task %s: %v", task.Status.State, task.Status.Message)
			}
			rec := onlyRecord(t)
			if rec.Model != "mapped-fast" || rec.ModelFrom != tt.from || rec.Vendor != "codex" {
				t.Errorf("record = model %q (%s) on %q; want mapped-fast from %s on codex", rec.Model, rec.ModelFrom, rec.Vendor, tt.from)
			}
			if rec.ModelTier != "fast" || rec.ModelTableFrom != modeltier.FromBuiltin {
				t.Errorf("record = tier %q from the %q table; want fast from builtin", rec.ModelTier, rec.ModelTableFrom)
			}
		})
	}
}

// A direct vendor model is passed unchanged, and a tier with no model is
// refused with its reason before any record or process exists.
func TestAModelTierWithNoModelIsRefusedBeforeAnythingStarts(t *testing.T) {
	folder := setup(t)
	e := openFor(t, folder, "eno", "local/parent", func(o *Options) { o.ResolveModel = tierResolver; o.Vendor = "codex" })
	task := sendWith(t, e, "deep", "")
	msg := ""
	if task.Status.Message != nil {
		msg = messageText(task.Status.Message)
	}
	if task.Status.State != a2a.TaskStateFailed || !strings.Contains(msg, "no model for vendor codex") {
		t.Fatalf("got %s %q, want failed with the reason", task.Status.State, msg)
	}
	if len(records(t)) != 0 {
		t.Errorf("a refused tier left records behind: %v", records(t))
	}
	other := sendWith(t, e, "gpt-direct", "")
	if other.Status.State != a2a.TaskStateCompleted {
		t.Fatalf("direct model: %s %v", other.Status.State, other.Status.Message)
	}
	if rec := onlyRecord(t); rec.Model != "gpt-direct" {
		t.Errorf("a direct model must pass unchanged, got %q", rec.Model)
	}
}

// The branch that queues a task at a live session resolves the entry's tier
// word too: when the session ends and the task falls back to headless, it
// opens on the mapped model, never on the word.
func TestAQueuedTaskFallsBackOnTheMappedModel(t *testing.T) {
	folder := setup(t)
	end, _ := liveSession(t, "eno-1", "eno")
	e := openFor(t, folder, "eno", "local/parent", func(o *Options) {
		o.Model, o.Vendor = "fast", "codex"
		o.ResolveModel = tierResolver
	})
	c, ctx := client(t, e, e.Token)
	task := send(t, c, ctx, "", "echo hi", true)
	_, path := recordOf(t, task)
	end()
	deadline := time.Now().Add(15 * time.Second)
	for {
		cur, err := delegation.Reconcile(path)
		if err != nil {
			t.Fatal(err)
		}
		if cur.Route == delegation.RouteHeadless {
			if cur.Model != "mapped-fast" || cur.ModelFrom != delegation.FromEntry {
				t.Errorf("after the fallback the record has model %q (%s); want mapped-fast from entry", cur.Model, cur.ModelFrom)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("route stayed %s", cur.Route)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
