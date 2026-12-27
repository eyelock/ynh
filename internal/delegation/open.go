package delegation

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eyelock/ynh/internal/config"
)

// The open index names the records of the delegations that are not final, one
// file per handle holding the record's path, so that a session listing reads
// those alone and not every record ever written.

// openBuilt marks an index that holds the records written before it existed.
const openBuilt = ".built"

func openDir() string { return filepath.Join(config.HomeDir(), "delegations-open") }

// trackOpen keeps r in the index while it is not final. Update and create call
// it once the record is written. A failure is not reported: the record is the
// truth, and the listing's view of it is extra.
func trackOpen(path string, r *Record) {
	marker := filepath.Join(openDir(), r.Handle)
	if r.Status.Final() {
		_ = os.Remove(marker)
		return
	}
	if _, err := os.Stat(marker); err == nil {
		return
	}
	if os.MkdirAll(openDir(), 0o755) != nil {
		return
	}
	tmp := marker + ".tmp"
	if os.WriteFile(tmp, []byte(path), 0o644) == nil {
		_ = os.Rename(tmp, marker)
	}
}

// ListOpen returns the records of every parent's delegations that are not
// final, oldest first. The first call under a home reads every record to build
// the index; later ones cost nothing for the finished ones.
func ListOpen() ([]*Record, error) {
	dir := openDir()
	if _, err := os.Stat(filepath.Join(dir, openBuilt)); err != nil {
		return buildOpen()
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []*Record
	for _, f := range files {
		if strings.Contains(f.Name(), ".") {
			continue // openBuilt, or a marker still being written
		}
		marker := filepath.Join(dir, f.Name())
		path, err := os.ReadFile(marker)
		if err != nil {
			continue
		}
		r, err := Load(string(path))
		if errors.Is(err, os.ErrNotExist) || (err == nil && r.Status.Final()) {
			_ = os.Remove(marker) // final is for good, so this cannot drop a live one
			continue
		}
		if err == nil {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// buildOpen indexes the records there are and returns those not final.
func buildOpen() ([]*Record, error) {
	all, err := ListAll()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(Dir()); err != nil {
		return nil, nil // no delegation was ever made: nothing to write
	}
	var out []*Record
	for _, r := range all {
		if !r.Status.Final() {
			trackOpen(RecordPath(r.Parent, r.Folder, r.Handle), r)
			out = append(out, r)
		}
	}
	if os.MkdirAll(openDir(), 0o755) == nil {
		_ = os.WriteFile(filepath.Join(openDir(), openBuilt), nil, 0o644)
	}
	return out, nil
}
