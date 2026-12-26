package telemetry

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A run's turns, sensor verdicts and spent budget reach the spool as events
// in the run's span, and as counters, with only the attributes the registry
// declares and nothing from the run's content.
func TestRun_ProgressEventsAndMetrics(t *testing.T) {
	clearTelemetryEnv(t)
	spoolDir := filepath.Join(t.TempDir(), "spool")
	t.Setenv("YNR_SPOOL", spoolDir)
	tel := Setup("9.9.9", Options{}, &bytes.Buffer{})
	run := tel.StartRun()
	run.TurnEnded(1, AttrGenAIUsageInputTokens.Int64(10), AttrGenAIUsageOutputTokens.Int64(5))
	run.SensorChecked(1, "unit-tests", SensorVerdictFail)
	run.TurnEnded(2)
	run.SensorChecked(2, "unit-tests", SensorVerdictPass)
	run.BudgetSpent(2, "turns")
	run.Finish("turn_cap", false)
	tel.Shutdown()

	recs := readSpool(t, spoolDir)
	run0 := find(recs, "span", SpanRun)
	if run0 == nil {
		t.Fatal("no run span")
	}
	var turns, sensors, budgets int
	for _, r := range recs {
		if r.kind != "log" {
			continue
		}
		switch r.name {
		case EventRunTurnEnded:
			turns++
			if r.attrs["ynh.run.turn"] == nil {
				t.Errorf("turn event has no turn: %v", r.attrs)
			}
		case EventSensorChecked:
			sensors++
			if r.attrs["ynh.sensor.name"] != "unit-tests" || r.attrs["ynh.sensor.verdict"] == nil {
				t.Errorf("sensor event: %v", r.attrs)
			}
		case EventBudgetSpent:
			budgets++
			if r.attrs["ynh.run.bound_by"] != "turns" {
				t.Errorf("budget event: %v", r.attrs)
			}
		default:
			continue
		}
		if r.traceID != run0.traceID {
			t.Errorf("%s is not in the run's trace", r.name)
		}
	}
	if turns != 2 || sensors != 2 || budgets != 1 {
		t.Errorf("events: %d turns, %d sensors, %d budgets, want 2, 2, 1", turns, sensors, budgets)
	}

	var all strings.Builder
	entries, _ := os.ReadDir(spoolDir)
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(spoolDir, e.Name()))
		all.Write(b)
	}
	for _, name := range []string{MetricRunTurnCount, MetricSensorVerdictCount, MetricBudgetSpentCount} {
		if !strings.Contains(all.String(), `"name":"`+name+`"`) {
			t.Errorf("metric %s is not in the spool", name)
		}
	}
}

// With telemetry off the records are no-ops and nothing panics.
func TestRun_ProgressWithTelemetryOff(t *testing.T) {
	clearTelemetryEnv(t)
	tel := Setup("9.9.9", Options{}, &bytes.Buffer{})
	defer tel.Shutdown()
	run := tel.StartRun()
	run.TurnEnded(1)
	run.SensorChecked(1, "s", SensorVerdictPass)
	run.BudgetSpent(1, "tokens")
	run.Finish("converged", true)
}
