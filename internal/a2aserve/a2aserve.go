// Package a2aserve opens a localhost A2A endpoint in front of a delegate
// (docs/delegate-sessions.md). An endpoint belongs to one delegates_to entry of
// the harness being run, has its own bearer token, and starts the delegate's
// detached session (package delegation) only when its first message arrives:
// fetching its agent card, or being refused for a wrong token, starts nothing.
//
// The endpoint is the parent's whole view of the delegate. Task state, cancel
// and a question the delegate asks all map onto the delegation record, which
// the session writes as it goes.
package a2aserve

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/eyelock/ynh/internal/modeltier"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/permission"
)

// MetaHandle is the key under which a task's metadata carries the delegation
// handle (dlg- and 16 hex digits) of the session behind it. The handle is what
// outlives this endpoint: a parent that comes back reads the record by it.
const MetaHandle = "ynh.handle"

// MetaModel and MetaEffort are the keys under which a message's metadata
// carries the parent's per-call model and reasoning effort for the delegate:
// the highest layer of delegation.Resolve.
const (
	MetaModel  = "ynh.model"
	MetaEffort = "ynh.effort"
	// MetaContext is the call's own context level.
	MetaContext = "ynh.context"
)

// LogTailLines is how much of a failed run's log goes into the task's status
// message, so a delegate that wrote nothing to its output still says why.
const LogTailLines = 40

// pollEvery is how often the executor reads the delegation record.
var pollEvery = 150 * time.Millisecond

// Options describe one endpoint.
type Options struct {
	// Name is the delegate's name (its harness name), used for the card and
	// for the environment names.
	Name string
	// Label names the delegates_to entry in messages.
	Label string
	// Parent and Delegate are the canonical ids (see delegation.StartOptions).
	Parent, Delegate string
	// OwnerSession is the id of the run that opened this endpoint (its
	// YNH_SESSION_ID), recorded on every delegation the endpoint starts or queues.
	OwnerSession   string
	Profile, Focus string
	// Model and Effort are the delegates_to entry's own model and effort,
	// DefaultModel and DefaultEffort the delegate harness's, and Vendor the
	// vendor the delegate runs on. A call's own choice (MetaModel, MetaEffort)
	// is read from the first message and wins over all of them.
	Model, Effort               string
	DefaultModel, DefaultEffort string
	// Context is the entry's own context level and DefaultContext the
	// delegate harness's default_context.
	Context, DefaultContext string
	Vendor                  string
	// ResolveModel turns the model the call, the entry or the delegate's
	// default chose into the vendor's: a model tier word (fast, balanced,
	// deep) becomes the vendor model, anything else passes unchanged. An error
	// refuses the task with its reason. Nil leaves every model as chosen.
	ResolveModel func(model string) (modeltier.Resolution, error)
	// Refusal, when set, is why a task is refused before anything starts or is
	// written: a delegate that cannot run in its parent's folder (Cursor, ynh #1110).
	Refusal string
	// Folder is the working folder the delegate runs in: the parent's.
	Folder string
	// Supervisor starts the session process (see delegation.StartOptions).
	Supervisor []string
	// OnLive is what a task does when a live interactive session of the
	// delegate accepts tasks: "queue" (the default) puts it in that harness's
	// mailbox and starts nothing; "headless" starts a session of its own. A
	// message can choose for itself with the MetaOnLive metadata key.
	OnLive string
	// AutoApprove and AutoApproveFrom are the most the delegate may open at,
	// after the delegate's own level, the delegates_to entry and the calling
	// session's cap (ynh #1058); a task may narrow it with MetaAutoApprove.
	AutoApprove     permission.Level
	AutoApproveFrom permission.Source
	// TakeBy is how long a queued task may wait to be taken before the sender
	// is told it is still waiting (delegation.DefaultTakeBy when 0).
	TakeBy time.Duration
}

// MetaOnLive is the message metadata key that chooses, for one task, between
// "queue" and "headless" (Options.OnLive).
const MetaOnLive = "ynh.on_live"

