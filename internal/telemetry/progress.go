package telemetry

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
)

// instruments are the metrics ynh records, declared in the registry. They are
// no-ops until telemetry has a destination.
type instruments struct {
	turns    metric.Int64Counter
	verdicts metric.Int64Counter
	budgets  metric.Int64Counter
}

func newInstruments(m metric.Meter) instruments {
	// Creating a counter on a meter never fails in practice; a nil counter
	// would panic, so on error the no-op meter's counter stands in.
	counter := func(name, unit, brief string) metric.Int64Counter {
		c, err := m.Int64Counter(name, metric.WithUnit(unit), metric.WithDescription(brief))
		if err != nil {
			c, _ = noopMeter().Int64Counter(name)
		}
		return c
	}
	return instruments{
		turns:    counter(MetricRunTurnCount, "{turn}", "Worker turns taken, counted as each ends."),
		verdicts: counter(MetricSensorVerdictCount, "{verdict}", "Sensor verdicts the gate gave."),
		budgets:  counter(MetricBudgetSpentCount, "{budget}", "Budgets spent, which end the run."),
	}
}

// TurnEnded records that worker turn ended: the ynh.run.turn.ended event and
// the turn count. attrs are the turn's own token counts, when the backend
// reported them.
func (r *Run) TurnEnded(turn int, attrs ...attribute.KeyValue) {
	st := r.t.state()
	st.inst.turns.Add(context.Background(), 1)
	r.event(EventRunTurnEnded, append([]attribute.KeyValue{AttrRunTurn.Int(turn)}, attrs...))
}

// SensorChecked records the gate's verdict on one sensor after turn.
func (r *Run) SensorChecked(turn int, name, verdict string) {
	st := r.t.state()
	st.inst.verdicts.Add(context.Background(), 1,
		metric.WithAttributes(AttrSensorVerdict.String(verdict)))
	r.event(EventSensorChecked, []attribute.KeyValue{
		AttrRunTurn.Int(turn), AttrSensorName.String(name), AttrSensorVerdict.String(verdict),
	})
}

// BudgetSpent records that the budget named by boundBy (turns, tokens or
// wall_clock) ended the run after turn.
func (r *Run) BudgetSpent(turn int, boundBy string) {
	st := r.t.state()
	st.inst.budgets.Add(context.Background(), 1,
		metric.WithAttributes(AttrRunBoundBy.String(boundBy)))
	r.event(EventBudgetSpent, []attribute.KeyValue{AttrRunTurn.Int(turn), AttrRunBoundBy.String(boundBy)})
}

// event emits a log record named name inside the run's span. With telemetry
// off the logger is a no-op.
func (r *Run) event(name string, attrs []attribute.KeyValue) {
	st := r.t.state()
	r.mu.Lock()
	ctx, finished := r.ctx, r.finished
	r.mu.Unlock()
	if finished || ctx == nil {
		return
	}
	emit(ctx, st.logger, name, time.Now(), attrs)
}

func noopMeter() metric.Meter { return metricnoop.NewMeterProvider().Meter(ScopeName) }
