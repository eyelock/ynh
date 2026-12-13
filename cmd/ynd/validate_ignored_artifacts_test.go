package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureStderr returns what f writes to os.Stderr.
func captureStderr(t *testing.T, f func()) string {
	t.Helper()
	orig := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = orig }()
	out := make(chan string)
	go func() {
		var sb strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			sb.Write(buf[:n])
			if err != nil {
				break
			}
		}
		out <- sb.String()
	}()
	f()
	_ = w.Close()
	return <-out
}

func TestValidateWarnsOnIgnoredAgentsArtifacts(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".agents/harness", "plugin.json"), []byte(`{"name":"h","version":"0.1.0"}`))
	writeFile(t, filepath.Join(dir, ".agents/skills/x", "SKILL.md"), []byte("x"))
	got := captureStderr(t, func() { _ = validateHarness(dir) })
	if !strings.Contains(got, ".agents/skills (1 skill)") || !strings.Contains(got, "#1201") {
		t.Errorf("want the ignored-artifacts warning, got:\n%s", got)
	}

	clean := t.TempDir()
	writeFile(t, filepath.Join(clean, ".agents/harness", "plugin.json"), []byte(`{"name":"h","version":"0.1.0"}`))
	writeFile(t, filepath.Join(clean, "skills/x", "SKILL.md"), []byte("x"))
	got = captureStderr(t, func() { _ = validateHarness(clean) })
	if strings.Contains(got, "ynh does not yet read") {
		t.Errorf("root-only tree must print nothing new, got:\n%s", got)
	}
}