// MetaBead is the message metadata key that names the work item (a bead) a
// task is for; it is kept on the delegation record and shown by `ynh ps`.
const MetaBead = "ynh.bead"

// MetaAutoApprove is the message metadata key that narrows, for one task, the
// level the delegate opens at (never wider than the endpoint's: such a task
// is refused). MetaAutoApproveFrom reports where a task's level came from.
const (
	MetaAutoApprove     = "ynh.auto_approve"
	MetaAutoApproveFrom = "ynh.auto_approve_from"
)

// Metadata keys of a task that say where it went: "live" or "headless", the
// session it is queued at or was taken by, and that session's folder.
const (
	MetaRoute   = "ynh.route"
	MetaSession = "ynh.live_session"
	MetaCwd     = "ynh.live_cwd"
	// MetaRouteReason is why a task went headless although a live session of
	// the delegate was open.
	MetaRouteReason = "ynh.route_reason"
)

// Metadata keys of a failed task's message: why it failed, when ynh knows
// (usage_limit), and, for a usage limit, when the vendor said it lifts.
const (
	MetaReason   = "ynh.reason"
	MetaResetsAt = "ynh.resets_at"
)

// RouteMeta is the task metadata for rec's route, session and folder.
func RouteMeta(rec *delegation.Record) map[string]any {
	m := map[string]any{MetaHandle: rec.Handle, MetaRoute: rec.Route}
	if rec.Session != "" {
		m[MetaSession], m[MetaCwd] = rec.Session, rec.SessionCwd
	}
	if rec.RouteReason != "" {
		m[MetaRouteReason] = rec.RouteReason
	}
	if rec.AutoApprove != "" {
		m[MetaAutoApprove] = rec.AutoApprove
	}
	if rec.AutoApproveFrom != "" {
		m[MetaAutoApproveFrom] = rec.AutoApproveFrom
	}
	return m
}

// QueuedText says where a queued task waits, in a sentence for the sender.
func QueuedText(rec *delegation.Record) string {
	since := ""
	if rec.QueuedAt != nil {
		since = ", queued " + rec.QueuedAt.Local().Format("15:04:05")
	}
	return fmt.Sprintf("queued at live session %s (in %s)%s, not taken yet. Nothing switches to headless by itself while that session is alive: wait, or cancel and resend with on_live headless", rec.Session, rec.SessionCwd, since)
}

// Endpoint is one open A2A endpoint.
type Endpoint struct {
	Opts Options
	// CardURL is what a client is given: the base URL, from which the agent
	// card is fetched. Token is the bearer token every call but the card needs.
	CardURL string
	Token   string

	srv *http.Server
	ex  *executor
}

// Open starts an endpoint on 127.0.0.1 on a free port, with a fresh token.
func Open(o Options) (*Endpoint, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, fmt.Errorf("a2a endpoint for %s: token: %w", o.Label, err)
	}
	token := hex.EncodeToString(b[:])
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("a2a endpoint for %s: %w", o.Label, err)
	}
	base := "http://" + ln.Addr().String()
	card := &a2a.AgentCard{
		Name:                o.Name,
		Description:         "ynh delegate " + o.Label,
		SupportedInterfaces: []*a2a.AgentInterface{a2a.NewAgentInterface(base+"/a2a", a2a.TransportProtocolJSONRPC)},
		DefaultInputModes:   []string{"text/plain"},
		DefaultOutputModes:  []string{"text/plain"},
		Capabilities:        a2a.AgentCapabilities{Streaming: true},
		Skills:              []a2a.AgentSkill{{ID: "run", Name: o.Name, Description: "runs the delegate " + o.Label + " as its own session", Tags: []string{"delegate"}}},
		SecuritySchemes:     a2a.NamedSecuritySchemes{"bearer": a2a.HTTPAuthSecurityScheme{Scheme: "Bearer"}},
		SecurityRequirements: a2a.SecurityRequirementsOptions{
			{"bearer": a2a.SecuritySchemeScopes{}},
		},
	}
	ex := &executor{o: o, paths: map[a2a.TaskID]string{}}
	mux := http.NewServeMux()
	mux.Handle("/a2a", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(ex, a2asrv.WithCallInterceptors(bearerUser{}))))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
	e := &Endpoint{Opts: o, CardURL: base, Token: token, ex: ex,
		srv: &http.Server{Handler: bearer(token, mux), ReadHeaderTimeout: 10 * time.Second}}
	go func() { _ = e.srv.Serve(ln) }()
	return e, nil
}

