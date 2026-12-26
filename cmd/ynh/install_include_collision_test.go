package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// collisionHarness writes a harness whose top level includes src at refTop and
// whose profile "retro" includes it at refProfile.
func collisionHarness(t *testing.T, src, refTop, refProfile string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "consumer")
	inc := func(ref string) map[string]any {
		m := map[string]any{"git": "file://" + src}
		if ref != "" {
			m["ref"] = ref
		}
		return m
	}
	hj := map[string]any{
		"name": "consumer", "version": "1.0.0",
		"includes": []any{inc(refTop)},
		"profiles": map[string]any{"retro": map[string]any{"includes": []any{inc(refProfile)}}},
	}
	data, err := json.Marshal(hj)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePluginJSONFile(dir, data); err != nil {
		t.Fatal(err)
	}
	return dir
}

// twoRefRepo is a git repo declaring one sensor, tagged v1 and v2.
func twoRefRepo(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "pub")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRepo(t, src, "lint")
	gitIn(t, src, "tag", "v1")
	if err := os.WriteFile(filepath.Join(src, "NOTE.md"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, src, "add", "-A")
	gitIn(t, src, "commit", "-qm", "v2")
	gitIn(t, src, "tag", "v2")
	return src
}

// The same git+path at two refs, one at the top level and one in a profile, is
// refused at install, naming each ref and the profile. The profile's ref is
// never named at the top level, so install has to fetch it to see this.
func TestInstall_RefusesProfileIncludeAtAnotherRef(t *testing.T) {
	home := fakeHome(t)
	src := twoRefRepo(t)
	dir := collisionHarness(t, src, "v1", "v2")

	var out bytes.Buffer
	var err error
	captureStdout(t, &out, func() { err = cmdInstall([]string{dir}) })
	if err == nil {
		t.Fatalf("install succeeded; want a sensor collision refusal\n%s", out.String())
	}
	for _, want := range []string{"profile retro", "ref v1", "ref v2", "top level", "lint"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if _, statErr := os.Stat(filepath.Join(home, "bin", "consumer")); !os.IsNotExist(statErr) {
		t.Errorf("a launcher was written despite the refusal (stat err: %v)", statErr)
	}
}

// The same include at one ref, top level and profile, is one source: it installs.
func TestInstall_SameIncludeInProfileInstalls(t *testing.T) {
	fakeHome(t)
	src := twoRefRepo(t)
	dir := collisionHarness(t, src, "v1", "v1")

	var out bytes.Buffer
	var err error
	captureStdout(t, &out, func() { err = cmdInstall([]string{dir}) })
	if err != nil {
		t.Fatalf("one include at one ref must install: %v\n%s", err, out.String())
	}
}
