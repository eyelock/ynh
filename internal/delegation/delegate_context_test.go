package delegation

import "testing"

func TestDelegateContext(t *testing.T) {
	tests := []struct {
		name, vendor, level, from, model string
		applied, refused                 bool
	}{
		{name: "none named", vendor: "copilot", from: FromVendorDefault},
		{name: "a chosen level", vendor: "claude", level: "small", from: FromCall, applied: true},
		{name: "a default level", vendor: "codex", level: "large", from: FromDelegateDefault, applied: true},
		{name: "a call on a vendor with no setting", vendor: "copilot", level: "small", from: FromCall, refused: true},
		{name: "an entry on a vendor with no setting", vendor: "copilot", level: "small", from: FromEntry, refused: true},
		{name: "a default on a vendor with no setting", vendor: "copilot", level: "small", from: FromDelegateDefault},
		{name: "opencode with a model", vendor: "opencode", level: "small", from: FromEntry, model: "p/m", applied: true},
		{name: "opencode entry with no model", vendor: "opencode", level: "small", from: FromEntry, refused: true},
		{name: "opencode default with no model", vendor: "opencode", level: "small", from: FromDelegateDefault},
		{name: "not a level", vendor: "claude", level: "huge", from: FromDelegateDefault, refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			applied, err := DelegateContext(tt.vendor, tt.level, tt.from, tt.model)
			if applied != tt.applied || (err != nil) != tt.refused {
				t.Errorf("applied = %v, err = %v; want %v, refused %v", applied, err, tt.applied, tt.refused)
			}
		})
	}
}
