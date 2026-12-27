package delegation

import (
	"os"
	"testing"
)

func openHandles(t *testing.T) []string {
	t.Helper()
	recs, err := ListOpen()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range recs {
		out = append(out, r.Handle)
	}
	return out
}

// ListOpen names the delegations not yet final, those written before the index
// existed included, and lets go of one when it ends.
func TestListOpenLeavesOutFinishedDelegations(t *testing.T) {
	folder := setup(t)
	add := func(handle string) string {
		path := RecordPath("p", folder, handle)
		if err := create(path, &Record{Handle: handle, Parent: "p", Folder: folder}); err != nil {
			t.Fatal(err)
		}
		return path
	}
	finish := func(path string) {
		if _, err := Update(path, func(r *Record) { r.Status = StatusSucceeded }); err != nil {
			t.Fatal(err)
		}
	}
	finish(add("dlg-done"))
	old := add("dlg-old")
	if err := os.RemoveAll(openDir()); err != nil { // as an earlier ynh left it
		t.Fatal(err)
	}
	for range 2 { // building the index, then reading it
		if got := openHandles(t); len(got) != 1 || got[0] != "dlg-old" {
			t.Fatalf("open = %v, want dlg-old", got)
		}
	}
	added := add("dlg-new")
	if got := openHandles(t); len(got) != 2 {
		t.Fatalf("open = %v, want two", got)
	}
	finish(old)
	finish(added)
	if got := openHandles(t); len(got) != 0 {
		t.Fatalf("open = %v, want none", got)
	}
}
