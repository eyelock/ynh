package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
)

// fakeDocker stands a docker on PATH: build writes the image id, `run ... trust
// show` prints show (or fails when show is empty), `run ... version` prints
// version, and every call is logged. It returns the log's path.
func fakeDocker(t *testing.T, show, version string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake docker is a shell script")
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	showCmd := "cat <<'JSON'\n" + show + "\nJSON"
	if show == "" {
		showCmd = "echo 'unknown command: trust' >&2; exit 1"
	}
	script := fmt.Sprintf(`#!/bin/sh
echo "$*" >> '%s'
case "$*" in
  "build --iidfile "*) printf 'sha256:built' > "$3" ;;
  *" trust show "*)
%s
;;
  *" version") echo '%s' ;;
esac
`, log, showCmd, version)
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// A build is tagged only when the image's own ynh accepts the baked record
// (ynh #1343). The base is not local here, so no label says its version.
func TestCmdImage_ChecksTrustInTheBuiltImage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	id := installTestHarness(t, "checked")
	acceptForTest(t, id)
	stubBaseLabels(t, "")

	var dry bytes.Buffer
	if err := cmdImageTo([]string{id, "--dry-run"}, &dry, io.Discard); err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(dry.String(), `dev.ynh.harness.trust-digest="`)
	digest, _, _ := strings.Cut(after, `"`)
	if digest == "" {
		t.Fatalf("no trust digest label:\n%s", dry.String())
	}

	tests := []struct {
		name string
		show string // "" means the base's ynh has no `trust show`
		ok   bool
	}{
		{"accepted by the image", `{"state":"accepted","digest":"` + digest + `"}`, true},
		{"older scheme reads changed", `{"state":"changed","digest":"sha256:8240550f0f9fd722"}`, false},
		{"another digest", `{"state":"no-commands","digest":"sha256:8240550f0f9fd722"}`, false},
		{"record not found", `{"state":"no-commands","digest":"` + digest + `"}`, false},
		{"moved source or commit", `{"state":"changed","digest":"` + digest + `"}`, false},
		{"base with no trust command", "", false},
		{"unreadable answer", "not json", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := fakeDocker(t, tt.show, "0.18.2")
			var stderr bytes.Buffer
			err := cmdImageTo([]string{id, "--tag", "t:1"}, io.Discard, &stderr)
			calls, readErr := os.ReadFile(log)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if got := strings.Contains(string(calls), "tag sha256:built t:1"); got != tt.ok {
				t.Errorf("tagged = %v, want %v\n%s", got, tt.ok, calls)
			}
			if tt.ok {
				if err != nil {
					t.Fatalf("build failed: %v", err)
				}
				return
			}
			if !isUntrusted(err) {
				t.Fatalf("err = %v, want an untrusted refusal", err)
			}
			for _, want := range []string{"carries ynh 0.18.2", "this ynh (" + config.Version + ")", "--base <image>"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error missing %q:\n%s", want, err)
				}
			}
			if strings.Contains(stderr.String(), "Harness image built") {
				t.Errorf("a refused build reported success:\n%s", stderr.String())
			}
		})
	}
}
