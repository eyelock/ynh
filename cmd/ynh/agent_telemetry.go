package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/eyelock/ynh/internal/agent"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/namespace"
	"github.com/eyelock/ynh/internal/telemetry"
	"github.com/eyelock/ynh/internal/warn"
)

// telemetryOptions tunes the spool. Production uses the format's defaults;
// tests shrink the caps to reach them.
var telemetryOptions telemetry.Options

// runOutcomes is ynh's outcome vocabulary for a run, one word per exit code
// (docs/agent.md, "Exit codes"), as the registry declares ynh.run.outcome.
var runOutcomes = map[int]string{
	agent.ExitConverged:        telemetry.RunOutcomeConverged,
	agent.ExitRefused:          telemetry.RunOutcomeRefused,
	agent.ExitIterationCap:     telemetry.RunOutcomeTurnCap,
	agent.ExitTokenBudget:      telemetry.RunOutcomeTokenBudget,
	agent.ExitWallClock:        telemetry.RunOutcomeWallClock,
	agent.ExitStuck:            telemetry.RunOutcomeStuck,
	agent.ExitTamper:           telemetry.RunOutcomeTamper,
	agent.ExitPlanIterationCap: telemetry.RunOutcomePlanIterationCap,
	agent.ExitWorkerError:      telemetry.RunOutcomeWorkerError,
	agent.ExitResumeError:      telemetry.RunOutcomeResumeError,
	agent.ExitGateError:        telemetry.RunOutcomeGateError,
	agent.ExitUserAborted:      telemetry.RunOutcomeUserAborted,
	agent.ExitInterrupted:      telemetry.RunOutcomeInterrupted,
}

// runOutcome names a run's exit code.
func runOutcome(code int) string {
	if o, ok := runOutcomes[code]; ok {
		return o
	}
	return telemetry.RunOutcomeUnknown
}

// Every attribute below is an id, a name, an enum or a count (contract rule
// 10). The task, the prompt, the run's error text and every path (worktree,
// session directory, --resume, --emit-jsonl) are deliberately absent.

// runStartAttributes describes the run as it was asked for, before it starts.
func runStartAttributes(opts agent.RunOptions) []attribute.KeyValue {
	var attrs []attribute.KeyValue
	add := func(k attribute.Key, v string) {
		if v != "" {
			attrs = append(attrs, k.String(v))
		}
	}
	// Only a canonical id: anything else is refused before it loads, and a
	// value that is not an id could be a path.
	if namespace.Classify(opts.HarnessName) == namespace.RefID {
		add(telemetry.AttrHarnessName, opts.HarnessName)
	}
	add(telemetry.AttrRunFocus, opts.Focus)
	add(telemetry.AttrRunProfile, opts.Profile)
	add(telemetry.AttrRunVendor, opts.Backend)
	add(telemetry.AttrGenAIRequestModel, opts.Model)
	add(telemetry.AttrRunEffortRequested, opts.Effort)
	if opts.Resume != "" {
		attrs = append(attrs, telemetry.AttrRunResumed.Bool(true))
	}
	return attrs
}

