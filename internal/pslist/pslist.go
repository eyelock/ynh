// Package pslist is the listing behind `ynh ps` and the ynh_ps MCP tool: the
// local presence records, merged with what each live session's A2A endpoints
// answer, and the questions delegates have asked (docs/presence.md). Both
// callers use List, so the two never differ.
package pslist

import (
	"strings"
	"sync"
	"time"

	"github.com/eyelock/ynh/internal/a2aserve"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/presence"
)

// What the A2A endpoint source adds to the local record (docs/presence.md).
const (
	// StatusUnreachable marks a delegate record whose endpoint does not answer.
	StatusUnreachable = "unreachable"
	// StatusIdle marks a delegate known only from an endpoint that answers
	// while no task of it is running.
	StatusIdle = "idle"
	// SourceEndpoint marks a delegate known only from its endpoint.
	SourceEndpoint = "endpoint"
)

// Session is one session of the listing: its presence entry and the questions
// its delegates have asked it that nobody has answered.
type Session struct {
	presence.Entry
	// Source is "endpoint" for a delegate known only from its A2A endpoint
	// (it has no local record); absent for a session ynh recorded.
	Source string `json:"source,omitempty"`
	// Parent is the address of the session that woke this one (a delegate's
	// owner session); absent for a session nobody woke.
	Parent string `json:"parent,omitempty"`
	// Endpoint is the card URL of the delegate's A2A endpoint, when the
	// session has one.
	Endpoint      string     `json:"endpoint,omitempty"`
	OpenQuestions []Question `json:"open_questions,omitempty"`
}

// Question is an open question from a delegate, with how long it has waited.
type Question struct {
	Delegate       string `json:"delegate"`
	Handle         string `json:"handle"`
	Question       string `json:"question"`
	AskedAt        string `json:"asked_at"`
	WaitingSeconds int    `json:"waiting_seconds"`
}

// Result is the JSON shape of `ynh ps --format json`.
type Result struct {
	Sessions []Session `json:"sessions"`
}

// folderSafe turns a harness id into its folder-safe form: the presence entry
// names a parent such as local/name as local--name.
func folderSafe(id string) string {
	return strings.ReplaceAll(id, "/", "--")
}

// HarnessMatches reports whether a recorded harness name is the parent id, its
// last path segment, or the parent id in its folder-safe form (local--name for
// local/name).
func HarnessMatches(recorded, parent string) bool {
	if recorded == "" {
		return false
	}
	return recorded == parent || strings.HasSuffix(parent, "/"+recorded) || folderSafe(recorded) == folderSafe(parent)
}

// List is what `ynh ps` and the ynh_ps MCP tool return. A delegate's
// open question is listed against the newest live non-delegate session of the
// parent harness in the folder the delegation ran in: the session whose chat
// it surfaces in.
func List(all bool) (Result, error) {
	es, err := presence.List(all)
	res := Result{Sessions: make([]Session, len(es))}
	for i, e := range es {
		res.Sessions[i].Entry = e
	}
	if err != nil {
		return res, err
	}
	recs, lerr := delegation.ListOpen()
	if lerr != nil {
		recs = nil // the questions and running tasks are extra; the listing stands without them
	}
	merge(&res, Probe, recs)
	for i := range res.Sessions {
		s := &res.Sessions[i]
		if s.OwnerSession != "" {
			s.Parent = presence.Address(s.OwnerSession)
		}
		if s.Bead == "" {
			// A live interactive session that took a queued task works on its bead.
			for _, r := range recs {
				if r.Bead != "" && !r.Status.Final() && r.Route == delegation.RouteLive && r.Session == s.SessionID {
					s.Bead = r.Bead
				}
			}
		}
	}
	now := time.Now()
	for _, rec := range recs {
		if rec.Status.Final() {
			continue
		}
		var q *delegation.Question
		for i := range rec.Questions {
			if rec.Questions[i].Open() {
				q = &rec.Questions[i]
				break
			}
		}
		if q == nil {
			continue
		}
		owner := -1
		if rec.OwnerSession != "" {
			for i, e := range es {
				if e.SessionID == rec.OwnerSession && e.Status == presence.StatusLive {
					owner = i
				}
			}
			if owner < 0 {
				continue
			}
		}
		for i, e := range es {
			if owner >= 0 {
				break // the record names its owner: no guess
			}
			if e.Status == presence.StatusLive && e.Mode != presence.ModeDelegate && e.Cwd == rec.Folder && HarnessMatches(e.Harness, rec.Parent) {
				owner = i // oldest first, so the newest wins
			}
		}
		if owner < 0 {
			continue
		}
		name := rec.Delegate
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		res.Sessions[owner].OpenQuestions = append(res.Sessions[owner].OpenQuestions, Question{
			Delegate: name, Handle: rec.Handle, Question: q.Text,
			AskedAt: q.AskedAt.UTC().Format(time.RFC3339), WaitingSeconds: int(now.Sub(q.AskedAt).Seconds()),
		})
	}
	return res, nil
}

