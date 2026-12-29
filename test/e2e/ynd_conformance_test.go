//go:build e2e

package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestYnd_Conformance_BuiltInVectors runs the shipped vectors against the built
// ynh and ynd: none fails, and every marketplace statement passes or is open.
func TestYnd_Conformance_BuiltInVectors(t *testing.T) {
	stdout, _ := mustRunYnd(t, "conformance", "--format", "json")

	var report struct {
		Specs []struct {
			Spec       string `json:"spec"`
			Statements []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"statements"`
		} `json:"specs"`
		Summary struct {
			Fail int `json:"fail"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("conformance report is not JSON: %v\n%s", err, stdout)
	}
	assertEqual(t, "summary.fail", report.Summary.Fail, 0)

	status := map[string]string{}
	for _, s := range report.Specs {
		for _, st := range s.Statements {
			status[s.Spec+"/"+st.ID] = st.Status
		}
	}
	// The two statements with a case on an open point of the spec.
	open := map[string]bool{"marketplace/4.1": true, "marketplace/5.2": true}
	checked := 0
	for id, got := range status {
		if !strings.HasPrefix(id, "marketplace/") {
			continue
		}
		want := "pass"
		if open[id] {
			want = "open"
		}
		assertEqual(t, id, got, want)
		checked++
	}
	if checked == 0 {
		t.Fatal("no marketplace statement in the report")
	}
	// Spec 8's vectors so far: a launch's records, and the off switch.
	assertEqual(t, "telemetry/2.6", status["telemetry/2.6"], "pass")
	assertEqual(t, "telemetry/6.5", status["telemetry/6.5"], "pass")
}
