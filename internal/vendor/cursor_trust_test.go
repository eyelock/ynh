package vendor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stubCursorAgent puts an "agent" on PATH that runs script.
func stubCursorAgent(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "agent"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestCheckCursorTrust(t *testing.T) {
	trusted := "echo 'Error: " + cursorTrustedAnswer + "' >&2; exit 1"
	untrusted := "echo '" + cursorUntrustedAnswer + "' >&2; exit 1"
	for _, tc := range []struct {
		name, script, why string // why is "" when the folder is trusted
	}{
		{"trusted", trusted, ""},
		{"not trusted", untrusted, "(it does not)"},
		{"both answers", "echo '" + cursorTrustedAnswer + "'; " + untrusted, "(it does not)"},
		{"unknown answer", "echo 'something new'", "not recognised"},
		{"no answer", "exit 0", "not recognised"},
		{"error", "echo 'not logged in' >&2; exit 2", "not recognised"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubCursorAgent(t, tc.script)
			folder := t.TempDir()
			err := CheckCursorTrust(folder)
			if tc.why == "" {
				if err != nil {
					t.Fatalf("err = %v, want trusted", err)
				}
				return
			}
			if err == nil {
				t.Fatal("err = nil, want a refusal")
			}
			for _, want := range []string{folder, tc.why, "run 'agent' in that folder once"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("err = %q, want it to hold %q", err, want)
				}
			}
		})
	}
}

// The question is asked in the folder, with an empty prompt, no stdin, and
// neither --force nor --trust.
func TestCheckCursorTrustQuestion(t *testing.T) {
	record := filepath.Join(t.TempDir(), "asked")
	stubCursorAgent(t, `{ pwd -P; echo "$#:$1:$2"; wc -c; } > '`+record+`'; echo '`+cursorTrustedAnswer+`'`)
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckCursorTrust(folder); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if want, have := folder+" 2:-p: 0", strings.Join(strings.Fields(string(got)), " "); have != want {
		t.Errorf("asked %q, want %q", have, want)
	}
}

// A timeout refuses, even when the trusted answer was already printed.
func TestCheckCursorTrustTimeout(t *testing.T) {
	old := cursorTrustTimeout
	t.Cleanup(func() { cursorTrustTimeout = old })
	cursorTrustTimeout = 200 * time.Millisecond
	stubCursorAgent(t, "echo '"+cursorTrustedAnswer+"'; exec sleep 30")

	start := time.Now()
	err := CheckCursorTrust(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "did not answer within") {
		t.Fatalf("err = %v, want a timeout refusal", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %s", d)
	}
}

func TestCheckCursorTrustWithoutCursor(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	err := CheckCursorTrust(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "could not be asked") {
		t.Fatalf("err = %v, want a refusal naming the error", err)
	}
}