// Close stops the endpoint. A delegation already running is a detached
// session and goes on (delegation.Start); only the way to reach it closes.
func (e *Endpoint) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := e.srv.Shutdown(ctx)
	if err != nil {
		err = e.srv.Close()
	}
	return err
}

// bearer refuses every request but the agent card's without the token.
func bearer(token string, next http.Handler) http.Handler {
	want := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == a2asrv.WellKnownAgentCardPath {
			next.ServeHTTP(w, r)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// bearerUser names the caller the bearer check let in. The task store keeps each task under its
// caller and lists only the caller's own, refusing a call with no named user as unauthenticated;
// the bearer wrapper authenticates at the HTTP layer and names nobody, so without this the
// listing of tasks was refused even with the right token. One token means one caller.
type bearerUser struct {
	a2asrv.PassthroughCallInterceptor
}

func (bearerUser) Before(ctx context.Context, callCtx *a2asrv.CallContext, _ *a2asrv.Request) (context.Context, any, error) {
	callCtx.User = a2asrv.NewAuthenticatedUser("delegate", nil)
	return ctx, nil, nil
}

type executor struct {
	o     Options
	mu    sync.Mutex
	paths map[a2a.TaskID]string // task -> delegation record path
}

func (x *executor) path(id a2a.TaskID) string {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.paths[id]
}

func messageText(m *a2a.Message) string {
	var b strings.Builder
	for _, p := range m.Parts {
		b.WriteString(p.Text())
	}
	return b.String()
}

func agentMessage(ec a2a.TaskInfoProvider, text string) *a2a.Message {
	return a2a.NewMessageForTask(a2a.MessageRoleAgent, ec, a2a.NewTextPart(text))
}

// Execute runs one message. A message with no task starts the delegation (the
// session starts here, never before); a message on a task that asked a question
// answers it. Either way it then follows the record until the task ends or
// needs input.
func (x *executor) Execute(ctx context.Context, ec *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
	return func(yield func(a2a.Event, error) bool) {
		var path string
		var queued bool // the task waits in a live session's inbox
		if ec.StoredTask == nil {
			// The session starts first, so the task the client first sees
			// already carries the delegation's handle (MetaHandle). A start
			// that fails still ends in a task, failed, with the reason.
			rec, p, err := x.begin(ec)
			sub := a2a.NewSubmittedTask(ec, ec.Message)
			if err != nil {
				// A refusal decided before start is the task itself, already
				// failed and carrying its reason: a client that takes the
				// first event (ReturnImmediately) must not see a bare
				// submitted task and lose the reason to a later event.
				sub.Status = a2a.TaskStatus{State: a2a.TaskStateFailed, Message: agentMessage(ec, err.Error())}
				yield(sub, nil)
				return
			}
			sub.Metadata = RouteMeta(rec)
			queued = rec.Status == delegation.StatusQueued
			if !yield(sub, nil) {
				return
			}
			path = p
			x.mu.Lock()
			x.paths[ec.TaskID] = p
			x.mu.Unlock()
		} else {
			path = x.path(ec.TaskID)
			if path == "" {
				yield(nil, errors.New("this endpoint has no record of that task"))
				return
			}
			// A message on a task is the answer to its question. A task whose
			// question is no longer open (the delegate gave up waiting and went on, or finished) shows
			// input-required until it is next asked: the message is then not
			// an answer, and the task follows the record to where it is.
			// A question for a person is never open, so nothing answers it here:
			// with no lapsed question and the run going on, Answer refuses.
			if cur, lerr := delegation.Load(path); lerr == nil && OpenQuestion(cur) == nil && (cur.Status.Final() || cur.Status == delegation.StatusQueued || hasLapsed(cur)) {
				// fall through to follow the record
			} else if err := Answer(path, messageText(ec.Message)); err != nil {
				yield(nil, err)
				return
			}
		}
		if !queued {
			if cur, lerr := delegation.Load(path); lerr == nil && cur.Status == delegation.StatusQueued {
				queued = true
			}
		}
		if !queued && !yield(a2a.NewStatusUpdateEvent(ec, a2a.TaskStateWorking, nil), nil) {
			return
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pollEvery):
			}
			rec, err := delegation.Reconcile(path)
			if err != nil {
				yield(nil, err)
				return
			}
			switch rec.Status {
			case delegation.StatusQueued:
				// Waiting for a live session to take it. Past take-by the sender is
				// told and the stream ends with the task still submitted: the
				// record goes on, and a later status call or message follows it.
				if rec.TakeBy != nil && time.Now().After(*rec.TakeBy) {
					yield(a2a.NewStatusUpdateEvent(ec, a2a.TaskStateSubmitted, agentMessage(ec, QueuedText(rec))), nil)
					return
				}
				continue
			case delegation.StatusRunning, delegation.StatusStarted:
				if queued { // taken, or fell back to headless: say so once, then follow it as any running task
					queued = false
					if !yield(a2a.NewStatusUpdateEvent(ec, a2a.TaskStateWorking, nil), nil) {
						return
					}
				}
			case delegation.StatusRejected:
				yield(a2a.NewStatusUpdateEvent(ec, a2a.TaskStateRejected, agentMessage(ec, "the live session declined the task: "+rec.Error+". Resend it with on_live headless to run it in a session of its own")), nil)
				return
			case delegation.StatusSucceeded:
				if !yield(a2a.NewArtifactEvent(ec, a2a.NewTextPart(rec.Result)), nil) {
					return
				}
				yield(a2a.NewStatusUpdateEvent(ec, a2a.TaskStateCompleted, humanMessage(ec, rec)), nil)
				return
			case delegation.StatusFailed:
				yield(a2a.NewStatusUpdateEvent(ec, a2a.TaskStateFailed, failureMessage(ec, rec)), nil)
				return

			case delegation.StatusCancelled:
				yield(a2a.NewStatusUpdateEvent(ec, a2a.TaskStateCanceled, humanMessage(ec, rec)), nil)
				return
			}
			if q := OpenQuestion(rec); q != nil {
				yield(a2a.NewStatusUpdateEvent(ec, a2a.TaskStateInputRequired, agentMessage(ec, q.Text)), nil)
				return
			}
		}
	}
}

