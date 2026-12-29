//go:build unix

package assembly

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// backend names a vendor ynh agent run drives, with the CLI the stand-in
// replaces on PATH.
type backend struct {
	name string
	cli  string
	// a2aOnly is set for a vendor that has no native subagents: it refuses a
	// native delegate, so its harness declares only an A2A one.
	a2aOnly bool
	// installed runs the harness as an installed, accepted one, interactively:
	// the one way a session is given ynh's inbox server and hooks.
	installed bool
}

// key names a scene in the expected-drift table.
func (b backend) key() string {
	if b.installed {
		return b.name + "/installed"
	}
	return b.name
}

var backends = []backend{
	{"claude", "claude", false, false},
	{"codex", "codex", false, false},
	{"cursor", "agent", true, false},
	{"opencode", "opencode", false, false},
	{"claude", "claude", false, true},
	{"codex", "codex", false, true},
}

const (
	rootToken = "root-secret-value"
	incToken  = "inc-secret-value"
)

// scene is one backend's fixtures and the three folders assembled from them.
type scene struct {
	b       backend
	base    string // everything lives under here
	harness string // the root harness folder
	home    string // YNH_HOME
	env     []string
	norm    *normaliser
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// repo makes a committed git repository holding one harness, and returns its
// folder and full commit SHA. A delegate or include must be pinned to a SHA
// for --trust to accept the harness that names it.
func repo(t *testing.T, dir string, manifest map[string]any, files map[string]string) (string, string) {
	t.Helper()
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, ".agents", "harness", "plugin.json"), string(data), 0o644)
	for p, c := range files {
		write(t, filepath.Join(dir, p), c, 0o644)
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "fixture")
	return dir, git(t, dir, "rev-parse", "HEAD")
}

// standIn is a vendor CLI that launches nothing: it answers --version with a
// supported one, and otherwise copies what an `ynh agent run` worker was
// given into capture, then exits. `ynh run` execs it and `ynh agent run`
// starts it, so neither reaches a model.
func standIn(t *testing.T, bin, name, tmp, capture string) {
	t.Helper()
	script := fmt.Sprintf(`#!/bin/sh
# ynh's Cursor trust question (-p with an empty prompt): the folder is trusted.
if [ "$#" = 2 ] && [ "$1" = -p ] && [ -z "$2" ]; then
  echo "Error: No prompt provided for print mode"; exit 1
fi
case "$*" in
  *--version*)
    for d in %[1]s/ynh-agent-*; do
      [ -d "$d" ] || continue
      rm -rf %[3]s/probe
      cp -R "$d" %[3]s/probe
    done
    echo "2.0.27"; exit 0 ;;
esac
env > %[3]s/env.txt
printf '%%s\n' "$@" > %[3]s/args.txt
for d in %[1]s/ynh-agent-*; do
  [ -d "$d" ] || continue
  rm -rf %[3]s/agent
  cp -R "$d" %[3]s/agent
done
exit 0
`, tmp, name, capture)
	write(t, filepath.Join(bin, name), script, 0o755)
}

