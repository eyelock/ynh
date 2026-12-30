// Package telemetry sets up OpenTelemetry for `ynh agent run`, the one ynh
// command that lives long enough to report, under the sibling
// instrumentation contract (ynr ADR-006). See docs/telemetry.md.
//
// Nothing here may change what a run does. Setup never fails, every flush is
// bounded, and with no destination it returns no-op providers and the run
// is exactly as it was without telemetry.
package telemetry

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/eyelock/ynh/internal/warn"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otellog "go.opentelemetry.io/otel/log"
	lognoop "go.opentelemetry.io/otel/log/noop"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.41.0"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	spool "github.com/eyelock/ynr/spoolexporter"
)

// Destination is where telemetry goes, chosen once at process start.
type Destination string

const (
	// DestinationNone writes nothing: no spool and no OTLP endpoint.
	DestinationNone Destination = "none"
	// DestinationSpool writes OTLP JSON lines into a spool folder.
	DestinationSpool Destination = "spool"
	// DestinationOTLP is an operator's OTEL_EXPORTER_OTLP_* endpoint, sent to
	// over OTLP/HTTP with JSON or protobuf bodies, as OTEL_EXPORTER_OTLP_PROTOCOL
	// asks (http/json or http/protobuf). A setting that exporter cannot honour
	// (custom certificates, compression) writes nothing and says so; a protocol it
	// cannot speak (grpc) goes to the spool instead.
	DestinationOTLP Destination = "otlp"
)

// FlushTimeout bounds every flush to disk, including the one on exit.
const FlushTimeout = 2 * time.Second

// SDKDisabled reports whether OTEL_SDK_DISABLED is "true", the OpenTelemetry
// standard switch (case-insensitive, as the specification has it). With it
// set ynh writes no record and starts no relay. It leaves the vendor's
// environment as it found it, except that it removes an inherited
// YNR_RESOURCE_ATTRIBUTES. Any other value, including an unset or empty
// one, leaves telemetry as it was.
func SDKDisabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("OTEL_SDK_DISABLED")), "true")
}

// ChooseDestination applies the contract's order: the operator's
// OTEL_EXPORTER_OTLP_* (an endpoint is set, or a setting the exporter cannot
// honour, which is still the operator's choice; an endpoint an enclosing ynh
// set for its relay is not theirs, see RelayWiredEnv), then YNR_SPOOL, then the laptop default
// $XDG_STATE_HOME/ynr/spool/local if that folder exists, then nothing. It
// returns the spool folder, made absolute, for DestinationSpool.
func ChooseDestination() (Destination, string) {
	if SDKDisabled() {
		return DestinationNone, ""
	}
	if _, configured, unsupported := spool.HTTPOptionsFromEnv(operatorEnv); configured || unsupported != "" {
		return DestinationOTLP, ""
	}
	if dir := spoolFolder(); dir != "" {
		return DestinationSpool, dir
	}
	return DestinationNone, ""
}

// spoolFolder is the spool folder a run writes to when the operator chose no
// OTLP endpoint: YNR_SPOOL, made absolute (children are handed this folder and
// run in other directories), else the laptop default if that folder exists,
// else "".
func spoolFolder() string {
	if dir := os.Getenv("YNR_SPOOL"); dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		return dir
	}
	if dir := defaultSpool(); dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// protocolUnsupported reports whether the operator's OTLP protocol (general or
// per-signal) is one the exporter cannot speak (anything but http/json and
// http/protobuf, in practice grpc), and names the first such variable.
func protocolUnsupported(getenv func(string) string) (string, bool) {
	for _, name := range []string{"OTEL_EXPORTER_OTLP_PROTOCOL", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL", "OTEL_EXPORTER_OTLP_METRICS_PROTOCOL"} {
		if v := strings.TrimSpace(getenv(name)); v != "" && !strings.EqualFold(v, "http/json") && !strings.EqualFold(v, "http/protobuf") {
			return name, true
		}
	}
	return "", false
}

// defaultSpool is $XDG_STATE_HOME/ynr/spool/local. The XDG specification
// ignores a relative XDG_STATE_HOME, and so does this.
func defaultSpool() string {
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return ""
		}
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "ynr", "spool", "local")
}

// RecheckInterval is how often a process that found no destination looks
// again for the spool folder (ynr ADR-004).
const RecheckInterval = time.Minute