// callChoice is the per-call model, effort and context level a message carries
// in its metadata, "" for each it does not.
func callChoice(m *a2a.Message) (model, effort, level string) {
	model, _ = m.Metadata[MetaModel].(string)
	effort, _ = m.Metadata[MetaEffort].(string)
	level, _ = m.Metadata[MetaContext].(string)
	return model, effort, level
}

// askedFor words what a call named, for a refusal.
func askedFor(model, effort, level string) string {
	var parts []string
	if model != "" {
		parts = append(parts, "model "+model)
	}
	if effort != "" {
		parts = append(parts, "effort "+effort)
	}
	if level != "" {
		parts = append(parts, "context "+level)
	}
	return strings.Join(parts, " and ")
}

// begin starts the task: queued at a live interactive session of the delegate
// when there is one that accepts tasks and the task does not ask for headless,
// otherwise a session of its own, opened with the model and effort the call,
// the parent's entry or the delegate's default chose.
func (x *executor) begin(ec *a2asrv.ExecutorContext) (*delegation.Record, string, error) {
	onLive := x.o.OnLive
	if v, ok := ec.Message.Metadata[MetaOnLive].(string); ok && v != "" {
		onLive = v
	}
	bead, _ := ec.Message.Metadata[MetaBead].(string)
	bead = strings.TrimSpace(bead)
	if onLive != "" && onLive != "queue" && onLive != "headless" {
		return nil, "", fmt.Errorf("on_live takes queue or headless, not %q", onLive)
	}
	// The level this task opens at: the endpoint's, narrowed by the call. A
	// wider request is refused before any session starts (D2).
	level, from := string(x.o.AutoApprove), string(x.o.AutoApproveFrom)
	if want, _ := ec.Message.Metadata[MetaAutoApprove].(string); want != "" {
		step, err := permission.Step{Level: x.o.AutoApprove, From: x.o.AutoApproveFrom}.Ask(permission.Level(want), permission.SourceCall)
		if err != nil {
			return nil, "", fmt.Errorf("auto_approve: %w", err)
		}
		level, from = string(step.Level), string(step.From)
	}
	if onLive != "headless" {
		if live := delegation.LiveSessionsOf(x.o.Delegate); len(live) > 0 {
			// A live session keeps its own model, effort and context level, so
			// a call that names one is refused before it is queued, never dropped
			// quietly (ynh #1074).
			if m, e, c := callChoice(ec.Message); m != "" || e != "" || c != "" {
				return nil, "", fmt.Errorf("%s: this call asks for %s, but a live session of the delegate (%s) is open and keeps its own model, effort and context level, so a queued task cannot be given them. "+
					"Resend with on_live headless to run it in a session of its own with %s, or without model, effort and context to queue it at the live session",
					x.o.Delegate, askedFor(m, e, c), live[0].SessionID, askedFor(m, e, c))
			}
			// The live session runs with its own settings; if it ends
			// and the task falls back to headless, the task opens with what the
			// entry and the delegate's defaults resolve to, kept on the record.
			model := delegation.Resolve("", x.o.Model, x.o.DefaultModel)
			effort := delegation.Resolve("", x.o.Effort, x.o.DefaultEffort)
			if x.o.ResolveModel != nil {
				resolved, err := x.o.ResolveModel(model.Value)
				if err != nil {
					return nil, "", fmt.Errorf("delegation failed: %w", err)
				}
				model.Value, model.Tier, model.TableFrom = resolved.Model, resolved.Tier, resolved.TableFrom
			}
			return delegation.Queue(delegation.QueueOptions{
				Parent: x.o.Parent, Delegate: x.o.Delegate, Task: messageText(ec.Message), Bead: bead, OwnerSession: x.o.OwnerSession,
				Profile: x.o.Profile, Focus: x.o.Focus, Folder: x.o.Folder, Supervisor: x.o.Supervisor,
				AutoApprove: level, AutoApproveFrom: from,
				FallbackModel: model, FallbackEffort: effort, FallbackContext: delegation.Resolve("", x.o.Context, x.o.DefaultContext), Vendor: x.o.Vendor,
				Session: live[0], TakeBy: x.o.TakeBy,
			})
		}
	}
	// A Cursor delegate (ynh #1110) cannot start a session of its own; nothing
	// has been started or written yet.
	if x.o.Refusal != "" {
		return nil, "", errors.New(x.o.Refusal)
	}
	// A live session that takes no task (its vendor cannot be told one is
	// waiting, say) is why this one goes headless, and the result says so.
	reason := ""
	if onLive != "headless" {
		reason = delegation.LiveRefusalOf(x.o.Delegate)
	}
	callModel, callEffort, callContext := callChoice(ec.Message)
	model := delegation.Resolve(callModel, x.o.Model, x.o.DefaultModel)
	effort := delegation.Resolve(callEffort, x.o.Effort, x.o.DefaultEffort)
	compaction := delegation.Resolve(callContext, x.o.Context, x.o.DefaultContext)
	if x.o.ResolveModel != nil {
		resolved, err := x.o.ResolveModel(model.Value)
		if err != nil {
			return nil, "", fmt.Errorf("delegation failed: %w", err)
		}
		model.Value, model.Tier, model.TableFrom = resolved.Model, resolved.Tier, resolved.TableFrom
	}
	return delegation.Start(delegation.StartOptions{
		Parent: x.o.Parent, Delegate: x.o.Delegate, Task: messageText(ec.Message), Bead: bead, OwnerSession: x.o.OwnerSession,
		Model: model.Value, ModelFrom: model.From, ModelTier: model.Tier, ModelTableFrom: model.TableFrom, Effort: effort.Value, EffortFrom: effort.From, Vendor: x.o.Vendor,
		Profile: x.o.Profile, Focus: x.o.Focus, Folder: x.o.Folder, Supervisor: x.o.Supervisor,
		RouteReason: reason,
		Context:     compaction.Value, ContextFrom: compaction.From,
		AutoApprove: level, AutoApproveFrom: from,
	})
}

