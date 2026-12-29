package vendor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/plugin"
)

// A person's own Cursor run starts in the project: cursor-agent's working
// directory is WorkDir, never the snapshot (ynh #1116 C).
func TestCursorLaunchStartsInWorkDir(t *testing.T) {
	bin := t.TempDir()
	out := filepath.Join(t.TempDir(), "cwd")
	script := "#!/bin/sh\npwd -P > '" + out + "'\nprintf '%s\\n' \"$@\" >> '" + out + "'\n"
	if err := os.WriteFile(filepath.Join(bin, cursorCLI), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	snap, project := t.TempDir(), t.TempDir()

	if err := (&Cursor{WorkDir: project}).LaunchInteractive(snap, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	want, _ := filepath.EvalSymlinks(project)
	if first := strings.SplitN(string(got), "\n", 2)[0]; first != want {
		t.Errorf("started in %q, want the project %q", first, want)
	}
	if strings.Contains(string(got), "--trust") {
		t.Errorf("--trust was passed: %q", got)
	}
	if err := (&Cursor{}).LaunchInteractive(snap, nil); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(out)
	wantSnap, _ := filepath.EvalSymlinks(snap)
	if first := strings.SplitN(string(got), "\n", 2)[0]; first != wantSnap {
		t.Errorf("without WorkDir started in %q, want the snapshot %q", first, wantSnap)
	}
}

func TestCursorProjectLaunchLine(t *testing.T) {
	want := "ynh: Cursor runs in /work/p with this harness loaded as a plugin from outside it; a one-shot run needs a folder Cursor already trusts."
	if got := CursorProjectLaunchLine("/work/p"); got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
}

// A plugin session's hooks are in the plugin hook file, and print mode's
// warnings are read from there.
func TestCursorPrintModeWarningsFromPluginHooks(t *testing.T) {
	dir := t.TempDir()
	files, err := (&Cursor{Plugin: true}).GenerateHookConfig(map[string][]plugin.HookEntry{"on_stop": {{Command: "x"}}})
	if err != nil {
		t.Fatal(err)
	}
	for rel, data := range files {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if w := CursorPrintModeWarnings(dir); len(w) != 1 || !strings.Contains(w[0].Message, "on_stop") {
		t.Errorf("warnings = %v, want one for on_stop", w)
	}
}

func TestCursorLaunchLogKeepsTheNewest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "l.json")
	if l, err := ReadCursorLaunches(path); err != nil || l != nil {
		t.Fatalf("missing log = %v, %v", l, err)
	}
	for i := 0; i < cursorLaunchLogMax+5; i++ {
		if err := NoteCursorLaunch(path, "/p", time.UnixMilli(int64(1000+i))); err != nil {
			t.Fatal(err)
		}
	}
	l, err := ReadCursorLaunches(path)
	if err != nil || len(l) != cursorLaunchLogMax || l[len(l)-1].StartMs != int64(1000+cursorLaunchLogMax+4) {
		t.Fatalf("log = %d entries, last %v, err %v", len(l), l[len(l)-1], err)
	}
}

// Resume picks only a chat ynh launched: started in exactly the project, at or
// just after a noted launch. A chat the person started there without ynh, one
// in another folder, one in a folder below, and one long after a launch are
// never picked.
func TestCursorResolveProjectSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := "/work/project"
	log := filepath.Join(t.TempDir(), "launches.json")
	c := &Cursor{LaunchLog: log}

	if _, err := c.ResolveProjectSession(project); !errors.Is(err, ErrNoResumableSession) {
		t.Fatalf("no launches: err = %v", err)
	}
	// A chat the person started with no launch noted is never picked.
	writeCursorChat(t, home, "g", "chat-own", map[string]any{"cwd": project, "createdAtMs": 500, "updatedAtMs": 9000})
	if _, err := c.ResolveProjectSession(project); !errors.Is(err, ErrNoResumableSession) {
		t.Fatalf("no launches, own chat: err = %v", err)
	}

	for _, ms := range []int64{10000, 50000} {
		if err := NoteCursorLaunch(log, project, time.UnixMilli(ms)); err != nil {
			t.Fatal(err)
		}
	}
	if err := NoteCursorLaunch(log, "/work/other", time.UnixMilli(70000)); err != nil {
		t.Fatal(err)
	}
	writeCursorChat(t, home, "g", "chat-ynh-old", map[string]any{"cwd": project, "createdAtMs": 10500, "updatedAtMs": 12000})
	writeCursorChat(t, home, "g", "chat-ynh-new", map[string]any{"cwd": project, "createdAtMs": 50400, "updatedAtMs": 52000})
	writeCursorChat(t, home, "g", "chat-without-ynh", map[string]any{"cwd": project, "createdAtMs": 50000 + CursorLaunchWindow.Milliseconds() + 1, "updatedAtMs": 999999})
	writeCursorChat(t, home, "g", "chat-below", map[string]any{"cwd": project + "/sub", "createdAtMs": 50500, "updatedAtMs": 999999})
	writeCursorChat(t, home, "g", "chat-other", map[string]any{"cwd": "/work/other", "createdAtMs": 50500, "updatedAtMs": 999999})
	writeCursorChat(t, home, "g", "chat-before", map[string]any{"cwd": project, "createdAtMs": 9999, "updatedAtMs": 999999})

	got, err := c.ResolveProjectSession(project)
	if err != nil || got != "chat-ynh-new" {
		t.Fatalf("picked %q, %v; want chat-ynh-new", got, err)
	}
	if _, err := c.ResolveProjectSession("/work/nowhere"); !errors.Is(err, ErrNoResumableSession) {
		t.Errorf("other folder: err = %v", err)
	}
}

func TestCursorResolveProjectSession_FormatChanged(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	log := filepath.Join(t.TempDir(), "l.json")
	if err := NoteCursorLaunch(log, "/p", time.UnixMilli(1)); err != nil {
		t.Fatal(err)
	}
	writeCursorChat(t, home, "g", "c", map[string]any{"other": 1})
	_, err := (&Cursor{LaunchLog: log}).ResolveProjectSession("/p")
	if err == nil || errors.Is(err, ErrNoResumableSession) {
		t.Errorf("unreadable format must be a distinct error, got %v", err)
	}
}