// Probe asks one A2A endpoint whether it answers (bounded by
// a2aserve.ProbeTimeout); a test replaces it.
var Probe = a2aserve.Probe

// merge is the second source of the listing: the A2A endpoints each live
// session opened for its delegates. Every endpoint is asked at once, so the
// listing waits one a2aserve.ProbeTimeout at most. An endpoint that answers
// lends its address to the delegate's local record, or, when the delegate has
// none, shows as a delegate of its own (source "endpoint"): live while a
// delegation of it is running in the session's folder, idle otherwise. A live
// delegate record whose endpoint does not answer reads as unreachable.
func merge(res *Result, probe func(card, name string) bool, recs []*delegation.Record) {
	type ask struct {
		owner int
		ep    presence.Endpoint
		up    bool
	}
	var asks []*ask
	for i, s := range res.Sessions {
		if s.Status != presence.StatusLive || s.Mode == presence.ModeDelegate {
			continue
		}
		for _, ep := range s.Endpoints {
			asks = append(asks, &ask{owner: i, ep: ep})
		}
	}
	if len(asks) == 0 {
		return
	}
	var wg sync.WaitGroup
	for _, a := range asks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.up = probe(a.ep.Card, a.ep.Name)
		}()
	}
	wg.Wait()
	n := len(res.Sessions)
	for _, a := range asks {
		owner := res.Sessions[a.owner]
		matched := false
		for i := 0; i < n; i++ {
			d := &res.Sessions[i]
			if d.Mode != presence.ModeDelegate || d.OwnerSession != owner.SessionID ||
				d.Status == presence.StatusDead || d.Status == presence.StatusEnded ||
				(d.Harness != a.ep.Name && !HarnessMatches(d.Harness, a.ep.Delegate)) {
				continue
			}
			matched = true
			d.Endpoint = a.ep.Card
			if !a.up {
				d.Status = StatusUnreachable
			}
		}
		if a.up && !matched {
			status, state := StatusIdle, presence.StateIdle
			if running(recs, owner, a.ep) {
				status, state = presence.StatusLive, presence.StateBusy
			}
			res.Sessions = append(res.Sessions, Session{
				Entry: presence.Entry{Record: presence.Record{
					SessionID: "a2a:" + a.ep.Card, Harness: a.ep.Name, Vendor: owner.Vendor, Cwd: owner.Cwd,
					Mode: presence.ModeDelegate, OwnerSession: owner.SessionID,
					Address: "a2a:" + a.ep.Card, State: state, LastBeat: time.Now().UTC(),
				}, Status: status},
				Source: SourceEndpoint, Endpoint: a.ep.Card,
			})
		}
	}
}

// running reports whether a delegation of the endpoint's delegate is still
// going in the folder of the session that opened it.
func running(recs []*delegation.Record, owner Session, ep presence.Endpoint) bool {
	for _, r := range recs {
		if r.Status.Final() || r.Delegate != ep.Delegate {
			continue
		}
		if r.OwnerSession != "" {
			if r.OwnerSession == owner.SessionID {
				return true
			}
			continue
		}
		// A record made before the owner was recorded: guess from the folder.
		if r.Folder == owner.Cwd && HarnessMatches(owner.Harness, r.Parent) {
			return true
		}
	}
	return false
}
