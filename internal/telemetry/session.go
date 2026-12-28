package telemetry

import (
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
)

// Session is one `ynh run` launch of a vendor CLI as a unit of work: a
// ynh.session span with a started event when it begins and a finished event
// when it ends, for every vendor. It is a Run under other names, so the
// destination order, the spool, the late look for the spool and the resource
// are agent run's. ynh.run stays agent run's alone.
type Session struct {
	*Run
	id string
}

// NewSessionID returns a random id for a launch.
func NewSessionID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// StartSession joins the trace named by TRACEPARENT and TRACESTATE, or starts
// one, opens the launch's span and emits ynh.session.started, flushed before
// it returns. The id is the launch's own, a new random one made in Setup, which is also on the resource; attrs describe the
// launch as requested and go on the event and the span.
func (t *Telemetry) StartSession(attrs ...attribute.KeyValue) *Session {
	id := t.sessionID
	all := []attribute.KeyValue{AttrSessionID.String(id)}
	// An inherited id (parentSessionID) is the enclosing ynh launch's: Setup
	// recorded it as the parent before Env replaces it with this launch's
	// own. With none inherited the attribute is absent.
	if parent := t.parentID; parent != "" {
		all = append(all, AttrSessionParentID.String(parent))
	}
	all = append(all, attrs...)
	return &Session{Run: t.start(sessionKind, all), id: id}
}

// ID is the launch's session id.
func (s *Session) ID() string { return s.id }

// Env is what every process the launch starts should carry, or nil when
// telemetry is off (ApplyEnv then only removes an inherited
// YNR_RESOURCE_ATTRIBUTES):
//
//   - TRACEPARENT (and TRACESTATE, if any) naming the ynh.session span
//   - OTEL_RESOURCE_ATTRIBUTES: the process's current value, an operator's
//     kept, with ynh.session.id appended and percent-encoded
//   - YNR_RESOURCE_ATTRIBUTES: only this launch's id and run labels, never
//     anything inherited (ynr ADR-006, "The session resource variable")
//
// getenv reads the current environment, as os.Getenv does.
func (s *Session) Env(getenv func(string) string) []string {
	st := s.t.state()
	if !st.active {
		return nil
	}
	s.mu.Lock()
	ctx := s.ctx
	s.mu.Unlock()
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	var env []string
	if v := carrier.Get("traceparent"); v != "" {
		env = append(env, "TRACEPARENT="+v)
	}
	if v := carrier.Get("tracestate"); v != "" {
		env = append(env, "TRACESTATE="+v)
	}
	return append(env,
		resourceEnv+"="+withSessionID(getenv(resourceEnv), s.id),
		SessionResourceEnv+"="+WithLabels(withSessionID("", s.id), s.t.opts.Labels))
}

// ApplyEnv sets Env in this process's environment, which the vendor CLI and
// everything else `ynh run` starts inherit. It reports whether it set
// anything. TRACESTATE is removed when the launch has none, so the vendor
// never pairs the launch's TRACEPARENT with a stale state. With telemetry
// off there is nothing to say about this session, so an inherited
// YNR_RESOURCE_ATTRIBUTES is removed rather than left naming the parent.
func (s *Session) ApplyEnv() bool {
	env := s.Env(os.Getenv)
	if env == nil {
		_ = os.Unsetenv(SessionResourceEnv)
		return false
	}
	hasState := false
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if k == "TRACESTATE" {
			hasState = true
		}
		_ = os.Setenv(k, v)
	}
	if !hasState {
		_ = os.Unsetenv("TRACESTATE")
	}
	return true
}

// parentSessionID is the enclosing launch's id: the one in
// OTEL_RESOURCE_ATTRIBUTES, else the one in YNR_RESOURCE_ATTRIBUTES, which is
// all that reaches here through a vendor that drops the standard variable.
func parentSessionID(getenv func(string) string) string {
	if id := inheritedSessionID(getenv(resourceEnv)); id != "" {
		return id
	}
	return inheritedSessionID(getenv(SessionResourceEnv))
}

// HasParentSession reports whether this process inherited a ynh.session.id
// (parentSessionID), so it runs inside another ynh launch. Ask before this
// launch puts its own id in the environment.
func HasParentSession() bool {
	return parentSessionID(os.Getenv) != ""
}

// inheritedSessionID is the ynh.session.id a resource attributes value
// carries, percent-decoded, or "" when it has none. Only an enclosing ynh
// launch puts one there.
func inheritedSessionID(raw string) string {
	var found string
	for _, pair := range strings.Split(raw, ",") {
		key, val, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if k, err := url.PathUnescape(key); err == nil {
			key = k
		}
		if key != string(AttrSessionID) {
			continue
		}
		val = strings.TrimSpace(val)
		if v, err := url.PathUnescape(val); err == nil {
			val = v
		}
		found = val
	}
	return found
}

// withSessionID appends ynh.session.id=<id> to an OTEL_RESOURCE_ATTRIBUTES
// value, keeping every pair already there but an earlier ynh.session.id of an
// inherited launch (a delegate's session is its own).
func withSessionID(raw, id string) string {
	var kept []string
	for _, pair := range strings.Split(raw, ",") {
		if strings.TrimSpace(pair) == "" {
			continue
		}
		key, _, _ := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if k, err := url.PathUnescape(key); err == nil {
			key = k
		}
		if key == string(AttrSessionID) {
			continue
		}
		kept = append(kept, pair)
	}
	kept = append(kept, url.PathEscape(string(AttrSessionID))+"="+url.PathEscape(id))
	return strings.Join(kept, ",")
}

// WithLabels is an OTEL_RESOURCE_ATTRIBUTES value with the run's labels as
// ynh.label.<key>=<value>, sorted by key, percent-encoded so a value with a
// slash or a hash cannot break the list. Every pair already there is kept but
// an earlier ynh.label.*: only a label ynh validated goes out (ynr ADR-006
// rule 10), as in stripOperatorLabels. With no labels it still drops an
// operator's ynh.label.* from the value.
func WithLabels(raw string, labels map[string]string) string {
	kept, _ := stripLabelAttrs(raw)
	var parts []string
	if strings.TrimSpace(kept) != "" {
		parts = append(parts, kept)
	}
	for _, kv := range LabelAttributes(labels) {
		parts = append(parts, url.PathEscape(string(kv.Key))+"="+url.PathEscape(kv.Value.AsString()))
	}
	return strings.Join(parts, ",")
}