// runEndAttributes describes the run as it ended, from its result.
func runEndAttributes(r *agent.RunResult) []attribute.KeyValue {
	attrs := []attribute.KeyValue{
		telemetry.AttrProcessExitCode.Int(r.ExitCode),
		telemetry.AttrRunTurns.Int(r.Consumed.Turns),
	}
	add := func(k attribute.Key, v string) {
		if v != "" {
			attrs = append(attrs, k.String(v))
		}
	}
	add(telemetry.AttrRunSessionID, r.SessionID)
	add(telemetry.AttrRunVendor, r.Backend)
	add(telemetry.AttrGenAIResponseModel, r.Model)
	add(telemetry.AttrGenAIRequestModel, r.ModelRequested)
	add(telemetry.AttrRunEffort, r.Effort)
	add(telemetry.AttrRunEffortRequested, r.EffortRequested)
	add(telemetry.AttrRunBoundBy, r.BoundBy)
	if h := r.Harness; h != nil {
		// The same rule as at the start: a harness given by path is reported
		// by its manifest name, which is not an id, so it is left out.
		if namespace.Classify(h.Name) == namespace.RefID {
			add(telemetry.AttrHarnessName, h.Name)
		}
		add(telemetry.AttrHarnessVersion, h.Version)
		add(telemetry.AttrHarnessCommit, h.SHA)
	}
	// Token counts only as the backend reported them, never a zero nobody
	// measured. gen_ai.usage.input_tokens includes cached tokens, which ynh
	// keeps beside its input count rather than in it.
	c := r.Consumed
	if c.InputTokens != nil {
		input := *c.InputTokens
		if c.CacheReadTokens != nil {
			input += *c.CacheReadTokens
			attrs = append(attrs, telemetry.AttrGenAIUsageCacheReadInputTokens.Int64(*c.CacheReadTokens))
		}
		if c.CacheCreationTokens != nil {
			input += *c.CacheCreationTokens
			attrs = append(attrs, telemetry.AttrGenAIUsageCacheCreationInputTokens.Int64(*c.CacheCreationTokens))
		}
		attrs = append(attrs, telemetry.AttrGenAIUsageInputTokens.Int64(input))
	}
	if c.OutputTokens != nil {
		attrs = append(attrs, telemetry.AttrGenAIUsageOutputTokens.Int64(*c.OutputTokens))
	}
	if c.CostUSD != nil {
		attrs = append(attrs, telemetry.AttrRunCostUSD.Float64(*c.CostUSD))
	}
	return attrs
}

// runTelemetry gives the agent loop the run's trace context and spool for
// each process it starts, naming the spans from ynh's constants, and the
// run's relay when the telemetry relay setting is on.
type runTelemetry struct {
	run   *telemetry.Run
	relay *runRelay // nil when the setting is off
}

func (r runTelemetry) WorkerEnv() []string { return r.run.WorkerEnv() }

func (r runTelemetry) RelayEndpoint(backend string) string { return r.relay.endpoint(backend) }

func (r runTelemetry) RelayToolDetails() bool { return r.relay != nil && r.relay.toolDetails }

func (r runTelemetry) StartCall(_ string, turn int) ([]string, func(string, bool)) {
	return r.run.StartCall(telemetry.SpanCheck, telemetry.AttrRunTurn.Int(turn))
}

func (r runTelemetry) TurnEnded(turn int, u *agent.Usage) {
	var attrs []attribute.KeyValue
	if u != nil {
		// As on the run: gen_ai.usage.input_tokens includes cached tokens.
		attrs = append(attrs,
			telemetry.AttrGenAIUsageInputTokens.Int64(u.InputTokens+u.CacheTokens+u.CacheCreationTokens),
			telemetry.AttrGenAIUsageOutputTokens.Int64(u.OutputTokens))
	}
	r.run.TurnEnded(turn, attrs...)
}

func (r runTelemetry) SensorChecked(turn int, sensor, verdict string) {
	r.run.SensorChecked(turn, sensor, verdict)
}

func (r runTelemetry) BudgetSpent(turn int, boundBy string) { r.run.BudgetSpent(turn, boundBy) }

// The relay's bounds. Tests shorten them.
var (
	relayReadyTimeout = telemetry.RelayReadyTimeout
	relayStopTimeout  = telemetry.RelayStopTimeout
	// relayReadyAfter is the clock behind relayReadyTimeout. A test replaces it
	// so the wait ends only once the relay stub has run, not after a bound a
	// loaded machine can spend before the stub's first line (ynh #1027).
	relayReadyAfter = time.After
)

// telemetryRelayEnv names the telemetry relay setting's variable.
const telemetryRelayEnv = "YNH_TELEMETRY_RELAY"

