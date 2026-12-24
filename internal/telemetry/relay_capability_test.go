package telemetry

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRelayKeepsContentOut(t *testing.T) {
	const at = "http://127.0.0.1:4318"
	relay := func(caps string) string {
		return `{"capabilities":"0.2.0","relay":{"endpoint":"` + at + `"` + caps + `}}`
	}
	for _, c := range []struct {
		name, info, standing string
		want                 bool
	}{
		{"per-launch, new", `{"capabilities":"0.2.0"}`, "", true},
		{"per-launch, later major", `{"capabilities":"1.0.0"}`, "", true},
		{"per-launch, old", `{"capabilities":"0.1.0"}`, "", false},
		{"per-launch, none", `{}`, "", false},
		{"per-launch, not json", `ynr 0.6.1`, "", false},
		{"standing, new", relay(`,"capabilities":"0.2.0"`), at, true},
		{"standing, older relay under a new ynr", relay(""), at, false},
		{"standing, another endpoint", relay(`,"capabilities":"0.2.0"`), "http://127.0.0.1:9999", false},
		{"standing, none running", `{"capabilities":"0.2.0","relay":null}`, at, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			info := filepath.Join(dir, "info.json")
			if err := os.WriteFile(info, []byte(c.info), 0o600); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(dir, "ynr")
			if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec cat '"+info+"'\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			if got := RelayKeepsContentOut(bin, c.standing); got != c.want {
				t.Errorf("RelayKeepsContentOut = %v, want %v", got, c.want)
			}
		})
	}
}
