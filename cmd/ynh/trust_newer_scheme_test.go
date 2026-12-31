package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
)

// A record a newer ynh wrote is refused as that, not as a change in the
// harness, and nothing advises accepting it again (ynh #1540).
func TestNewerSchemeRecordIsNotReportedAsChanged(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	const id = "github.com/someone/harness"
	h := hookHarness("ynm hook a")
	store := trustStore{Version: 1, Harnesses: map[string]trustRecord{
		id: {Digest: "sha256:0123456789abcdef", Scheme: trustScheme + 1, AcceptedAt: "2026-11-01T00:00:00Z"},
	}}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		fmt.Sprintf("a newer ynh accepted it, under trust digest scheme %d", trustScheme+1),
		fmt.Sprintf("reads up to scheme %d", trustScheme),
		exe, "version " + config.Version,
		"fix PATH", "Do not accept it again",
	}
	check := func(surface, got string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s lacks %q:\n%s", surface, w, got)
			}
		}
		for _, bad := range []string{"differ from what you accepted", "changed since", "ynh trust accept"} {
			if strings.Contains(got, bad) {
				t.Errorf("%s says %q:\n%s", surface, bad, got)
			}
		}
	}

	st := trustStatusFor(id, h, store, nil)
	if st.State != trustNewerScheme || st.LegacyDigest {
		t.Fatalf("state %q legacy %v, want %q", st.State, st.LegacyDigest, trustNewerScheme)
	}
	err = installedGate(id, h, store)
	if !isUntrusted(err) {
		t.Fatalf("gate returned %v, want a refusal", err)
	}
	check("the gate", err.Error())
	check("trust show", showText(t, st))

	var ls bytes.Buffer
	if err := printTrustList(&ls, []trustStatus{st}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ls.String(), trustNewerScheme) {
		t.Errorf("trust ls does not show the state:\n%s", ls.String())
	}
	check("trust ls", ls.String())

	var js bytes.Buffer
	if err := writeJSON(io.Writer(&js), st); err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(js.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	note, _ := out["newer_scheme_note"].(string)
	check("the JSON note", note)
}

// A folder run's remote include is judged the same way.
func TestNewerSchemeIncludeRecord(t *testing.T) {
	r := remoteInclude{Key: "github.com/someone/inc"}
	store := trustStore{Harnesses: map[string]trustRecord{
		r.record(): {Digest: "sha256:0123456789abcdef", Scheme: trustScheme + 1},
	}}
	if got := includeState(store, r); got != trustNewerScheme {
		t.Errorf("include state %q, want %q", got, trustNewerScheme)
	}
}
