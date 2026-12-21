package vendor

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// The session home reaches only the Codex process it is for: ynh's own
// environment, which a delegate launched from the session copies, keeps the
// user's CODEX_HOME.
func TestCodexSessionEnvIsForTheChildOnly(t *testing.T) {
	t.Setenv("CODEX_HOME", "/user/codex")
	t.Setenv(UserCodexHomeEnv, "")
	c := &Codex{SessionHome: "/session/home", UserHome: "/user/codex"}
	env := c.sessionEnv()
	cmd := codexCommand("codex", t.TempDir(), "", env, nil)
	got := strings.Join(cmd.Env, "\n")
	if !strings.Contains(got, "\nCODEX_HOME=/session/home") && !strings.HasSuffix(got, "CODEX_HOME=/session/home") {
		t.Errorf("child env lacks the session home")
	}
	if !strings.Contains(got, UserCodexHomeEnv+"=/user/codex") {
		t.Errorf("child env lacks the user's real home")
	}
	if os.Getenv("CODEX_HOME") != "/user/codex" {
		t.Errorf("ynh's own CODEX_HOME changed: %q", os.Getenv("CODEX_HOME"))
	}
	if (&Codex{}).sessionEnv() != nil {
		t.Errorf("no session home must add nothing")
	}
}

// A nested ynh run inside a Codex session resolves the user's real home,
// never the session home its CODEX_HOME names.
func TestCodexUserHomeInsideASessionHome(t *testing.T) {
	t.Setenv("CODEX_HOME", "/session/home")
	t.Setenv(UserCodexHomeEnv, "/user/codex")
	got, err := CodexUserHome()
	if err != nil || got != "/user/codex" {
		t.Errorf("CodexUserHome = %q, %v; want /user/codex", got, err)
	}
	if p := codexUserConfigPath(); p != "/user/codex/config.toml" {
		t.Errorf("codexUserConfigPath = %q", p)
	}
}

// A nested run with no session home of its own (a harness with no skills) does
// not run on its parent's.
func TestCodexWithoutASessionHomeInsideOne(t *testing.T) {
	t.Setenv("CODEX_HOME", "/session/home")
	t.Setenv(UserCodexHomeEnv, "/user/codex")
	cmd := codexCommand("codex", t.TempDir(), "", (&Codex{}).sessionEnv(), nil)
	// The last entry for a variable is the one the child gets.
	if got := cmd.Environ(); !slices.Contains(got, "CODEX_HOME=/user/codex") || slices.Contains(got, "CODEX_HOME=/session/home") {
		t.Errorf("child env does not run on the user's home")
	}
}
