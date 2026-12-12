package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/namespace"
	"github.com/eyelock/ynh/internal/permission"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/runsnap"
)

// isolateRun points every ynh location at a temp dir and clears the env
// fallbacks cmdRun reads.
func isolateRun(t *testing.T) {
	t.Helper()
	// A test run inside a ynh session inherits that session's YNH_* variables
	// (delegation handle and record, auto-approve cap and source, ...), which
	// change what cmdRun does. Unset every one; t.Setenv restores them after.
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, "YNH_") {
			t.Setenv(k, "")
			_ = os.Unsetenv(k)
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("YNH_HOME", filepath.Join(home, ".ynh"))
	t.Setenv("YNH_FOCUS", "")
	t.Setenv("YNH_PROFILE", "")
	t.Setenv("YNH_VENDOR", "")
	t.Setenv("YNH_HARNESS_FILE", "")
	// The loop above clears an inherited stop file. This registers a restore for
	// the variable even when none was set, so the os.Setenv cmdRun makes for its
	// own stop file does not leak into later tests (ynw-nfctw).
	t.Setenv(permission.StopEnv, "")
}

// writeSkillHarness drops a current-format harness with one skill at dir.
func writeSkillHarness(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".agents/harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills", "hello"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + name + `","version":"0.1.0","default_vendor":"cursor"}`
	if err := os.WriteFile(filepath.Join(dir, ".agents/harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	skill := "---\nname: hello\ndescription: A trivial skill.\n---\n\n# hello\n"
	if err := os.WriteFile(filepath.Join(dir, "skills", "hello", "SKILL.md"), []byte(skill), 0o644); err != nil {
		t.Fatal(err)
	}
}

// `ynh run <path>` runs a local harness directory without installing it
// (#448), whichever path spelling is used.
func TestCmdRun_LocalPath(t *testing.T) {
	tests := []struct {
		name string
		ref  func(harnessDir, base string) string
	}{
		{"absolute", func(h, _ string) string { return h }},
		{"dot-slash", func(_, b string) string { return "./" + b }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateRun(t)
			work := t.TempDir()
			harnessDir := filepath.Join(work, "my-dev")
			writeSkillHarness(t, harnessDir, "my-dev")
			t.Chdir(work)

			if err := cmdRun([]string{tt.ref(harnessDir, "my-dev"), "-v", "cursor", "--install"}); err != nil {
				t.Fatalf("ynh run %s: %v", tt.ref(harnessDir, "my-dev"), err)
			}
			if _, err := os.Stat(filepath.Join(work, ".cursor", "skills", "hello", "SKILL.md")); err != nil {
				t.Errorf("the harness's skill was not reachable from the project: %v", err)
			}
			// A local directory has no canonical id: it is assembled like an
			// inline harness, and nothing is installed.
			entries, err := os.ReadDir(filepath.Join(os.Getenv("YNH_HOME"), "run"))
			if err != nil {
				t.Fatal(err)
			}
			// The snapshot store sits beside the stable link and is not a harness.
			var dirs []os.DirEntry
			for _, e := range entries {
				if !runsnap.IsSnapshotsDir(e.Name()) {
					dirs = append(dirs, e)
				}
			}
			entries = dirs
			if len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "_inline-") {
				t.Errorf("run dirs = %v, want one _inline-*", entries)
			}
			if _, err := os.Stat(filepath.Join(os.Getenv("YNH_HOME"), "harnesses")); err == nil {
				if hs, _ := os.ReadDir(filepath.Join(os.Getenv("YNH_HOME"), "harnesses")); len(hs) > 0 {
					t.Errorf("running a path installed something: %v", hs)
				}
			}
		})
	}
}

