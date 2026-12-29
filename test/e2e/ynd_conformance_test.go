//go:build e2e

package e2e

import (
	"encoding/json"
	"testing"
)

// TestYnd_Conformance_BuiltInVectors runs the shipped vectors against the built
// ynh and ynd: none fails, and the marketplace shape statements pass.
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
	for _, id := range []string{"marketplace/2.1", "marketplace/2.2", "marketplace/2.3"} {
		assertEqual(t, id, status[id], "pass")
	}
}
