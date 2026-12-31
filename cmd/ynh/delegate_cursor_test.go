package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/namespace"
)

// cursorDelegateSetup installs harnesses named names, puts a stand-in "agent"
// on PATH and starts in a project folder. It returns the stand-in's argument
// file and the folder.
func cursorDelegateSetup(t *testing.T, names ...string) (argvFile, project string) {
	t.Helper()
	isolateRun(t)
	argvFile = stubCursorAgent(t)
	for _, name := range names {
		dir := filepath.Join(t.TempDir(), name)
		writePluginHarness(t, dir)
		manifest := filepath.Join(dir, ".agents", "harness", "plugin.json")
		data, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, manifest, strings.Replace(string(data), `"name":"plug"`, `"name":"`+name+`"`, 1))
		writeTestFile(t, filepath.Join(dir, "AGENTS.md"), "INSTRUCTIONS-OF-"+name+"\n")
		if err := cmdInstall([]string{dir, "--trust"}); err != nil {
			t.Fatal(err)
		}
	}
	project = t.TempDir()
	t.Chdir(project)
	return argvFile, project
}

// runAsDelegate runs the installed harness name as the delegate session of a
// delegation record, as delegate-run does.
func runAsDelegate(t *testing.T, name, folder string) error {
	t.Helper()
	rec, err := json.Marshal(map[string]string{"handle": "dlg-1", "parent": "local/parent", "delegate": "local/" + name, "folder": folder})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "dlg-1.json")
	writeTestFile(t, path, string(rec))
	t.Setenv(delegationRecordEnv, path)
	t.Setenv(delegationHandleEnv, "dlg-1")
	return cmdRun([]string{"local/" + name, "-v", "cursor", "--", "task"})
}

// A Cursor delegate runs in its parent's folder with its own harness as a
// plugin, is never passed --trust or --approve-mcps, and leaves no launch for
// a person's --resume to find (ynh #1295).
func TestCursorDelegateRunsInItsParentsFolderWithItsHarness(t *testing.T) {
	out, project := cursorDelegateSetup(t, "one", "two")
	asked := stubCursorTrust(t, nil)

	for name, other := range map[string]string{"one": "two", "two": "one"} {
		if err := runAsDelegate(t, name, project); err != nil {
			t.Fatal(err)
		}
		argv := stubArgv(t, out)
		for _, a := range argv {
			if a == "--trust" || a == "--approve-mcps" {
				t.Errorf("%s was passed: %q", a, argv)
			}
		}
		if !slices.Contains(argv, "--force") || !slices.Contains(argv, "-p") {
			t.Errorf("not a one-shot run that can act: %q", argv)
		}
		i := slices.Index(argv, "--plugin-dir")
		if i < 0 || i+1 >= len(argv) {
			t.Fatalf("no --plugin-dir in %q", argv)
		}
		context, err := os.ReadFile(filepath.Join(argv[i+1], "hooks", "ynh-session-context.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(context), "INSTRUCTIONS-OF-"+name) || strings.Contains(string(context), "INSTRUCTIONS-OF-"+other) {
			t.Errorf("delegate %s got %s", name, context)
		}
		log := filepath.Join(config.CacheDir(), "cursor-launches", namespace.IDToFSName("local/"+name)+".json")
		if _, err := os.Stat(log); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a delegate's launch was noted for --resume: %v", err)
		}
	}
	if len(*asked) == 0 {
		t.Error("Cursor was not asked whether it trusts the folder")
	}
	for _, folder := range *asked {
		if !sameFolder(t, folder, project) {
			t.Errorf("asked about %s, not the parent's folder %s", folder, project)
		}
	}
	if entries, _ := os.ReadDir(project); len(entries) != 0 {
		t.Errorf("the runs wrote into the project: %v", entries)
	}
}

// In a folder Cursor does not trust the delegate is refused before cursor-agent
// gets the task.
func TestCursorDelegateInAnUntrustedFolderNeverStartsCursor(t *testing.T) {
	out, project := cursorDelegateSetup(t, "one")
	stubCursorTrust(t, errors.New("not starting Cursor: untrusted "+project))

	err := runAsDelegate(t, "one", project)
	if err == nil || !strings.Contains(err.Error(), project) {
		t.Fatalf("want a refusal naming the folder, got %v", err)
	}
	if _, serr := os.Stat(out); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("cursor-agent was started: %v", serr)
	}
}

// trust show keeps the `refusal` field declared, and never writes it, only
// until CapabilitiesVersion next moves: remove it then, from the struct and
// from docs/schema/cli/trust-show.schema.json.
func TestTrustShowRefusalGoesAtTheNextCapabilityBump(t *testing.T) {
	if config.CapabilitiesVersion != "0.15.0" {
		t.Errorf("CapabilitiesVersion is %s: remove a2aDelegateReport.Refusal and its schema property in this bump", config.CapabilitiesVersion)
	}
}

func sameFolder(t *testing.T, a, b string) bool {
	t.Helper()
	ai, aerr := os.Stat(a)
	bi, berr := os.Stat(b)
	if aerr != nil || berr != nil {
		t.Fatal(aerr, berr)
	}
	return os.SameFile(ai, bi)
}