// Cancel stops the delegation in two steps: the delegate is told to finish its
// step and hand back, and is killed only if it has not ended when the grace
// period (delegation.StopGrace) is over. The task ends canceled.
func (x *executor) Cancel(ctx context.Context, ec *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
	return func(yield func(a2a.Event, error) bool) {
		var note *a2a.Message
		if p := x.path(ec.TaskID); p != "" {
			rec, err := delegation.Stop(ctx, p, 0, -1)
			if err != nil {
				yield(nil, err)
				return
			}
			// This event races Execute's own for the task's final status, so
			// both must carry the questions for a person.
			note = humanMessage(ec, rec)
		}
		yield(a2a.NewStatusUpdateEvent(ec, a2a.TaskStateCanceled, note), nil)
	}
}

// OpenQuestion is the first question the delegate asked that has no answer.
func OpenQuestion(rec *delegation.Record) *delegation.Question {
	for i := range rec.Questions {
		if rec.Questions[i].Open() {
			return &rec.Questions[i]
		}
	}
	return nil
}

func hasLapsed(rec *delegation.Record) bool {
	for _, q := range rec.Questions {
		if q.LapsedAt != nil {
			return true
		}
	}
	return false
}

// NoQuestion is why a message on rec's task, with no open question, is refused.
func NoQuestion(rec *delegation.Record) error {
	if len(rec.HumanQuestions()) > 0 {
		return errors.New("the delegate's question needs a person and cannot be answered on this task: put it to the person, and start a new task with their answer")
	}
	return errors.New("the delegate has no open question: a message on a task is an answer, and this task is not asking")
}