// A path is refused for the same reasons every other path-taking command
// refuses it, and the id hint is not offered for something that was a path.
func TestCmdRun_LocalPathRefusals(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, dir string)
		want  string
	}{
		{
			name: "legacy .harness.json",
			setup: func(t *testing.T, dir string) {
				if err := os.WriteFile(filepath.Join(dir, plugin.HarnessFile), []byte(`{"name":"old","version":"0.1.0"}`), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			want: "uses the legacy .harness.json manifest, which ynh no longer reads; convert it with: ynd migrate ",
		},
		{
			name:  "no manifest",
			setup: func(*testing.T, string) {},
			want:  "no harness at",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateRun(t)
			dir := t.TempDir()
			tt.setup(t, dir)
			err := cmdRun([]string{dir, "-v", "cursor", "--install"})
			if err == nil {
				t.Fatal("expected a refusal")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err, tt.want)
			}
			if strings.Contains(err.Error(), "not a valid harness id") {
				t.Errorf("a path got the canonical-id message: %v", err)
			}
			if _, statErr := os.Stat(filepath.Join(dir, ".agents")); statErr == nil {
				t.Error("refusal wrote a manifest into the tree")
			}
		})
	}
}

// --harness-file at a legacy .harness.json is refused, naming ynd migrate
// (#449), and nothing is assembled.
func TestCmdRun_HarnessFileLegacyRefused(t *testing.T) {
	isolateRun(t)
	dir := t.TempDir()
	path := filepath.Join(dir, plugin.HarnessFile)
	if err := os.WriteFile(path, []byte(`{"name":"old","version":"0.1.0","default_vendor":"cursor"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	err := cmdRun([]string{"--harness-file", path, "-v", "cursor", "--install"})
	if err == nil {
		t.Fatal("expected --harness-file at a legacy .harness.json to be refused")
	}
	want := "uses the legacy .harness.json manifest, which ynh no longer reads; convert it with: ynd migrate " + dir
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not contain %q", err, want)
	}
	if _, statErr := os.Stat(filepath.Join(os.Getenv("YNH_HOME"), "run")); statErr == nil {
		if entries, _ := os.ReadDir(filepath.Join(os.Getenv("YNH_HOME"), "run")); len(entries) > 0 {
			t.Errorf("refused run still assembled: %v", entries)
		}
	}
}

// Each command's rejection hint offers only the forms that command accepts
// (#448): run and info both take a path (#887).
func TestBadRefHint_PerCommand(t *testing.T) {
	tests := []struct {
		name     string
		call     func() error
		wantPath bool
	}{
		{"run", func() error { return cmdRun([]string{"my-dev", "-v", "cursor", "--install"}) }, true},
		{"info", func() error { return cmdInfoTo([]string{"my-dev"}, io.Discard, io.Discard) }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateRun(t)
			err := tt.call()
			if err == nil {
				t.Fatal("expected a bare name to be rejected")
			}
			msg := err.Error()
			if !strings.Contains(msg, "not a valid harness id") {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := strings.Contains(msg, "./<path>"); got != tt.wantPath {
				t.Errorf("hint offers ./<path> = %v, want %v: %s", got, tt.wantPath, msg)
			}
		})
	}
}

// --harness-file keeps taking a current-format manifest, under any name, and
// the harness's own artifacts come from the tree the manifest belongs to.
func TestCmdRun_HarnessFileCurrentFormat(t *testing.T) {
	tests := []struct {
		name string
		file func(t *testing.T, harnessDir string) string
	}{
		{"plugin.json in its manifest dir", func(_ *testing.T, h string) string {
			return filepath.Join(h, ".agents/harness", "plugin.json")
		}},
		{"single file at the root", func(t *testing.T, h string) string {
			path := filepath.Join(h, "ephemeral.json")
			if err := os.WriteFile(path, []byte(`{"name":"eph","default_vendor":"cursor"}`), 0o644); err != nil {
				t.Fatal(err)
			}
			return path
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateRun(t)
			harnessDir := filepath.Join(t.TempDir(), "my-dev")
			writeSkillHarness(t, harnessDir, "my-dev")
			project := t.TempDir()
			t.Chdir(project)

			if err := cmdRun([]string{"--harness-file", tt.file(t, harnessDir), "-v", "cursor", "--install"}); err != nil {
				t.Fatalf("ynh run --harness-file: %v", err)
			}
			if _, err := os.Stat(filepath.Join(project, ".cursor", "skills", "hello", "SKILL.md")); err != nil {
				t.Errorf("the harness's skill was not reachable from the project: %v", err)
			}
		})
	}
}

// Without a terminal, `ynh run -v codex` (a harness with skills, which stays in its snapshot) refuses to install symlinks: it
// returns the consent error, links nothing and records nothing.
func TestCmdRun_NoTerminalRefusesSymlinkInstall(t *testing.T) {
	isolateRun(t)
	work := t.TempDir()
	harnessDir := filepath.Join(work, "my-dev")
	writeSkillHarness(t, harnessDir, "my-dev")
	t.Chdir(work)
	t.Setenv("CODEX_HOME", t.TempDir())

	orig := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	defer func() { stdinIsTerminal = orig }()

	err := cmdRun([]string{harnessDir, "-v", "codex"})
	if err == nil || !strings.Contains(err.Error(), "no terminal") || !strings.Contains(err.Error(), "--install") {
		t.Fatalf("err = %v, want the consent refusal naming --install", err)
	}
	if _, statErr := os.Lstat(filepath.Join(work, ".codex")); !os.IsNotExist(statErr) {
		t.Errorf("a .codex/ was created despite the refusal: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(os.Getenv("YNH_HOME"), "symlinks.json")); !os.IsNotExist(statErr) {
		t.Errorf("symlinks.json was written despite the refusal: %v", statErr)
	}
}

// The Fix line of the consent refusal is a command that works when pasted
// (ynh #851): the harness reference it prints is one `ynh run` accepts, never
// a bare name, and running that argument form with --install succeeds.
func TestCmdRun_ConsentFixLineRunsAsPrinted(t *testing.T) {
	isolateRun(t)
	work := t.TempDir()
	harnessDir := filepath.Join(work, "my-dev")
	writeSkillHarness(t, harnessDir, "my-dev")
	t.Chdir(work)
	t.Setenv("CODEX_HOME", t.TempDir())

	orig := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	defer func() { stdinIsTerminal = orig }()

	err := cmdRun([]string{harnessDir, "-v", "codex"})
	if err == nil {
		t.Fatal("want the consent refusal")
	}
	m := regexp.MustCompile("`ynh run (\\S+) -v codex --install`").FindStringSubmatch(err.Error())
	if m == nil {
		t.Fatalf("no printed command in %q", err)
	}
	ref := m[1]
	if namespace.Classify(ref) == namespace.RefInvalid {
		t.Fatalf("printed ref %q is neither an id nor a path, so ynh run refuses it", ref)
	}
	if ref == "my-dev" {
		t.Fatalf("printed ref is the bare harness name %q", ref)
	}
	if err := cmdRun([]string{ref, "-v", "codex", "--install"}); err != nil {
		t.Fatalf("the printed command does not work: %v", err)
	}
}

// Each run seals its assembled tree as a snapshot behind the stable
// <run>/<name> link: an unchanged rebuild reuses the snapshot, changed inputs
// make a new one, and the earlier snapshot, its session over, is deleted by
// that next run (ynh #765).
func TestCmdRun_SnapshotsReusedAndPruned(t *testing.T) {
	isolateRun(t)
	work := t.TempDir()
	harnessDir := filepath.Join(work, "my-dev")
	writeSkillHarness(t, harnessDir, "my-dev")
	t.Chdir(work)

	snaps := func() []string {
		var out []string
		root := filepath.Join(os.Getenv("YNH_HOME"), "run", runsnap.SnapshotsDirName)
		names, _ := os.ReadDir(root)
		for _, n := range names {
			hs, _ := os.ReadDir(filepath.Join(root, n.Name()))
			for _, h := range hs {
				out = append(out, filepath.Join(root, n.Name(), h.Name()))
			}
		}
		return out
	}
	run := func() {
		t.Helper()
		if err := cmdRun([]string{harnessDir, "-v", "cursor", "--install"}); err != nil {
			t.Fatal(err)
		}
	}

	run()
	first := snaps()
	if len(first) != 1 {
		t.Fatalf("snapshots after first run = %v", first)
	}
	run()
	if got := snaps(); len(got) != 1 || got[0] != first[0] {
		t.Fatalf("unchanged rebuild made a new snapshot: %v, want %v", got, first)
	}

	skill := filepath.Join(harnessDir, "skills", "hello", "SKILL.md")
	if err := os.WriteFile(skill, []byte("---\nname: hello\ndescription: Changed.\n---\n\n# hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run()
	if got := snaps(); len(got) != 1 || got[0] == first[0] {
		t.Fatalf("changed input should replace the finished session's snapshot: %v (was %v)", got, first)
	}
}

// Cursor and Codex project symlinks are planted through the stable link
// <run>/<name>, not at the snapshot's real path: a link at a snapshot
// path would show that snapshot for good, and the snapshot is deleted once no
// session holds it. After an input changes, the next run shows the new content through
// the project's own link (ynh #765).
func TestCmdRun_ProjectSymlinksFollowTheStableLink(t *testing.T) {
	isolateRun(t)
	work := t.TempDir()
	harnessDir := filepath.Join(work, "my-dev")
	writeSkillHarness(t, harnessDir, "my-dev")
	project := filepath.Join(work, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)

	run := func() {
		t.Helper()
		if err := cmdRun([]string{harnessDir, "-v", "cursor", "--install"}); err != nil {
			t.Fatal(err)
		}
	}
	run()

	projLink := filepath.Join(project, ".cursor", "skills", "hello")
	target, err := os.Readlink(projLink)
	if err != nil {
		t.Fatal(err)
	}
	runRoot := filepath.Join(os.Getenv("YNH_HOME"), "run")
	if strings.Contains(target, runsnap.SnapshotsDirName) {
		t.Fatalf("project link points at a snapshot path: %s", target)
	}
	if !strings.HasPrefix(target, runRoot+string(filepath.Separator)) {
		t.Fatalf("project link %s is not under the run dir %s", target, runRoot)
	}

	skill := filepath.Join(harnessDir, "skills", "hello", "SKILL.md")
	if err := os.WriteFile(skill, []byte("---\nname: hello\ndescription: Changed.\n---\n\n# hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run()
	got, err := os.ReadFile(filepath.Join(projLink, "SKILL.md"))
	if err != nil || !strings.Contains(string(got), "Changed.") {
		t.Fatalf("the project link did not follow the newer snapshot: %q %v", got, err)
	}
}

// An OpenCode workspace grant is a rule in the agent files, so it is part of
// the snapshot's hash: a later run that was not granted the folder
// (--no-workspace, or the grant withdrawn) gets a snapshot without the rule,
// and the first run's snapshot keeps its own.
func TestCmdRun_OpenCodeWorkspaceGrantDoesNotOutliveItsRun(t *testing.T) {
	isolateRun(t)
	work := t.TempDir()
	harnessDir := filepath.Join(work, "oc")
	if err := os.MkdirAll(filepath.Join(harnessDir, ".agents/harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(harnessDir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"oc","version":"0.1.0","default_vendor":"opencode","workspace":["../shared"]}`
	if err := os.WriteFile(filepath.Join(harnessDir, ".agents/harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	agent := "---\ndescription: d\npermissions:\n  - action: \"*\"\n    resource: \"*\"\n    effect: deny\n---\nbody\n"
	if err := os.WriteFile(filepath.Join(harnessDir, "agents", "a.md"), []byte(agent), 0o644); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(work, "shared")
	project := filepath.Join(work, "project")
	for _, d := range []string{shared, project} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(project)
	// A run from a path has no trust record, so the operator's allow-list
	// grants the folder.
	t.Setenv("YNH_WORKSPACE_ROOTS", work)

	var launchedDirs []string
	stubLaunch(t, func(runDir string, _ runArgs) error {
		launchedDirs = append(launchedDirs, runDir)
		// Every run is a live session, so no snapshot is pruned under the
		// checks below.
		t.Cleanup(holdSnapshot(t, runDir))
		return nil
	})
	agentIn := func(runDir string) string {
		b, err := os.ReadFile(filepath.Join(runDir, ".opencode", "agents", "a.md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	run := func(args ...string) string {
		t.Helper()
		before := len(launchedDirs)
		if err := cmdRun(append([]string{harnessDir, "-v", "opencode"}, args...)); err != nil {
			t.Fatal(err)
		}
		if len(launchedDirs) != before+1 {
			t.Fatalf("launch ran %d times", len(launchedDirs)-before)
		}
		return launchedDirs[len(launchedDirs)-1]
	}

	granted := run()
	if !strings.Contains(agentIn(granted), "external_directory") {
		t.Fatalf("the first run was not granted the folder:\n%s", agentIn(granted))
	}
	// Same inputs: the granted snapshot is reused.
	if again := run(); again != granted {
		t.Errorf("an identical run made a new snapshot: %s vs %s", again, granted)
	}
	// --no-workspace: no snapshot with the rule.
	denied := run("--no-workspace")
	if denied == granted || strings.Contains(agentIn(denied), "external_directory") {
		t.Fatalf("--no-workspace reused or carried the grant (%s):\n%s", denied, agentIn(denied))
	}
	// The grant withdrawn (nothing allows the folder): same.
	t.Setenv("YNH_WORKSPACE_ROOTS", filepath.Join(work, "nowhere"))
	withdrawn := run()
	if strings.Contains(agentIn(withdrawn), "external_directory") {
		t.Fatalf("a withdrawn grant survived into a reused snapshot:\n%s", agentIn(withdrawn))
	}
	// The first snapshot is untouched.
	if !strings.Contains(agentIn(granted), "external_directory") {
		t.Errorf("the granted snapshot lost its rule")
	}
}

// A snapshot's name is the hash of its tree: after a launch that writes
// nothing into it, hashing it again gives its name (ynh #1116), so Seal's
// re-check never mistakes a clean snapshot for a written-into one. Each vendor
// has its own launch path, so each is run through the launch stub.
func TestCmdRun_SnapshotTreeHashEqualsItsName(t *testing.T) {
	for _, vendorName := range []string{"claude", "codex", "opencode", "cursor", "copilot"} {
		t.Run(vendorName, func(t *testing.T) {
			isolateRun(t)
			work := t.TempDir()
			harnessDir := filepath.Join(work, "my-dev")
			writeSkillHarness(t, harnessDir, "my-dev")
			t.Chdir(work)

			var stderr strings.Builder
			old := runsnap.Stderr
			runsnap.Stderr = &stderr
			t.Cleanup(func() { runsnap.Stderr = old })

			// A vendor that plants project symlinks asks first; --install
			// gives that consent and returns before any launch.
			if vendorName == "cursor" || vendorName == "codex" {
				if err := cmdRun([]string{harnessDir, "-v", vendorName, "--install"}); err != nil {
					t.Fatalf("--install: %v", err)
				}
			}

			launches := 0
			stubLaunch(t, func(string, runArgs) error { launches++; return nil })
			for i := 0; i < 2; i++ {
				if err := cmdRun([]string{harnessDir, "-v", vendorName}); err != nil {
					t.Fatal(err)
				}
			}
			if launches != 2 {
				t.Fatalf("launch ran %d times, want 2", launches)
			}
			root := filepath.Join(os.Getenv("YNH_HOME"), "run", runsnap.SnapshotsDirName)
			names, _ := os.ReadDir(root)
			checked := 0
			for _, n := range names {
				hs, _ := os.ReadDir(filepath.Join(root, n.Name()))
				for _, h := range hs {
					got, err := runsnap.HashTree(filepath.Join(root, n.Name(), h.Name()))
					if err != nil {
						t.Fatal(err)
					}
					if got != h.Name() {
						t.Errorf("snapshot %s hashes to %s", h.Name(), got)
					}
					checked++
				}
			}
			if checked == 0 {
				t.Fatal("no snapshot found")
			}
			if strings.Contains(stderr.String(), "had been written into") {
				t.Fatalf("a clean snapshot was reported discarded: %q", stderr.String())
			}
		})
	}
}
