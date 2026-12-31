package delegation

import "github.com/eyelock/ynh/internal/presence"

// Adopt gives session the unfinished delegations among recs whose owner is
// gone, so that a parent that restarted owns its delegates again
// (docs/delegate-sessions.md, "Outliving the parent"). One whose owner is live
// is never taken. recs are updated in place. It is best effort: a delegation it
// cannot take stays orphaned and is tried again at the next call. A session
// with no live presence record takes none, as its delegates would still read as
// orphaned.
func Adopt(recs []*Record, session string) {
	if !presence.IsLive(session) {
		return
	}
	var mine []*Record
	for i, r := range recs {
		if r.Status.Final() || r.OwnerSession == "" {
			continue
		}
		if r.OwnerSession != session {
			if presence.IsLive(r.OwnerSession) {
				continue
			}
			updated, err := Update(RecordPath(r.Parent, r.Folder, r.Handle), func(c *Record) {
				// Checked again under the lock: another session may have just
				// taken it.
				if !c.Status.Final() && !presence.IsLive(c.OwnerSession) {
					c.OwnerSession = session
				}
			})
			if err != nil {
				continue
			}
			recs[i] = updated
		}
		if recs[i].OwnerSession == session && recs[i].Pgid > 1 {
			mine = append(mine, recs[i])
		}
	}
	if len(mine) == 0 {
		return
	}
	// The delegate's session names its owner too: it is what ynh ps, stop and
	// reap read. Set on every call, so one that started while its record was
	// being adopted is caught up.
	entries, err := presence.List(false)
	if err != nil {
		return
	}
	for _, r := range mine {
		for _, e := range entries {
			// The delegate's ynh run leads the record's process group.
			if e.Mode == presence.ModeDelegate && e.WrapperPID == r.Pgid && e.OwnerSession != session {
				_ = presence.SetOwner(e.SessionID, session)
			}
		}
	}
}