func newScene(t *testing.T, b backend) *scene {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &scene{b: b, base: base, home: filepath.Join(base, "ynh-home"), norm: &normaliser{}}
	fx := filepath.Join(base, "fx")
	bin := filepath.Join(base, "bin")
	tmp := filepath.Join(base, "tmp")
	capture := filepath.Join(base, "capture")
	for _, d := range []string{s.home, bin, tmp, capture, filepath.Join(base, "home")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	standIn(t, bin, b.cli, tmp, capture)

	// An included harness that brings an env_passthrough name and an MCP server.
	inc, incSHA := repo(t, filepath.Join(fx, "inc"), map[string]any{
		"name": "inc", "version": "0.1.0", "description": "an included harness",
		"env_passthrough": []string{"INC_TOKEN"},
		"mcp_servers": map[string]any{
			"incsrv": map[string]any{"command": "echo", "args": []string{"inc"}, "env": map[string]string{"T": "${INC_TOKEN}"}},
		},
	}, map[string]string{"skills/inc-skill/SKILL.md": "---\nname: inc-skill\ndescription: from the include\n---\nbody\n"})

	delegates := []map[string]any{}
	if !b.a2aOnly {
		nd, ndSHA := repo(t, filepath.Join(fx, "native-delegate"), map[string]any{
			"name": "ndel", "version": "0.1.0", "description": "a native delegate",
			"env_passthrough": []string{"ROOT_TOKEN"},
			"mcp_servers": map[string]any{
				"dsrv": map[string]any{"command": "echo", "args": []string{"delegate"}, "env": map[string]string{"T": "${ROOT_TOKEN}"}},
			},
		}, map[string]string{"AGENTS.md": "# native delegate\n"})
		delegates = append(delegates, map[string]any{"git": nd, "ref": ndSHA, "transport": "native"})
	}
	ad, adSHA := repo(t, filepath.Join(fx, "a2a-delegate"), map[string]any{
		"name": "adel", "version": "0.1.0", "description": "an A2A delegate",
	}, map[string]string{"AGENTS.md": "# a2a delegate\n"})
	delegates = append(delegates, map[string]any{"git": ad, "ref": adSHA, "transport": "a2a"})

	s.harness = filepath.Join(fx, "root")
	manifest := map[string]any{
		"name": "root", "version": "0.1.0", "description": "the root harness",
		"default_vendor": b.name,
		"includes":       []map[string]any{{"git": inc, "ref": incSHA}},
		"delegates_to":   delegates,
		"hooks": map[string]any{
			"before_tool":      []map[string]any{{"command": "./scripts/guard.sh", "matcher": "Bash"}},
			"on_session_start": []map[string]any{{"command": "./scripts/start.sh"}},
		},
		"mcp_servers": map[string]any{
			"rootsrv": map[string]any{"command": "echo", "args": []string{"root"}, "env": map[string]string{"T": "${ROOT_TOKEN}"}},
		},
		"env_passthrough": []string{"ROOT_TOKEN"},
		// A folder the harness asks for, which the allow-list below grants
		// (the harness is run from a path, so it has no trust record to grant
		// it). OpenCode takes a grant as a rule in each agent file.
		"workspace": []string{"../shared"},
	}
	if err := os.MkdirAll(filepath.Join(fx, "shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	data, _ := json.MarshalIndent(manifest, "", "  ")
	write(t, filepath.Join(s.harness, ".agents", "harness", "plugin.json"), string(data), 0o644)
	write(t, filepath.Join(s.harness, "AGENTS.md"), "# Root instructions\n\nAlways say hello.\n", 0o644)
	write(t, filepath.Join(s.harness, "skills", "greet", "SKILL.md"), "---\nname: greet\ndescription: greets\n---\nSay hello.\n", 0o644)
	// An agent with a tool list: OpenCode turns it into a permissions block,
	// and a workspace grant is a rule in a block (an agent with none inherits
	// allow-all and is left alone, as the delegate's agent file is).
	write(t, filepath.Join(s.harness, "agents", "reviewer.md"), "---\nname: reviewer\ndescription: reviews\ntools: Read, Grep\n---\nReview.\n", 0o644)
	write(t, filepath.Join(s.harness, "rules", "style.md"), "# Style\n\nBe brief.\n", 0o644)
	write(t, filepath.Join(s.harness, "scripts", "guard.sh"), "#!/bin/sh\nexit 0\n", 0o755)
	write(t, filepath.Join(s.harness, "scripts", "start.sh"), "#!/bin/sh\necho started\n", 0o755)
	git(t, s.harness, "init", "-q", "-b", "main")
	git(t, s.harness, "add", "-A")
	git(t, s.harness, "commit", "-q", "-m", "fixture")

	// An allow-list, not the operator's environment: the three commands and
	// the stand-in get only what is named here, so nothing on the machine
	// running the test (CODEX_HOME, CLAUDE_CONFIG_DIR, XDG_CONFIG_HOME, a
	// vendor's own variables) can change the result. Every home a vendor or
	// ynh reads is a folder under the scene. PATH keeps the operator's, after
	// the stand-in, because the commands run git and the stand-in runs sh.
	home := filepath.Join(base, "home")
	s.env = []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"YNH_HOME=" + s.home,
		"TMPDIR=" + tmp,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"XDG_STATE_HOME=" + filepath.Join(base, "state"),
		"CODEX_HOME=" + filepath.Join(home, ".codex"),
		"CLAUDE_CONFIG_DIR=" + filepath.Join(home, ".claude"),
		"YNH_WORKSPACE_ROOTS=" + fx,
		"LANG=C",
		"ROOT_TOKEN=" + rootToken,
		"INC_TOKEN=" + incToken,
	}
	s.norm.add(filepath.Dir(ynhBin), "<BIN>")
	s.norm.add(fx, "<FIXTURES>")
	s.norm.add(s.home, "<YNH_HOME>")
	s.norm.add(filepath.Join(base, "home"), "<HOME>")
	s.norm.add(base, "<BASE>")
	return s
}

func (s *scene) capture() string { return filepath.Join(s.base, "capture") }

// assembleRun runs `ynh run` on the harness and reads the snapshot it sealed.
func (s *scene) assembleRun(t *testing.T) (tree, string) {
	t.Helper()
	project := filepath.Join(s.base, "project")
	write(t, filepath.Join(project, "AGENTS.md"), "# Project\n\nPROJECT-INSTRUCTIONS\n", 0o644)
	target, trust := s.harness, []string{"--trust"}
	mode := []string{"--", "hi"}
	if s.b.installed {
		for _, args := range [][]string{{"install", s.harness}, {"trust", "accept", "local/root"}} {
			if out, err := runCmd(project, s.env, ynhBin, args...); err != nil {
				t.Fatalf("ynh %s: %v\n%s", strings.Join(args, " "), err, out)
			}
		}
		target, trust, mode = "local/root", nil, []string{"--interactive"}
	}
	// A vendor that reads its harness through symlinks in the project (Codex)
	// asks once for consent and records it; --install is that consent. Its
	// own run then goes ahead without a prompt.
	if out, err := runCmd(project, s.env, ynhBin, append([]string{"run", target, "-v", s.b.name, "--install"}, trust...)...); err != nil {
		t.Fatalf("ynh run --install: %v\n%s", err, out)
	}
	// A record in the environment is what makes this a delegate session, which
	// is the one thing that gives a session ynh's ask_parent server.
	env := append(append([]string{}, s.env...), "YNH_DELEGATION_RECORD="+filepath.Join(s.base, "no-such-record.json"))
	args := append([]string{"run", target, "-v", s.b.name}, trust...)
	args = append(append(args, "--instructions", "RUNTIME-INSTRUCTIONS"), mode...)
	out, err := runCmd(project, env, ynhBin, args...)
	if err != nil {
		t.Fatalf("ynh run: %v\n%s", err, out)
	}
	pattern := "_inline-*"
	if s.b.installed {
		pattern = "local--root"
	}
	links, _ := filepath.Glob(filepath.Join(s.home, "run", pattern))
	if len(links) != 1 {
		t.Fatalf("want one run link, got %v\n%s", links, out)
	}
	snap, err := filepath.EvalSymlinks(links[0])
	if err != nil {
		t.Fatal(err)
	}
	n := *s.norm
	n.add(snap, "<ASSEMBLED>")
	n.add(links[0], "<ASSEMBLED>")
	n.add(filepath.Join(s.home, "run"), "<RUN>")
	return readTree(t, snap, &n), out
}

// assembleAgent runs `ynh agent run` and reads the folder its worker was given.
func (s *scene) assembleAgent(t *testing.T) (tree, string) {
	t.Helper()
	tr, out, err := s.assembleAgentFolder(t)
	if err != nil {
		t.Fatal(err)
	}
	return tr, out
}

// assembleAgentFolder is assembleAgent that returns, rather than fails on, a
// worker that was never started. It also returns what agent run printed
// (stdout and stderr), which says why a workspace folder was not granted.
func (s *scene) assembleAgentFolder(t *testing.T) (tree, string, error) {
	t.Helper()
	wt := filepath.Join(s.base, "worktree")
	write(t, filepath.Join(wt, "AGENTS.md"), "# Project\n\nPROJECT-INSTRUCTIONS\n", 0o644)
	target, trust := s.harness, []string{"--trust"}
	if s.b.installed {
		target, trust = "local/root", nil
	}
	args := []string{"agent", "run", "--harness", target, "--backend", s.b.name, "--task", "hi", "--worktree", wt, "--emit-jsonl", s.trajectory()}
	// agent run refuses --instructions on cursor (validateInstructions), so a
	// cursor run is given none and the table's nil entry means "never carried".
	if s.b.name != "cursor" {
		args = append(args, "--instructions", "RUNTIME-INSTRUCTIONS")
	}
	out, _ := runCmd(wt, s.env, ynhBin, append(args, trust...)...)
	dir := filepath.Join(s.capture(), "agent")
	if _, err := os.Stat(dir); err != nil {
		return nil, out, fmt.Errorf("the stand-in worker was never started: %w\n%s", err, out)
	}
	n := *s.norm
	n.add(filepath.Join(s.base, "tmp"), "<TMP>")
	return readTree(t, dir, &n), out, nil
}

// trajectory is where agent run writes the run's trajectory.
func (s *scene) trajectory() string { return filepath.Join(s.base, "trajectory.jsonl") }

// workerEnvEvent reads the data of the trajectory's worker_env event: the
// names the run recorded as passed, declared and missing.
func workerEnvEvent(t *testing.T, path string) (passed, declared, missing []string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("agent run left no trajectory: %v", err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		var e struct {
			Type string `json:"type"`
			Data struct {
				Passed   []string `json:"passed"`
				Declared []string `json:"declared"`
				Missing  []string `json:"missing"`
			} `json:"data"`
		}
		if line == "" || json.Unmarshal([]byte(line), &e) != nil || e.Type != "worker_env" {
			continue
		}
		return e.Data.Passed, e.Data.Declared, e.Data.Missing
	}
	t.Fatalf("the trajectory has no worker_env event:\n%.600s", raw)
	return
}

// assemblePreview runs `ynd preview` and reads its output folder.
func (s *scene) assemblePreview(t *testing.T) (tree, string) {
	t.Helper()
	outDir := filepath.Join(s.base, "preview")
	out, err := runCmd(s.base, s.env, yndBin, "preview", s.harness, "-v", s.b.name, "-o", outDir)
	if err != nil {
		t.Fatalf("ynd preview: %v\n%s", err, out)
	}
	n := *s.norm
	n.add(outDir, "<ASSEMBLED>")
	return readTree(t, outDir, &n), out
}

// takeArgs returns what the stand-in CLI was last given, and forgets it.
func (s *scene) takeArgs(t *testing.T) string {
	t.Helper()
	path := filepath.Join(s.capture(), "args.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the stand-in CLI was never started: %v", err)
	}
	_ = os.Remove(path)
	return string(data)
}

// assembled is what the three commands built from one scene.
type assembled struct {
	run, agent, preview tree
	// probe is the agent's folder when its worker's CLI was first asked its
	// version, before anything the worker's Start writes into it.
	probe tree
	// workerEnv is the environment the agent's worker was started with.
	workerEnv map[string]string
	// runArgs and agentArgs are what each launch handed the vendor CLI.
	runArgs, agentArgs string
	// runOut and agentOut are what ynh run and ynh agent run printed, stdout
	// and stderr together: the workspace lines that say why a folder was or
	// was not granted.
	runOut, agentOut string
	// The worker_env event of agent run's trajectory.
	envPassed, envDeclared, envMissing []string
}

func assembleAll(t *testing.T, b backend) assembled {
	t.Helper()
	s := newScene(t, b)
	var a assembled
	a.run, a.runOut = s.assembleRun(t)
	a.runArgs = s.takeArgs(t)
	a.agent, a.agentOut = s.assembleAgent(t)
	a.agentArgs = s.takeArgs(t)
	a.preview, _ = s.assemblePreview(t)
	n := *s.norm
	n.add(filepath.Join(s.base, "tmp"), "<TMP>")
	// Only a backend whose Start asks its CLI for a version leaves a probe.
	if _, err := os.Stat(filepath.Join(s.capture(), "probe")); err == nil {
		a.probe = readTree(t, filepath.Join(s.capture(), "probe"), &n)
	}
	a.workerEnv = map[string]string{}
	raw, err := os.ReadFile(filepath.Join(s.capture(), "env.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			a.workerEnv[k] = v
		}
	}
	a.envPassed, a.envDeclared, a.envMissing = workerEnvEvent(t, s.trajectory())
	return a
}
