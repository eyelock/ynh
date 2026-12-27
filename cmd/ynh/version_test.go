package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/clischema"
	"github.com/eyelock/ynh/internal/config"
)

func TestCmdVersion_Text(t *testing.T) {
	var out, errb bytes.Buffer
	if err := cmdVersionTo(nil, &out, &errb); err != nil {
		t.Fatalf("cmdVersionTo: %v", err)
	}
	got := strings.TrimSpace(out.String())
	if got != config.Version {
		t.Errorf("text output = %q, want %q", got, config.Version)
	}
}

func TestCmdVersion_JSON(t *testing.T) {
	var out, errb bytes.Buffer
	if err := cmdVersionTo([]string{"--format", "json"}, &out, &errb); err != nil {
		t.Fatalf("cmdVersionTo: %v", err)
	}

	var payload struct {
		Version      string `json:"version"`
		Capabilities string `json:"capabilities"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v\nraw: %s", err, out.String())
	}

	if payload.Version != config.Version {
		t.Errorf("Version = %q, want %q", payload.Version, config.Version)
	}
	if payload.Capabilities != config.CapabilitiesVersion {
		t.Errorf("Capabilities = %q, want %q", payload.Capabilities, config.CapabilitiesVersion)
	}
	if payload.Capabilities == "" {
		t.Error("Capabilities must not be empty — structured consumers rely on this field for gating")
	}
}

func TestCmdVersion_InvalidFormat(t *testing.T) {
	var out, errb bytes.Buffer
	err := cmdVersionTo([]string{"--format", "yaml"}, &out, &errb)
	if err == nil {
		t.Fatal("expected error for unknown format")
	}
}

func TestCmdVersion_UnknownFlag(t *testing.T) {
	var out, errb bytes.Buffer
	err := cmdVersionTo([]string{"--bogus"}, &out, &errb)
	if err == nil {
		t.Fatal("expected error for unknown flag")
	}
}

// TestCmdVersion_JSONShapeStability pins the JSON field names. Downstream
// consumers decode this into their own struct; renaming a field is
// a breaking contract change that must be accompanied by a CapabilitiesVersion
// bump and a coordinated consumer release.
func TestCmdVersion_JSONShapeStability(t *testing.T) {
	var out, errb bytes.Buffer
	if err := cmdVersionTo([]string{"--format", "json"}, &out, &errb); err != nil {
		t.Fatal(err)
	}

	// Assert raw keys as strings to catch any rename.
	var raw map[string]any
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "capabilities"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("missing required key %q in version JSON", key)
		}
	}
}

// TestCmdVersion_JSONSchemaRoundTrip is the load-bearing drift-detection
// test: the live emission from cmdVersionTo must validate against the
// published version schema. If a field changes shape, this test fails before
// the change reaches downstream consumers.
func TestCmdVersion_JSONSchemaRoundTrip(t *testing.T) {
	var out, errb bytes.Buffer
	if err := cmdVersionTo([]string{"--format", "json"}, &out, &errb); err != nil {
		t.Fatalf("cmdVersionTo: %v", err)
	}
	var v any
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	schema, err := clischema.Get("version")
	if err != nil {
		t.Fatalf("Get version schema: %v", err)
	}
	if err := schema.Validate(v); err != nil {
		t.Errorf("live version JSON does not validate against schema: %v\noutput: %s", err, out.String())
	}
}

// The features a consumer can gate on ride in the version JSON, validate
// against the published schema, and include the two shipped so far. Text
// output is unchanged.
func TestCmdVersion_JSONFeatures(t *testing.T) {
	var out, errb bytes.Buffer
	if err := cmdVersionTo([]string{"--format", "json"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	schema, err := clischema.Get("version")
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(v); err != nil {
		t.Fatalf("version JSON with features does not validate: %v\n%s", err, out.String())
	}
	var payload struct {
		Features []string `json:"features"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	// Every shipped name: a name is never renamed or removed once it ships.
	for _, want := range []string{"agent-run-harness-path", "agent-run-fetches-includes", "trust-counts-composed-mcp-servers", "workspace-folders", "run-labels", "trust-gate", "ps-telemetry-session-id"} {
		if !slices.Contains(payload.Features, want) {
			t.Errorf("features %v is missing %q", payload.Features, want)
		}
	}
}