// Options tunes the spool. Zero values take the defaults; tests use them to
// make a cap reachable and a recheck quick.
type Options struct {
	MaxFileBytes    int64
	MaxBytes        int64
	RecheckInterval time.Duration
	// Labels are the run's labels, already validated (internal/labels).
	// Each becomes the resource attribute ynh.label.<key>, on every record
	// ynh writes, so ynr can group by them (ynr ADR-006 rule 10).
	Labels map[string]string
	// NotLaunch marks a caller that is not a ynh run launch (ynh agent run).
	// Only a launch puts its own ynh.session.id on the resource; a caller
	// that is not one leaves the resource with whatever it inherited in
	// OTEL_RESOURCE_ATTRIBUTES or YNR_RESOURCE_ATTRIBUTES (or none), so its
	// records still join to the launch they ran under.
	NotLaunch bool
}

// Telemetry holds the providers for one process. It is safe for concurrent
// use: the spool can appear, and telemetry start, while a run is under way.
type Telemetry struct {
	version string
	opts    Options
	stderr  io.Writer // for the one note about dropped operator labels; may be nil
	errors  atomic.Int64
	// sessionID is this launch's own ynh.session.id and parentID the one it
	// inherited (parentSessionID: the enclosing launch's), "" when
	// none. Both are fixed when Setup starts, before any environment change,
	// so the resource built from that environment names this launch and the
	// parent stays only the parent link.
	sessionID string
	parentID  string
	// inherited is what YNR_RESOURCE_ATTRIBUTES held when Setup started
	// (sessionAttributes), before a launch replaces it with its own.
	inherited []attribute.KeyValue
	// abandoned is set once a flush has run out of time: the destination is
	// stuck, so later flushes give up at once rather than wait again, and the
	// process exits within one FlushTimeout in all.
	abandoned atomic.Bool

	mu       sync.Mutex
	dest     Destination
	spoolDir string
	// operatorOTLP is set when the operator's environment names an OTLP
	// destination (OTEL_EXPORTER_OTLP_*), whatever ynh itself does with the
	// run's record: a protocol the exporter cannot speak sends the record to
	// the spool, but the vendor's telemetry stays the operator's to direct.
	operatorOTLP bool
	tracer       trace.Tracer
	logger       otellog.Logger
	tp           *sdktrace.TracerProvider
	lp           *sdklog.LoggerProvider
	mp           *sdkmetric.MeterProvider
	inst         instruments
	writer       *spool.Writer
	sender       *spool.HTTPSender
	run          *Run
	stop         chan struct{}
	stopped      bool
}

// Setup chooses a destination and builds the providers for it. It never
// fails: anything that goes wrong leaves telemetry off.
//
// stderr receives one note when the operator's OTLP settings include one the
// exporter cannot honour (naming the setting, never a value), since the spool
// would otherwise appear to have been skipped for no reason.
//
// With no destination at all, Setup keeps looking for the spool folder every
// RecheckInterval, in the background, and starts writing when it appears
// (ADR-004: a long-lived process that found no spool checks again once a
// minute). An agent run can last an hour; a `ynr serve` started after it
// still receives it. Shutdown stops the search.
func Setup(version string, opts Options, stderr io.Writer) *Telemetry {
	if SDKDisabled() {
		// Off: no destination, no search for a spool, no change to the
		// environment.
		return &Telemetry{
			stderr:  stderr,
			version: version,
			opts:    opts,
			dest:    DestinationNone,
			tracer:  tracenoop.NewTracerProvider().Tracer(ScopeName),
			logger:  lognoop.NewLoggerProvider().Logger(ScopeName),
			inst:    newInstruments(metricnoop.NewMeterProvider().Meter(ScopeName)),
		}
	}
	dest, dir := ChooseDestination()
	if dest != DestinationNone {
		// With no destination the process's environment is left exactly as
		// it was. A spool that appears later is handled in activate, which
		// filters the resource instead.
		stripOperatorLabels(stderr)
	}
	t := &Telemetry{
		sessionID:    NewSessionID(),
		parentID:     parentSessionID(os.Getenv),
		inherited:    sessionAttributes(os.Getenv(SessionResourceEnv)),
		stderr:       stderr,
		version:      version,
		opts:         opts,
		dest:         dest,
		operatorOTLP: dest == DestinationOTLP,
		tracer:       tracenoop.NewTracerProvider().Tracer(ScopeName),
		logger:       lognoop.NewLoggerProvider().Logger(ScopeName),
		inst:         newInstruments(metricnoop.NewMeterProvider().Meter(ScopeName)),
	}
	switch dest {
	case DestinationOTLP:
		// The operator chose; ynh does not look for a spool behind them.
		opts, _, unsupported := spool.HTTPOptionsFromEnv(operatorEnv)
		if unsupported != "" {
			// A protocol the exporter cannot speak (grpc, say; http/json and
			// http/protobuf are both spoken) is not a reason
			// to lose the run: it goes to the spool, as it would had the
			// operator set nothing. The other unsupported settings
			// (certificates, compression) still write nothing.
			if name, ok := protocolUnsupported(os.Getenv); ok {
				if dir := spoolFolder(); dir != "" {
					warn.Print(stderr, warn.Warning{
						Message: fmt.Sprintf("%s is not http/json or http/protobuf, and ynh sends only OTLP/HTTP; writing this run to the spool instead", name),
						Fix:     fmt.Sprintf("set %s to http/json or http/protobuf to send it to the endpoint", name),
					})
					t.dest = DestinationSpool
					t.activate(dir, nil)
					break
				}
				warn.Print(stderr, warn.Warning{
					Message: fmt.Sprintf("%s is not http/json or http/protobuf, and ynh sends only OTLP/HTTP; there is no spool (YNR_SPOOL, or $XDG_STATE_HOME/ynr/spool/local), so nothing was recorded for this run", name),
					Fix:     fmt.Sprintf("set %s to http/json or http/protobuf, or set YNR_SPOOL", name),
				})
				break
			}
			warn.Print(stderr, warn.Warning{Message: fmt.Sprintf("%s; no telemetry is written for this run", unsupported)})
		} else {
			t.activate("", spool.NewHTTPSender(opts))
		}
	case DestinationSpool:
		t.activate(dir, nil)
	case DestinationNone:
		interval := opts.RecheckInterval
		if interval <= 0 {
			interval = RecheckInterval
		}
		t.stop = make(chan struct{})
		go t.recheck(interval)
	}
	return t
}

