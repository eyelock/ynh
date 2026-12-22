package vendor

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func cxWriteFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCodexSessionHomeLinksUserHomeAndMergesSkills(t *testing.T) {
	user, run, root := t.TempDir(), t.TempDir(), t.TempDir()
	cxWriteFile(t, filepath.Join(user, "auth.json"), "{}")
	cxWriteFile(t, filepath.Join(user, "config.toml"), "")
	cxWriteFile(t, filepath.Join(user, "skills", "mine", "SKILL.md"), "x")
	cxWriteFile(t, filepath.Join(user, "skills", "clash", "SKILL.md"), "user")
	cxWriteFile(t, filepath.Join(user, "skills", ".system", "s"), "x")
	cxWriteFile(t, filepath.Join(run, ".codex", "skills", "clash", "SKILL.md"), "harness")
	cxWriteFile(t, filepath.Join(run, ".codex", "skills", "theirs", "SKILL.md"), "h")

	h, err := PrepareCodexSessionHome(root, run, user)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"auth.json", "config.toml", "sessions", "auth.lock", "auth.json.lock"} {
		if dest, err := os.Readlink(filepath.Join(h.Dir, n)); err != nil || dest != filepath.Join(user, n) {
			t.Errorf("%s is not linked into the user's home: %q %v", n, dest, err)
		}
	}
	if _, err := os.Stat(filepath.Join(user, "sessions")); err != nil {
		t.Errorf("the user's sessions folder was not made: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(h.Dir, "skills", "clash", "SKILL.md"))
	if string(got) != "harness" {
		t.Errorf("clash = %q, the harness's skill must win", got)
	}
	for _, n := range []string{"mine", "theirs"} {
		if _, err := os.Stat(filepath.Join(h.Dir, "skills", n, "SKILL.md")); err != nil {
			t.Errorf("skill %s missing: %v", n, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "skills", ".system")); err == nil {
		t.Error("the user's .system skills were linked; Codex writes its own")
	}
	if len(h.Clashes) != 1 || h.Clashes[0] != "clash" {
		t.Errorf("clashes = %v", h.Clashes)
	}
	// The user's own skill is untouched by the clash.
	if b, _ := os.ReadFile(filepath.Join(user, "skills", "clash", "SKILL.md")); string(b) != "user" {
		t.Errorf("the user's skill was changed: %q", b)
	}
	// Codex records a session's file under the session home, so that path
	// must still resolve once the home is released.
	cxWriteFile(t, filepath.Join(h.Dir, "sessions", "2026", "rollout-1.jsonl"), "r")
	h.Remove()
	if _, err := os.Stat(filepath.Join(h.Dir, "sessions", "2026", "rollout-1.jsonl")); err != nil {
		t.Errorf("the recorded session path no longer resolves: %v", err)
	}
	left, err := os.ReadDir(h.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		if e.Name() != "sessions" && e.Name() != "archived_sessions" {
			t.Errorf("%s was left in the released session home", e.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(user, "auth.json")); err != nil {
		t.Errorf("removing the session home removed the user's file: %v", err)
	}
}

func TestCodexSessionHomeKeepsFirstWritesOnAnEmptyUserHome(t *testing.T) {
	user := filepath.Join(t.TempDir(), "codex") // not there yet
	h, err := PrepareCodexSessionHome(t.TempDir(), t.TempDir(), user)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"auth.json", "config.toml", "history.jsonl"}
	for _, n := range names {
		cxWriteFile(t, filepath.Join(h.Dir, n), n)
	}
	h.Remove()
	for _, n := range names {
		if b, err := os.ReadFile(filepath.Join(user, n)); err != nil || string(b) != n {
			t.Errorf("%s written in the session is not in the user's home: %q %v", n, b, err)
		}
	}
}

func TestSweepCodexSessionHomesRemovesDeadOwnersOnly(t *testing.T) {
	root := t.TempDir()
	dead := filepath.Join(root, "codex-dead")
	live := filepath.Join(root, "codex-live")
	cxWriteFile(t, filepath.Join(dead, codexPidFile), "2147483646")
	cxWriteFile(t, filepath.Join(live, codexPidFile), strconv.Itoa(os.Getpid()))
	SweepCodexSessionHomes(root)
	if _, err := os.Stat(dead); err == nil {
		t.Error("a dead session's home was kept")
	}
	if _, err := os.Stat(live); err != nil {
		t.Error("a live session's home was removed")
	}
}

func TestCodexSessionHomePassesASignOutToTheUserHome(t *testing.T) {
	release := map[string]func(t *testing.T, root string, h *CodexSessionHome){
		"session end": func(_ *testing.T, _ string, h *CodexSessionHome) { h.Remove() },
		"sweep after a crash": func(t *testing.T, root string, h *CodexSessionHome) {
			// A dead owner, written in place so the home's own time stays.
			cxWriteFile(t, filepath.Join(h.Dir, codexPidFile), "2147483646")
			SweepCodexSessionHomes(root)
		},
	}
	for how, end := range release {
		for _, tc := range []struct {
			name string
			in   func(t *testing.T, h *CodexSessionHome, userAuth string)
			kept bool
		}{
			{"signed out", func(t *testing.T, h *CodexSessionHome, _ string) {
				if err := os.Remove(filepath.Join(h.Dir, "auth.json")); err != nil {
					t.Fatal(err)
				}
			}, false},
			{"still signed in", func(*testing.T, *CodexSessionHome, string) {}, true},
			{"link replaced by a file", func(t *testing.T, h *CodexSessionHome, _ string) {
				p := filepath.Join(h.Dir, "auth.json")
				if err := os.Remove(p); err != nil {
					t.Fatal(err)
				}
				cxWriteFile(t, p, "{}")
			}, true},
			{"signed in again elsewhere", func(t *testing.T, h *CodexSessionHome, userAuth string) {
				if err := os.Remove(filepath.Join(h.Dir, "auth.json")); err != nil {
					t.Fatal(err)
				}
				later := time.Now().Add(time.Hour)
				if err := os.Chtimes(userAuth, later, later); err != nil {
					t.Fatal(err)
				}
			}, true},
		} {
			t.Run(how+"/"+tc.name, func(t *testing.T) {
				user, root := t.TempDir(), t.TempDir()
				userAuth := filepath.Join(user, "auth.json")
				cxWriteFile(t, userAuth, "{}")
				h, err := PrepareCodexSessionHome(root, t.TempDir(), user)
				if err != nil {
					t.Fatal(err)
				}
				tc.in(t, h, userAuth)
				end(t, root, h)
				_, err = os.Stat(userAuth)
				if tc.kept && err != nil {
					t.Errorf("the user's auth.json was removed: %v", err)
				}
				if !tc.kept && !os.IsNotExist(err) {
					t.Errorf("the user's auth.json is still there: %v", err)
				}
			})
		}
	}
}

func TestCodexHomeHookStateRekeysOnlyTheUsersTrustedHooks(t *testing.T) {
	user := t.TempDir()
	cxWriteFile(t, filepath.Join(user, "config.toml"), `model = "x"
[hooks.state]

[hooks.state."`+user+`/hooks.json:session_start:0:0"]
trusted_hash = "sha256:aaa"

[hooks.state."/elsewhere/hooks.json:stop:0:0"]
trusted_hash = "sha256:bbb"

[projects."/p"]
trust_level = "trusted"
`)
	got := CodexHomeHookState(user, "/sess")
	if len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	want := `"/sess/hooks.json:session_start:0:0"={trusted_hash="sha256:aaa"}`
	if got[0] != want {
		t.Errorf("got %s, want %s", got[0], want)
	}
	if CodexHomeHookState(t.TempDir(), "/sess") != nil {
		t.Error("a home with no config.toml carried hooks")
	}
}

func TestCodexInlineArgsWithMergesHookStateIntoOneOverride(t *testing.T) {
	state := []string{`"/s/hooks.json:stop:0:0"={trusted_hash="sha256:1"}`}
	args := CodexInlineArgsWith("", true, "", state)
	if len(args) != 2 || !strings.Contains(args[1], "/s/hooks.json:stop:0:0") {
		t.Errorf("args = %v", args)
	}
	if got := CodexInlineArgsWith("", false, "", nil); len(got) != 0 {
		t.Errorf("no state, no hooks: %v", got)
	}
}