// Answer records text as the answer to the open question.
func Answer(path, text string) error {
	var found bool
	rec, err := delegation.Update(path, func(r *delegation.Record) {
		for i := range r.Questions {
			if r.Questions[i].Open() {
				now := time.Now().UTC()
				r.Questions[i].Answer, r.Questions[i].AnsweredAt = &text, &now
				found = true
				return
			}
		}
	})
	if err != nil {
		return err
	}
	if !found {
		return NoQuestion(rec)
	}
	return nil
}

// AnswerQuestion records text as the answer to the question with the given id,
// and only that one: it reports false, recording nothing, when that question is
// not open (answered another way, lapsed or not on the record), so a late
// answer never lands on the next question asked.
func AnswerQuestion(path, id, text string) (bool, error) {
	var found bool
	_, err := delegation.Update(path, func(r *delegation.Record) {
		for i := range r.Questions {
			if r.Questions[i].ID == id && r.Questions[i].Open() {
				now := time.Now().UTC()
				r.Questions[i].Answer, r.Questions[i].AnsweredAt = &text, &now
				found = true
				return
			}
		}
	})
	return found, err
}

// FailureText is why a task failed: the record's error, then the tail of the
// run's log, so a delegate that wrote nothing to its output still says why.
func FailureText(rec *delegation.Record) string {
	var parts []string
	if rec.Reason != "" {
		parts = append(parts, ReasonText(rec))
	}
	if rec.Error != "" {
		parts = append(parts, rec.Error)
	}
	if rec.ExitCode != nil {
		parts = append(parts, fmt.Sprintf("exit code %d", *rec.ExitCode))
	}
	if tail := LogTail(rec.Log, LogTailLines); tail != "" {
		parts = append(parts, "log tail:\n"+tail)
	}
	if len(parts) == 0 {
		return "the delegate failed and left no output"
	}
	return strings.Join(parts, "\n")
}