const resourceEnv = "OTEL_RESOURCE_ATTRIBUTES"

// SessionResourceEnv is the session resource variable of ynr ADR-006: the
// session's id and labels under a name vendors that drop OTEL_* leave alone.
const SessionResourceEnv = "YNR_RESOURCE_ATTRIBUTES"

// sessionAttributes are the attributes of a session resource variable's value,
// in the format of OTEL_RESOURCE_ATTRIBUTES. A pair that cannot be parsed is
// skipped and the rest are kept. service.* is left out, being the tool's own,
// and so is ynh.label.*: only the labels this run resolved and validated go
// out (Options.Labels).
func sessionAttributes(raw string) []attribute.KeyValue {
	var attrs []attribute.KeyValue
	for _, pair := range strings.Split(raw, ",") {
		key, val, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		key, keyErr := url.PathUnescape(strings.TrimSpace(key))
		val, valErr := url.PathUnescape(strings.TrimSpace(val))
		if keyErr != nil || valErr != nil || key == "" ||
			strings.HasPrefix(key, "service.") || strings.HasPrefix(key, string(AttrLabel)+".") {
			continue
		}
		attrs = append(attrs, attribute.String(key, val))
	}
	return attrs
}

// stripLabelAttrs removes every ynh.label.* pair from an
// OTEL_RESOURCE_ATTRIBUTES value, and returns the rest and the dropped keys,
// sorted. Values are never returned.
func stripLabelAttrs(raw string) (string, []string) {
	var kept, dropped []string
	for _, pair := range strings.Split(raw, ",") {
		key, _, _ := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if k, err := url.PathUnescape(key); err == nil {
			key = k
		}
		if strings.HasPrefix(key, string(AttrLabel)+".") {
			dropped = append(dropped, key)
			continue
		}
		kept = append(kept, pair)
	}
	sort.Strings(dropped)
	return strings.Join(kept, ","), dropped
}

// stripOperatorLabels removes every ynh.label.* from the process's
// OTEL_RESOURCE_ATTRIBUTES and leaves it removed, with one note on stderr
// naming the keys. Only labels ynh validated are exported (ynr ADR-006 rule
// 10); an operator's could be a path or a 17th label. Dropped, not refused:
// the variable is the operator's environment, not a ynh flag, and telemetry
// never fails a run.
//
// It runs once, at the top of Setup, before the recheck goroutine or any
// child process exists, so nothing reads the variable while it changes. It
// stays stripped because the SDK merges the process environment into every
// provider's resource, and because the vendor and `ynh check` children
// inherit it: none of them should carry unvalidated labels either.
func stripOperatorLabels(stderr io.Writer) {
	raw, ok := os.LookupEnv(resourceEnv)
	if !ok {
		return
	}
	kept, dropped := stripLabelAttrs(raw)
	if len(dropped) == 0 {
		return
	}
	_ = os.Setenv(resourceEnv, kept)
	if stderr != nil {
		warn.Print(stderr, warn.Warning{
			Message: fmt.Sprintf("dropped %s from OTEL_RESOURCE_ATTRIBUTES", strings.Join(dropped, ", ")),
			Fix:     "set run labels with --label, YNH_LABELS, config.json or the manifest",
		})
	}
}

