package presence

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ownerSuffix names the file that holds the session which adopted a delegate
// after its first owner went (docs/delegate-sessions.md, "Outliving the
// parent"). It sits beside the record rather than in it because the delegate's
// own wrapper rewrites the record at every heartbeat.
const ownerSuffix = ".owner"

// SetOwner makes owner the owner of session id's record from the next read on.
func SetOwner(id, owner string) error {
	if id == "" || strings.ContainsAny(id, `/\`) {
		return fmt.Errorf("presence: invalid session id %q", id)
	}
	tmp, err := os.CreateTemp(Dir(), id+".*.tmp")
	if err != nil {
		return fmt.Errorf("writing presence owner: %w", err)
	}
	_, werr := tmp.WriteString(owner)
	cerr := tmp.Close()
	err = errors.Join(werr, cerr)
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(Dir(), id+ownerSuffix))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("writing presence owner: %w", err)
	}
	return nil
}

// adopted is r under the owner that adopted it, r unchanged when none did.
func adopted(r Record) Record {
	if strings.ContainsAny(r.SessionID, `/\`) {
		return r
	}
	if data, err := os.ReadFile(filepath.Join(Dir(), r.SessionID+ownerSuffix)); err == nil && len(data) > 0 {
		r.OwnerSession = string(data)
	}
	return r
}

// IsLive reports whether session id has a record here whose wrapper process is
// still running.
func IsLive(id string) bool {
	if id == "" || strings.ContainsAny(id, `/\`) {
		return false
	}
	data, err := os.ReadFile(path(id))
	if err != nil {
		return false
	}
	var r Record
	return json.Unmarshal(data, &r) == nil && !r.Ended && Alive(r)
}
