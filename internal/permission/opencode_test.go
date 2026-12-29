package permission

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func contentDoc(t *testing.T, env []string) map[string]any {
	t.Helper()
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], ConfigContentEnv+"="); ok {
			doc := map[string]any{}
			if err := json.Unmarshal([]byte(v), &doc); err != nil {
				t.Fatal(err)
			}
			return doc
		}
	}
	t.Fatalf("no %s in %q", ConfigContentEnv, env)
	return nil
}

// Every OpenCode level below all refuses the ways round it and turns project
// config off; all is left alone.
func TestFor_OpenCodeRestrictedLevels(t *testing.T) {
	for _, level := range []Level{None, Edits} {
		m, err := For(OpenCode, level)
		if err != nil {
			t.Fatal(err)
		}
		perm := contentDoc(t, m.Env)["permission"].(map[string]any)
		for key, want := range map[string]string{
			"bash": "ask", "webfetch": "ask", "automation*": "deny", "console_watch*": "deny",
			"opencode_worktree_create": "deny", "opencode_session_move": "deny", "machine*": "deny", "cd": "deny",
		} {
			if perm[key] != want {
				t.Errorf("%s: %s = %v, want %s", level, key, perm[key], want)
			}
		}
		for _, v := range []string{"OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_CONFIG_PROJECT_DISABLE=1"} {
			if !slices.Contains(m.Env, v) {
				t.Errorf("%s: no %s in %q", level, v, m.Env)
			}
		}
		edit, isMap := perm["edit"].(map[string]any)
		switch {
		case level == None && perm["edit"] != "ask":
			t.Errorf("none: edit = %v", perm["edit"])
		case level == Edits && (!isMap || edit["*"] != "allow" || edit["/*"] != "ask" || edit["*.opencode/*"] != "ask" || edit["*opencode.json*"] != "ask"):
			t.Errorf("edits: edit = %v", perm["edit"])
		}
	}
	m, err := For(OpenCode, All)
	if err != nil || len(m.Env) != 0 {
		t.Errorf("all passes no environment: %q, %v", m.Env, err)
	}
}