// LabelAttributes are the run's labels as resource attributes,
// ynh.label.<key>, sorted by key.
func LabelAttributes(labels map[string]string) []attribute.KeyValue {
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]attribute.KeyValue, 0, len(keys))
	for _, k := range keys {
		out = append(out, attribute.String(string(AttrLabel)+"."+k, labels[k]))
	}
	return out
}

// recheck looks for the spool every interval until it appears or Shutdown.
func (t *Telemetry) recheck(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-t.stop:
			return
		case <-ticker.C:
			if dest, dir := ChooseDestination(); dest == DestinationSpool {
				t.activate(dir, nil)
				return
			}
		}
	}
}

// activate builds the providers and brings a run already under way onto
// them. They write to the spool folder dir, or, when sender is not nil, post
// to the operator's OTLP endpoint and write no spool.
func (t *Telemetry) activate(dir string, sender *spool.HTTPSender) {
	stripOperatorLabels(t.stderr)
	instanceID := newInstanceID()
	// The session's YNR_RESOURCE_ATTRIBUTES and the operator's
	// OTEL_RESOURCE_ATTRIBUTES are both honoured, the operator's winning for a
	// key both carry (ynr ADR-006), but ynh's own identity wins over either: service.name and service.version say which registry
	// describes these records.
	attrs := []attribute.KeyValue{
		semconv.ServiceName("ynh"),
		semconv.ServiceVersion(t.version),
		semconv.ServiceInstanceID(instanceID),
	}
	if !t.opts.NotLaunch {
		// The launch's own id, not the parent's that the environment may
		// carry: attributes given here win over resource.WithFromEnv.
		attrs = append(attrs, AttrSessionID.String(t.sessionID))
	}
	// The labels are ynh's too. Only these were validated. The SDK merges
	// the process environment into every provider's resource, so every
	// operator ynh.label.* must be out of OTEL_RESOURCE_ATTRIBUTES before the
	// providers are built. Setup did that when it started with a
	// destination; a spool that appeared mid-launch has not, so it is done
	// here (a no-op when already done). It happens once, at the moment
	// telemetry starts, which is also when ynh puts the trace context into
	// the environment, so it never changes under a process already started.
	attrs = append(attrs, LabelAttributes(t.opts.Labels)...)
	// Later options win: the session variable is first, so it loses to all.
	res, err := resource.New(context.Background(),
		resource.WithAttributes(t.inherited...),
		resource.WithTelemetrySDK(),
		resource.WithFromEnv(),
		resource.WithAttributes(attrs...),
	)
	if err != nil {
		// A partial resource is still returned; an unparsable
		// OTEL_RESOURCE_ATTRIBUTES must not cost the run its telemetry.
		t.errors.Add(1)
	}
	var (
		writer   *spool.Writer
		traceEx  *spool.TraceExporter
		logEx    *spool.LogExporter
		metricEx *spool.MetricExporter
	)
	if sender != nil {
		traceEx, logEx = spool.NewHTTPTraceExporter(sender), spool.NewHTTPLogExporter(sender)
		metricEx = spool.NewHTTPMetricExporter(sender)
	} else {
		writer = spool.NewWriter(spool.Options{
			Dir:          dir,
			Service:      "ynh",
			InstanceID:   instanceID,
			MaxFileBytes: t.opts.MaxFileBytes,
			MaxBytes:     t.opts.MaxBytes,
			SyncTimeout:  FlushTimeout,
		})
		traceEx, logEx = spool.NewTraceExporter(writer), spool.NewLogExporter(writer)
		metricEx = spool.NewMetricExporter(writer)
	}

	t.mu.Lock()
	if t.stopped {
		// Shut down while the spool was being found: write nothing.
		t.mu.Unlock()
		if writer != nil {
			writer.Close()
		}
		return
	}
	// SDK errors are counted, never printed: telemetry must not change what
	// the operator sees.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) { t.errors.Add(1) }))
	t.dest, t.spoolDir, t.writer, t.sender = DestinationSpool, dir, writer, sender
	if sender != nil {
		t.dest = DestinationOTLP
	}
	t.tp = sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithBatcher(traceEx,
			sdktrace.WithBatchTimeout(time.Second),
			sdktrace.WithExportTimeout(FlushTimeout)),
	)
	t.lp = sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logEx,
			sdklog.WithExportInterval(time.Second),
			sdklog.WithExportTimeout(FlushTimeout))),
	)
	t.mp = sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricEx,
			sdkmetric.WithInterval(10*time.Second),
			sdkmetric.WithTimeout(FlushTimeout))),
	)
	t.inst = newInstruments(t.mp.Meter(ScopeName, metric.WithInstrumentationVersion(t.version)))
	t.tracer = t.tp.Tracer(ScopeName, trace.WithInstrumentationVersion(t.version))
	t.logger = t.lp.Logger(ScopeName, otellog.WithInstrumentationVersion(t.version))
	run := t.run
	t.mu.Unlock()

	if run != nil {
		run.activate()
	}
}

