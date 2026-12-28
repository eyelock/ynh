package delegation

import (
	"os"
	"path/filepath"
	"testing"
)

// A record's open marker is written in the home that holds the record, whatever
// YNH_HOME says by then: a late writer must not reach another home (ynh #1468).
func TestOpenMarkerFollowsTheRecordsHome(t *testing.T) {
	folder := setup(t)
	home := os.Getenv("YNH_HOME")
	path := RecordPath("local/parent", folder, "dlg-late")
	if err := create(path, &Record{Handle: "dlg-late", Parent: "local/parent", Folder: folder, Status: StatusStarted}); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(home, "delegations-open", "dlg-late")
	if err := os.Remove(marker); err != nil {
		t.Fatalf("no marker after create: %v", err)
	}

	other := t.TempDir()
	t.Setenv("YNH_HOME", other)
	if _, err := Update(path, func(r *Record) { r.Status = StatusRunning }); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(other); err != nil || len(left) != 0 {
		t.Errorf("the other home holds %v (%v), want nothing", left, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("no marker in the record's home: %v", err)
	}
}
