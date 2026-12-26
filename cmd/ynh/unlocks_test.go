package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The block every acceptance route prints is the grantsFor table, rendered:
// held to a golden so a change to a grant shows in the diff (ynh #1007).
func TestUnlocksGolden(t *testing.T) {
	for name, manual := range map[string]bool{"unlocks": false, "unlocks_manual_approval": true} {
		var b bytes.Buffer
		printUnlocks(&b, manual)
		path := filepath.Join("testdata", name+".golden")
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if b.String() != string(want) {
			t.Errorf("%s differs:\n%s\nwant:\n%s", name, b.String(), want)
		}
	}
}

func TestUnlocksMatchGrantsFor(t *testing.T) {
	us := unlocksFor(false)
	if len(us) != len(grantVendors) {
		t.Fatalf("%d vendors, want %d", len(us), len(grantVendors))
	}
	for i, u := range us {
		if u.Vendor != grantVendors[i].name {
			t.Errorf("vendor %d = %s, want %s", i, u.Vendor, grantVendors[i].name)
		}
	}
	if !strings.Contains(strings.Join(us[2].Unlocks, ";"), "One-shot run approves every tool") {
		t.Errorf("copilot unlocks: %v", us[2].Unlocks)
	}
	for _, u := range unlocksFor(true)[:2] {
		for _, l := range u.Unlocks {
			if strings.HasPrefix(l, "Own MCP") {
				t.Errorf("%s still unlocks MCP with mcp_manual_approval", u.Vendor)
			}
		}
	}
}

func TestUnlocksJSONShape(t *testing.T) {
	data, err := json.Marshal(unlocksFor(false)[0])
	if err != nil || !strings.Contains(string(data), `"vendor":"claude"`) || !strings.Contains(string(data), `"unlocks":[`) {
		t.Errorf("json = %s, %v", data, err)
	}
}