// telemetryRelaySetting resolves the telemetry relay setting: the
// --telemetry-relay flag, else YNH_TELEMETRY_RELAY, else "telemetry_relay"
// in config.json, else off. The variable can also turn off what the
// configuration turns on. A value it does not recognise is a note, and off.
// An unreadable config.json leaves the setting off: telemetry never fails a
// run, and every other command reports the file.
func telemetryRelaySetting(flag bool, stderr io.Writer) bool {
	if flag {
		return true
	}
	if v, ok := os.LookupEnv(telemetryRelayEnv); ok && v != "" {
		switch strings.ToLower(v) {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
		warn.Print(stderr, warn.Warning{
			Message: fmt.Sprintf("%s=%q is not on or off; the telemetry relay stays off", telemetryRelayEnv, v),
			Fix:     fmt.Sprintf("set %s to on or off", telemetryRelayEnv),
		})
		return false
	}
	cfg, err := config.Load()
	return err == nil && cfg.TelemetryRelay
}

// relayDestination is where the run's telemetry goes: a *telemetry.Telemetry
// for `ynh agent run`, or the chosen destination for `ynh run`, which writes
// no records of its own.
type relayDestination interface {
	Destination() telemetry.Destination
	SpoolDir() string
	// OperatorOTLP is true when the operator set OTEL_EXPORTER_OTLP_*, even
	// when ynh's own record goes to the spool (grpc, or another protocol its
	// exporter cannot speak).
	OperatorOTLP() bool
}

// runRelay is the `ynr relay` for one run. It starts when the loop is about
// to start the worker, only if the conditions hold, and is stopped once the
// worker has exited. When a condition fails, or the relay cannot start,
// the run carries on without the vendor's own telemetry, after one note.
type runRelay struct {
	tel    relayDestination
	stderr io.Writer
	// supported reports whether ynh configures backend's telemetry for this
	// kind of run; nil means agent.SupportsTelemetryRelay (`ynh agent run`).
	supported func(backend string) bool
	// sandbox is the run's --sandbox. Under srt the worker cannot reach a
	// loopback relay, so none is started.
	sandbox string
	// standing is a configured standing relay endpoint. When set, the vendor
	// is pointed at it and no relay is started.
	standing string
	// sessionID is the launch's ynh.session.id, which a per-launch relay
	// stamps on every record it writes (ynr's --resource-attr). Empty means
	// none is passed. A standing relay gets nothing: it serves many seats.
	sessionID string
	// toolDetails is set when Claude Code is pointed at a relay that keeps
	// tool inputs and error strings out (telemetry.RelayKeepsContentOut).
	toolDetails bool
	// endpointURL is the standing endpoint once it has passed the checks.
	endpointURL string

	once  sync.Once
	relay *telemetry.Relay
	// sigs holds SIGINT and SIGTERM while the relay runs. The loop handles
	// them itself; this keeps a signal that arrives after the loop has
	// returned from killing ynh before it has stopped the relay.
	sigs chan os.Signal
}

// endpoint starts the relay, the first time it is asked, and returns its
// endpoint, or "" when there is none.
func (r *runRelay) endpoint(backend string) string {
	if r == nil {
		return ""
	}
	r.once.Do(func() { r.start(backend) })
	if r.endpointURL != "" {
		return r.endpointURL
	}
	if r.relay == nil {
		return ""
	}
	return r.relay.Endpoint
}

func (r *runRelay) start(backend string) {
	// OTEL_SDK_DISABLED=true: no relay, no standing endpoint, no note.
	if telemetry.SDKDisabled() {
		return
	}
	what := "the telemetry relay is on"
	if r.standing != "" {
		what = "a standing relay endpoint is set"
	}
	skip := func(why string) {
		_, _ = fmt.Fprintf(r.stderr, "ynh: %s, but %s; the run continues without %s's own telemetry\n", what, why, backend)
	}
	supported := r.supported
	if supported == nil {
		supported = agent.SupportsTelemetryRelay
	}
	if !supported(backend) {
		skip("ynh does not configure " + backend + "'s telemetry yet")
		return
	}
	// srt's settings can allow the relay's 127.0.0.1:<port>, but only for
	// what goes through srt's proxy, and srt sets NO_PROXY to cover
	// 127.0.0.1 and localhost inside the sandbox. A client that honours it
	// dials the relay directly, which the sandbox refuses (seatbelt on
	// macOS, a network namespace on Linux). The one direct opening,
	// network.allowLocalBinding, opens every loopback port on macOS and
	// none on Linux. So the relay is skipped rather than started
	// unreachable (see docs/telemetry.md).
	if r.sandbox == "srt" {
		skip("--sandbox srt would block the worker from reaching it")
		return
	}
	// Only into the spool. An operator's OTEL_EXPORTER_OTLP_* is their
	// choice, and the vendor reads it for itself (contract rule 1), whatever
	// protocol it names: ynh's own record may go to the spool for grpc (or
	// another protocol it cannot speak), but the vendor's telemetry stays the operator's.
	if r.tel.OperatorOTLP() {
		skip("OTEL_EXPORTER_OTLP_* is set, so the vendor's telemetry is left to it")
		return
	}
	if r.standing != "" {
		// A standing relay writes to its own spool: no spool folder here,
		// and no relay to start or stop.
		r.endpointURL = r.standing
		if bin, err := exec.LookPath("ynr"); err == nil && backend == "claude" {
			r.toolDetails = telemetry.RelayKeepsContentOut(bin, r.standing)
		}
		return
	}
	switch r.tel.Destination() {
	case telemetry.DestinationNone:
		skip("there is no spool folder (YNR_SPOOL, or $XDG_STATE_HOME/ynr/spool/local)")
		return
	}
	bin, err := exec.LookPath("ynr")
	if err != nil {
		skip("ynr is not on PATH")
		return
	}
	relay, err := r.startWithSession(bin)
	if err != nil {
		skip(err.Error())
		return
	}
	r.sigs = make(chan os.Signal, 1)
	signal.Notify(r.sigs, syscall.SIGINT, syscall.SIGTERM)
	r.relay = relay
	r.toolDetails = backend == "claude" && telemetry.RelayKeepsContentOut(bin, "")
}

// startWithSession starts the per-launch relay with the launch's session id
// as a resource attribute, so every vendor record names the session. A ynr
// that does not take the option (older than the release carrying ynr's
// --resource-attr) refuses it, so the relay is started again without it, with
// one note: the run never fails over it.
func (r *runRelay) startWithSession(bin string) (*telemetry.Relay, error) {
	if r.sessionID == "" {
		return telemetry.StartRelayAfter(bin, r.tel.SpoolDir(), relayReadyTimeout, relayReadyAfter)
	}
	relay, err := telemetry.StartRelayAfter(bin, r.tel.SpoolDir(), relayReadyTimeout, relayReadyAfter,
		"--resource-attr", string(telemetry.AttrSessionID)+"="+r.sessionID)
	if err == nil {
		return relay, nil
	}
	// Only a relay that starts without the option shows the note; one that
	// fails either way is the run's one "continues without" note.
	relay, rerr := telemetry.StartRelayAfter(bin, r.tel.SpoolDir(), relayReadyTimeout, relayReadyAfter)
	if rerr != nil {
		return nil, rerr
	}
	_, _ = fmt.Fprintf(r.stderr, "ynh: the telemetry relay would not take %s (%v); it started without, so the vendor's records do not name the session (ynr 0.5.0 or later takes it)\n", telemetry.AttrSessionID, err)
	return relay, nil
}

// stop stops the relay, if one is running, within relayStopTimeout. It is
// safe to call more than once and on a nil runRelay. A relay that died
// during the run, or did not stop cleanly, is reported in one note; the
// run's result and exit code are not touched.
func (r *runRelay) stop() {
	if r == nil || r.relay == nil {
		return
	}
	if err := r.relay.Stop(relayStopTimeout); err != nil {
		_, _ = fmt.Fprintf(r.stderr, "ynh: telemetry relay: %v\n", err)
	}
	signal.Stop(r.sigs)
}