// The AGENTS.md files OpenCode no longer finds are named in instructions, root
// first, beside the caller's own.
func TestOpenCodeProjectOffEnv(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{root, sub} {
		if err := os.WriteFile(filepath.Join(d, "AGENTS.md"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env, err := OpenCodeProjectOffEnv([]string{ConfigContentEnv + `={"instructions":["mine.md"],"theme":"dark"}`}, sub)
	if err != nil {
		t.Fatal(err)
	}
	doc := contentDoc(t, env)
	want := []any{"mine.md", filepath.Join(root, "AGENTS.md"), filepath.Join(sub, "AGENTS.md")}
	if got := doc["instructions"].([]any); !slices.Equal(got, want) || doc["theme"] != "dark" {
		t.Errorf("instructions = %v, want %v", got, want)
	}

	// Outside a repository only the folder's own file counts.
	outer := t.TempDir()
	inner := filepath.Join(outer, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outer, "AGENTS.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := agentsFiles(inner); got != nil {
		t.Errorf("found %v above a folder in no repository", got)
	}
	if got := agentsFiles(outer); !slices.Equal(got, []string{filepath.Join(outer, "AGENTS.md")}) {
		t.Errorf("found %v", got)
	}
	// Nothing to name: the content is left alone.
	env, err = OpenCodeProjectOffEnv(nil, inner)
	if err != nil || len(env) != 2 {
		t.Errorf("env = %q, %v", env, err)
	}
	if _, err := OpenCodeProjectOffEnv([]string{ConfigContentEnv + "=nope"}, sub); err == nil {
		t.Error("content that is not JSON must be refused")
	}
}

// A granted workspace folder takes edits at edits, and nowhere else.
func TestOpenCodeGrantEdits(t *testing.T) {
	for _, level := range []Level{None, Edits} {
		m, err := For(OpenCode, level)
		if err != nil {
			t.Fatal(err)
		}
		add, err := OpenCodeGrantEdits(m.Env, []string{"/work/notes/"})
		if err != nil {
			t.Fatal(err)
		}
		perm := contentDoc(t, add)["permission"].(map[string]any)
		edit, _ := perm["edit"].(map[string]any)
		if got := edit["/work/notes/*"] == "allow"; got != (level == Edits) {
			t.Errorf("%s: edit = %v", level, perm["edit"])
		}
	}
	if add, err := OpenCodeGrantEdits(nil, nil); err != nil || add != nil {
		t.Errorf("no folders: %q, %v", add, err)
	}
}

// A grant approves no write to a file that configures OpenCode, however the
// folder is named or the path is cased.
func TestOpenCodeGrantKeepsConfigAsked(t *testing.T) {
	m, err := For(OpenCode, Edits)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	dirs := []string{"/work/notes", "/work/notes/sub", "/work/(x)", "/work/.opencode/inner", home}
	for _, c := range []struct {
		env  []string
		path string
		want string
	}{
		{nil, "/work/notes/a.md", "allow"},
		{nil, "/work/notes/sub/a.md", "allow"},
		{nil, "/work/(x)/a.md", "allow"},
		{nil, "/work/notes/.opencode/plugins/x.js", "ask"},
		{nil, "/work/notes/opencode.json", "ask"},
		{nil, "/work/notes/sub/opencode.jsonc", "ask"},
		{nil, "/work/notes/.OpenCode/plugins/x.js", "ask"},
		{nil, "/work/(x)/.opencode/plugins/x.js", "ask"},
		{nil, "/work/.opencode/inner/x.js", "ask"},
		{nil, ".opencode/plugins/x.js", "ask"},
		{nil, ".OpenCode/plugins/x.js", "ask"},
		{nil, "OpenCode.JSON", "ask"},
		{[]string{"HOME=" + home}, home + "/.config/opencode/plugins/x.js", "ask"},
		{[]string{"HOME=" + home}, home + "/.config/other/x", "allow"},
		{[]string{"HOME=" + home, "XDG_CONFIG_HOME=" + home + "/xdg"}, home + "/xdg/opencode/plugins/x.js", "ask"},
		{[]string{"OPENCODE_CONFIG_DIR=" + home + "/cfg"}, home + "/cfg/plugins/x.js", "ask"},
	} {
		add, err := OpenCodeGrantEdits(append(slices.Clone(m.Env), c.env...), dirs)
		if err != nil {
			t.Fatal(err)
		}
		edit := contentDoc(t, add)["permission"].(map[string]any)["edit"].(map[string]any)
		if got := lastMatch(edit, c.path); got != c.want {
			t.Errorf("%q with %v: %s, want %s", c.path, c.env, got, c.want)
		}
	}
}

// An agent worker's env drops XDG_CONFIG_HOME, and a config folder may be a
// symlink: a grant still asks about the folder the operator's sessions load.
func TestOpenCodeGrantKeepsOperatorConfigAsked(t *testing.T) {
	m, err := For(OpenCode, Edits)
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(root, "dotfiles")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "xdg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(root, "xdg", "opencode")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "xdg"))
	add, err := OpenCodeGrantEdits(m.Env, []string{root})
	if err != nil {
		t.Fatal(err)
	}
	edit := contentDoc(t, add)["permission"].(map[string]any)["edit"].(map[string]any)
	for _, path := range []string{root + "/xdg/opencode/plugins/x.js", real + "/plugins/x.js"} {
		if got := lastMatch(edit, path); got != "ask" {
			t.Errorf("%q: %s, want ask", path, got)
		}
	}
}

// lastMatch is OpenCode 2.5.1's verdict on an edit of path: rules in the order
// written (sorted), "*" and "?" crossing "/", case ignored, the last match wins.
func lastMatch(rules map[string]any, path string) string {
	verdict := ""
	for _, pattern := range slices.Sorted(maps.Keys(rules)) {
		expr := strings.NewReplacer(`\*`, ".*", `\?`, ".").Replace(regexp.QuoteMeta(pattern))
		if regexp.MustCompile("(?is)^" + expr + "$").MatchString(path) {
			verdict, _ = rules[pattern].(string)
		}
	}
	return verdict
}

// Each harness agent is given the session's refusals, and no allow.
func TestOpenCodeHoldAgents(t *testing.T) {
	cfg := t.TempDir()
	agents := filepath.Join(cfg, ".opencode", "agents")
	if err := os.MkdirAll(agents, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agents, "writer.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := For(OpenCode, Edits)
	if err != nil {
		t.Fatal(err)
	}
	add, err := OpenCodeHoldAgents(m.Env, cfg)
	if err != nil {
		t.Fatal(err)
	}
	doc := contentDoc(t, add)
	perm := doc["agent"].(map[string]any)["writer"].(map[string]any)["permission"].(map[string]any)
	edit := perm["edit"].(map[string]any)
	if perm["bash"] != "ask" || perm["webfetch"] != "ask" || perm["automation*"] != "deny" || edit["/*"] != "ask" {
		t.Errorf("refusals missing: %v", perm)
	}
	if _, ok := edit["*"]; ok {
		t.Errorf("an allow was repeated on the agent: %v", edit)
	}
	// An unrestricted session, a run with no harness and a harness with no
	// agents are left alone.
	for _, c := range []struct {
		env []string
		cfg string
	}{{[]string{ConfigContentEnv + `={"permission":{"bash":"ask"}}`}, cfg}, {m.Env, ""}, {m.Env, t.TempDir()}} {
		if add, err := OpenCodeHoldAgents(c.env, c.cfg); err != nil || add != nil {
			t.Errorf("%v: %q, %v", c, add, err)
		}
	}
}
