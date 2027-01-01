package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

// Install refuses a mismatched type, and an install that has since gone bad is
// refused by run and can still be repaired with `mcp update`.
func TestCmdInstall_RefusesMCPTypeMismatch(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := t.TempDir()
	path := plugin.PluginPath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(server string) {
		t.Helper()
		m := `{"name":"typed","version":"1","default_vendor":"claude","mcp_servers":{"a":` + server + `}}`
		if err := os.WriteFile(path, []byte(m), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const bad, good = `{"type":"sse","command":"p"}`, `{"command":"p"}`
	const want = "type sse requires url"

	write(bad)
	var out bytes.Buffer
	var err error
	captureStdout(t, &out, func() { err = cmdInstall([]string{dir}) })
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("install error = %v, want %q", err, want)
	}

	write(good)
	captureStdout(t, &out, func() { err = cmdInstall([]string{dir}) })
	if err != nil {
		t.Fatalf("install: %v\n%s", err, out.String())
	}
	write(bad)
	captureStdout(t, &out, func() { err = cmdRun([]string{"local/typed"}) })
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("run error = %v, want %q", err, want)
	}
	captureStdout(t, &out, func() { err = cmdMCP([]string{"update", "local/typed", "a", "--type", "stdio"}) })
	if err != nil {
		t.Fatalf("mcp update: %v", err)
	}
}
