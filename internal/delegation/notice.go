package delegation

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/config"
)

// A notice tells the live session that owns a delegation (Record.OwnerSession)
// that its delegate asked a question, or that the run ended
// (docs/delegate-sessions.md, "Notices to the owning session"). The two are
// separate, so a question nobody answers, or that lapses, never holds or loses
// the notice that the run ended.
//
// A session that reads notices has a folder, $YNH_HOME/notices/<session>/,
// which `ynh run` makes for it and removes when it ends; no notice is written
// for a session without one. A notice is a small pointer file there, removed
// once the session has been told or has read the state itself. The delegation
// record stays the truth: a session that ends first leaves nothing behind that
// delegate_list does not show.
//
// The folder also holds a marker, .<handle>.live, naming the record of each run
// of the session's that has not ended, so SettleOwned reads those alone and not
// every record the parent has ever written.

// Kinds of notice (Notice.Kind).
const (
	NoticeAsks     = "asks"
	NoticeFinished = "finished"
)

// Notice is one thing a session has not yet been told about a delegation.
type Notice struct {
	Kind string
	// Handle is the delegation's handle, what delegate_status takes.
	Handle string
	// Delegate is the delegate harness's name.
	Delegate string
	// Status is the record's status now.
	Status Status
	At     time.Time
	file   string
}

// Key names the notice within its session.
func (n Notice) Key() string { return filepath.Base(n.file) }

type noticeFile struct {
	Record   string    `json:"record"`
	Kind     string    `json:"kind"`
	Question string    `json:"question,omitempty"`
	At       time.Time `json:"at"`
}

// noticeDir is the session's notice folder, "" for an id that is not a plain
// file name.
func noticeDir(session string) string {
	if session == "" || session == "." || session == ".." || strings.ContainsAny(session, `/\`) {
		return ""
	}
	return filepath.Join(config.HomeDir(), "notices", session)
}

// OpenNotices makes session a reader of notices until the returned function is
// called, which removes what it was never told.
func OpenNotices(session string) (func(), error) {
	dir := noticeDir(session)
	if dir == "" {
		return nil, errors.New("opening notices: not a session id")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return func() { _ = os.RemoveAll(dir) }, nil
}

// NoticesOpen reports whether session reads notices.
func NoticesOpen(session string) bool {
	dir := noticeDir(session)
	if dir == "" {
		return false
	}
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

// postNotices writes the notices for what an update changed: the record went
// from was to a final status, or gained questions past the asked it had. Update
// calls it under the record's lock, before it writes the record, so whoever
// reads the new state finds the notice already there to clear. A notice that
// cannot be written is lost, and the record still says what happened.
func postNotices(path string, r *Record, was Status, asked int) {
	if !NoticesOpen(r.OwnerSession) {
		return
	}
	dir := noticeDir(r.OwnerSession)
	post := func(name string, n noticeFile) {
		n.Record, n.At = path, time.Now().UTC()
		data, err := json.Marshal(n)
		if err != nil {
			return
		}
		// Renamed into place, so a reader never sees half a notice. No
		// MkdirAll: a folder gone is a session that has ended.
		tmp := filepath.Join(dir, "."+name+".tmp")
		if os.WriteFile(tmp, data, 0o644) == nil {
			_ = os.Rename(tmp, filepath.Join(dir, name))
		}
	}
	for i := asked; i < len(r.Questions); i++ {
		if q := r.Questions[i]; q.Open() {
			post(r.Handle+".ask."+q.ID, noticeFile{Kind: NoticeAsks, Question: q.ID})
		}
	}
	if r.Status.Final() && !was.Final() {
		post(r.Handle+".end", noticeFile{Kind: NoticeFinished})
	}
}

// trackLive keeps r's marker in its owner's folder while the run has not ended.
// Update and create call it once the record is written.
func trackLive(path string, r *Record) {
	if !NoticesOpen(r.OwnerSession) {
		return
	}
	dir := noticeDir(r.OwnerSession)
	marker := filepath.Join(dir, "."+r.Handle+liveSuffix)
	if r.Status.Final() {
		_ = os.Remove(marker)
		return
	}
	if _, err := os.Stat(marker); err == nil {
		return
	}
	tmp := marker + ".tmp"
	if os.WriteFile(tmp, []byte(path), 0o644) == nil {
		_ = os.Rename(tmp, marker)
	}
}

const liveSuffix = ".live"

// Notices lists what session has not yet been told, oldest first. A question
// since answered or lapsed, or left open by a run that has ended, can no longer
// be answered and is dropped. A notice the record does not show yet (the update
// that posted it is still writing) waits for the next look.
func Notices(session string) []Notice {
	dir := noticeDir(session)
	if dir == "" {
		return nil
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Notice
	for _, f := range files {
		if f.IsDir() || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		file := filepath.Join(dir, f.Name())
		data, err := os.ReadFile(file)
		var p noticeFile
		if err != nil || json.Unmarshal(data, &p) != nil {
			continue
		}
		rec, err := Load(p.Record)
		if errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(file)
			continue
		}
		if err != nil {
			continue
		}
		switch p.Kind {
		case NoticeAsks:
			var q *Question
			for i := range rec.Questions {
				if rec.Questions[i].ID == p.Question {
					q = &rec.Questions[i]
				}
			}
			if q == nil {
				continue
			}
			if !q.Open() || rec.Status.Final() {
				_ = os.Remove(file)
				continue
			}
		case NoticeFinished:
			if !rec.Status.Final() {
				continue
			}
		default:
			continue
		}
		name := rec.Delegate[strings.LastIndex(rec.Delegate, "/")+1:]
		out = append(out, Notice{Kind: p.Kind, Handle: rec.Handle, Delegate: name, Status: rec.Status, At: p.At, file: file})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.Before(out[j].At)
		}
		return out[i].Key() < out[j].Key()
	})
	return out
}

// DropNotices removes notices the session has been told of.
func DropNotices(ns []Notice) {
	for _, n := range ns {
		if n.file != "" {
			_ = os.Remove(n.file)
		}
	}
}

// SeenNotices removes the notices session no longer needs because it has just
// read rec's state. Only what rec shows is cleared: a question asked since it
// was read keeps its notice.
func SeenNotices(session string, rec *Record) {
	dir := noticeDir(session)
	if dir == "" || rec.OwnerSession != session {
		return
	}
	for _, q := range rec.Questions {
		_ = os.Remove(filepath.Join(dir, rec.Handle+".ask."+q.ID))
	}
	if rec.Status.Final() {
		_ = os.Remove(filepath.Join(dir, rec.Handle+".end"))
	}
}

// SettleOwned reconciles the runs session owns that have not ended, so one whose
// own process died without recording its end is still noticed with no one
// asking for its status. It reads only the records the session's markers name,
// so finished delegations cost nothing. A task still queued at a live session is
// left alone: reconciling one starts a headless session, which stays the
// sender's next status read to do.
func SettleOwned(session string) {
	dir := noticeDir(session)
	if dir == "" {
		return
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), ".") || !strings.HasSuffix(f.Name(), liveSuffix) {
			continue
		}
		marker := filepath.Join(dir, f.Name())
		path, err := os.ReadFile(marker)
		if err != nil {
			continue
		}
		r, err := Load(string(path))
		if errors.Is(err, os.ErrNotExist) || (err == nil && r.Status.Final()) {
			_ = os.Remove(marker)
			continue
		}
		if err == nil && r.Status != StatusQueued {
			_, _ = Reconcile(string(path))
		}
	}
}