// ReasonText is the reason line of a failure with a known reason:
// "reason: usage_limit, resets_at: 2026-12-13T20:20:00Z".
func ReasonText(rec *delegation.Record) string {
	t := "reason: " + rec.Reason
	if rec.ResetsAt != "" {
		t += ", resets_at: " + rec.ResetsAt
	}
	return t
}

// humanMessage is the status message of a finished task whose delegate raised
// questions for a person, nil when it raised none.
func humanMessage(ec a2a.TaskInfoProvider, rec *delegation.Record) *a2a.Message {
	note := rec.HumanNote()
	if note == "" {
		return nil
	}
	return agentMessage(ec, note)
}

// failureMessage is the agent message of a failed task: FailureText, with the
// reason and resets_at in its metadata (MetaReason, MetaResetsAt) beside it.
func failureMessage(ec a2a.TaskInfoProvider, rec *delegation.Record) *a2a.Message {
	text := FailureText(rec)
	if note := rec.HumanNote(); note != "" {
		text += "\n" + note
	}
	m := agentMessage(ec, text)
	if rec.Reason != "" {
		m.Metadata = map[string]any{MetaReason: rec.Reason}
		if rec.ResetsAt != "" {
			m.Metadata[MetaResetsAt] = rec.ResetsAt
		}
	}
	return m
}

// LogTail is the last n lines of the file at path, or "" when it cannot be read.
func LogTail(path string, n int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// EnvName is the part of an environment variable's name that identifies the
// delegate: its name upper-cased, every character outside A-Z and 0-9 turned
// into an underscore.
func EnvName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(name) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// Env is the environment the parent's session gets for its open endpoints:
// YNH_DELEGATES (the names, comma-separated), and per delegate
// YNH_DELEGATE_<NAME>_CARD and YNH_DELEGATE_<NAME>_AUTH. With exactly one
// delegate it also sets A2ACLI_AGENT_CARD and A2ACLI_AUTH, which the a2a CLI
// reads by itself; with several it sets neither, so the CLI never silently
// picks one. Two entries whose names map to the same <NAME> are refused,
// naming both.
func Env(eps []*Endpoint) ([]string, error) {
	if len(eps) == 0 {
		return nil, nil
	}
	seen := map[string]*Endpoint{}
	for _, e := range eps {
		k := EnvName(e.Opts.Name)
		if prev, dup := seen[k]; dup {
			return nil, fmt.Errorf("delegates_to entries %s and %s both map to the environment name %s (from %q and %q)\n  Fix: give the delegates different names, or set transport: native on one",
				prev.Opts.Label, e.Opts.Label, k, prev.Opts.Name, e.Opts.Name)
		}
		seen[k] = e
	}
	sorted := append([]*Endpoint(nil), eps...)
	sort.Slice(sorted, func(i, j int) bool { return EnvName(sorted[i].Opts.Name) < EnvName(sorted[j].Opts.Name) })
	var names []string
	var env []string
	for _, e := range sorted {
		k := EnvName(e.Opts.Name)
		names = append(names, e.Opts.Name)
		env = append(env, "YNH_DELEGATE_"+k+"_CARD="+e.CardURL, "YNH_DELEGATE_"+k+"_AUTH=Bearer "+e.Token)
	}
	env = append([]string{"YNH_DELEGATES=" + strings.Join(names, ",")}, env...)
	if len(sorted) == 1 {
		env = append(env, "A2ACLI_AGENT_CARD="+sorted[0].CardURL, "A2ACLI_AUTH=Bearer "+sorted[0].Token)
	}
	return env, nil
}

// ProbeTimeout bounds one Probe, so an endpoint that does not answer can never
// hold up `ynh ps` for longer than this.
const ProbeTimeout = 500 * time.Millisecond

// Probe reports whether the endpoint at card (its base URL) answers: its agent
// card is served and names the delegate. The card needs no token. It gives up
// after ProbeTimeout.
func Probe(card, name string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), ProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(card, "/")+a2asrv.WellKnownAgentCardPath, nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var c struct {
		Name string `json:"name"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&c) != nil {
		return false
	}
	return c.Name == name
}
