package presence

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// A record an earlier ynh ended sits beside the running ones: the first
// listing moves it, and only a listing of all reads it after that.
func TestEndedRecordsAreKeptApart(t *testing.T) {
	home(t)
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(Record{SessionID: "old", Ended: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path("old"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if es, err := List(false); err != nil || len(es) != 0 {
		t.Fatalf("List(false) = %+v, %v", es, err)
	}
	if _, err := os.Stat(path("old")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ended record still beside the running ones: %v", err)
	}
	es, err := List(true)
	if e, ok := find(es, "old"); err != nil || !ok || e.Status != StatusEnded {
		t.Fatalf("List(true) = %+v, %v", es, err)
	}
	if err := Remove(es[0]); err != nil {
		t.Fatal(err)
	}
	if es, err := List(true); err != nil || len(es) != 0 {
		t.Fatalf("after Remove: %+v, %v", es, err)
	}
}