// Destination reports where telemetry is going now.
func (t *Telemetry) Destination() Destination {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.dest
}

// OperatorOTLP reports whether the operator's environment names an OTLP
// destination (OTEL_EXPORTER_OTLP_*), even when ynh's own record goes to the
// spool because the protocol is one its exporter cannot speak. The relay
// leaves the vendor's telemetry alone then.
func (t *Telemetry) OperatorOTLP() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.operatorOTLP
}

// SpoolDir is the spool folder telemetry writes to, absolute, or "" when
// the destination is not the spool.
func (t *Telemetry) SpoolDir() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.spoolDir
}

// Active reports whether anything is written.
func (t *Telemetry) Active() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.tp != nil
}

// state is a consistent snapshot of the providers.
type state struct {
	tracer   trace.Tracer
	logger   otellog.Logger
	inst     instruments
	spoolDir string
	active   bool
}

func (t *Telemetry) state() state {
	t.mu.Lock()
	defer t.mu.Unlock()
	return state{tracer: t.tracer, logger: t.logger, inst: t.inst, spoolDir: t.spoolDir, active: t.tp != nil}
}

// Errors counts what went wrong in telemetry: SDK errors plus the spool's
// failed and abandoned writes. None of them is ever reported to the run.
func (t *Telemetry) Errors() int64 {
	n := t.errors.Load()
	t.mu.Lock()
	w, h := t.writer, t.sender
	t.mu.Unlock()
	if w != nil {
		n += w.Stats().Errors
	}
	if h != nil {
		n += h.Stats().Errors
	}
	return n
}

// Dropped counts records the spool could not take, or the endpoint was not
// sent.
func (t *Telemetry) Dropped() int64 {
	t.mu.Lock()
	w, h := t.writer, t.sender
	t.mu.Unlock()
	var n int64
	if w != nil {
		n += w.Stats().Dropped
	}
	if h != nil {
		n += h.Stats().Dropped
	}
	return n
}

// Flush writes everything pending and flushes it to disk, within
// FlushTimeout.
func (t *Telemetry) Flush() {
	t.mu.Lock()
	tp, lp, mp, w := t.tp, t.lp, t.mp, t.writer
	t.mu.Unlock()
	if tp == nil {
		return
	}
	t.bounded(func(ctx context.Context) {
		_ = tp.ForceFlush(ctx)
		_ = lp.ForceFlush(ctx)
		_ = mp.ForceFlush(ctx)
		if w != nil {
			w.Sync()
		}
	})
}

// Shutdown stops looking for a spool, then flushes, closes the spool file
// and stops the providers, within FlushTimeout. Past it, whatever is left is
// abandoned.
func (t *Telemetry) Shutdown() {
	t.mu.Lock()
	if !t.stopped {
		t.stopped = true
		if t.stop != nil {
			close(t.stop)
		}
	}
	tp, lp, mp, w := t.tp, t.lp, t.mp, t.writer
	t.mu.Unlock()
	if tp == nil {
		return
	}
	t.bounded(func(ctx context.Context) {
		_ = tp.Shutdown(ctx)
		_ = lp.Shutdown(ctx)
		_ = mp.Shutdown(ctx)
		if w != nil {
			w.Close()
		}
	})
}

// bounded runs f, returning at FlushTimeout whether or not it has finished.
func (t *Telemetry) bounded(f func(ctx context.Context)) {
	if t.abandoned.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), FlushTimeout)
	defer cancel()
	done := make(chan struct{})
	go func() {
		f(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		t.abandoned.Store(true)
		t.errors.Add(1)
	}
}

// newInstanceID returns a random UUID (version 4) for service.instance.id.
func newInstanceID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
