//go:build unix

package telemetry

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	spool "github.com/eyelock/ynr/spoolexporter"
)

// With no ynr serve to ship them, ynh's files in local/ stay within the spool
// exporter's folder limit: a run removes ynh's oldest ones and counts them.
// Another tool's files are not ynh's to remove.
func TestSetup_KeepsItsSpoolFilesWithinTheFolderLimit(t *testing.T) {
	clearTelemetryEnv(t)
	dir := filepath.Join(t.TempDir(), "spool", "local")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YNR_SPOOL", dir)

	// Sparse files, so passing the byte limit costs no disk.
	const size = spool.DefaultMaxFolderBytes / 2
	seed := func(name string, age time.Duration) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		return path
	}
	oldest := seed("ynh-"+newInstanceID()+"-000001.jsonl", 3*time.Hour)
	older := seed("ynh-"+newInstanceID()+"-000001.jsonl", 2*time.Hour)
	newer := seed("ynh-"+newInstanceID()+"-000001.jsonl", time.Hour)
	other := seed("ynm-"+newInstanceID()+"-000001.jsonl", 4*time.Hour)

	tel := Setup("9.9.9", Options{}, io.Discard)
	tel.StartRun().Finish("converged", true)
	tel.Shutdown()

	for _, path := range []string{oldest, older} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", filepath.Base(path), err)
		}
	}
	for _, path := range []string{newer, other} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s was removed: %v", filepath.Base(path), err)
		}
	}
	var total int64
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "ynh-") {
			info, err := e.Info()
			if err != nil {
				t.Fatal(err)
			}
			total += info.Size()
		}
	}
	if total > spool.DefaultMaxFolderBytes {
		t.Errorf("ynh's files hold %d bytes, over the limit of %d", total, int64(spool.DefaultMaxFolderBytes))
	}
	counted, err := os.ReadFile(filepath.Join(dir, ".ynh.trim"))
	if err != nil || !strings.Contains(string(counted), `"files":2`) {
		t.Errorf("removals not counted in .ynh.trim: %q, %v", counted, err)
	}
}
