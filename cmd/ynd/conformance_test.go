package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A validator that satisfies Spec 9's section 2 without any of ynh's code.
const stubValidator = `#!/bin/sh
p="$1"
[ -d "$p" ] && p="$p/.agents/harness/marketplace.json"
case "$p" in
  */.agents/harness/marketplace.json) grep -q '"\$schema"' "$p" ;;
  */.claude-plugin/marketplace.json) exit 0 ;;
  *) grep -q '"harnesses"' "$p" ;;
esac
`

// shapeVectors copies Spec 9's section 2 vectors, the ones the stub satisfies,
// into a folder of their own.
func shapeVectors(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "marketplace"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"V-SHAPE-1.yaml", "V-SHAPE-2.yaml", "V-SHAPE-3.yaml"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "docs", "spec", "vectors", "marketplace", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "marketplace", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// stubImplementation writes a validator script and its implementation file.
func stubImplementation(t *testing.T, role, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "validate.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "impl.yaml")
	body := "name: stub\nroles:\n  " + role + ": [./validate.sh, \"{path}\"]\n"
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestConformanceStubImplementations(t *testing.T) {
	// Breaks 2.3: a directory is accepted without reading its index.
	broken := strings.Replace(stubValidator, `[ -d "$p" ] && p="$p/.agents/harness/marketplace.json"`, `[ -d "$p" ] && exit 0`, 1)
	tests := []struct {
		name, role, script string
		want               error
		contains           []string
	}{
		{"passes", "validator", stubValidator, nil, []string{"2.3   pass", "3 pass, 0 fail"}},
		{"breaks a statement", "validator", broken, errConformanceFailed, []string{"2.3   fail", "fail marketplace/V-SHAPE-3", "2 pass, 1 fail"}},
		{"role left out", "cli", stubValidator, nil, []string{"2.1   untested", "no validator role", "0 pass, 0 fail"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			impl := stubImplementation(t, tt.role, tt.script)
			err := cmdConformanceTo([]string{"marketplace", "--vectors", shapeVectors(t), "--implementation", impl}, &stdout, &stderr)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v\n%s%s", err, tt.want, &stdout, &stderr)
			}
			for _, s := range tt.contains {
				if !strings.Contains(stdout.String(), s) {
					t.Errorf("output lacks %q:\n%s", s, &stdout)
				}
			}
		})
	}
}

func TestConformanceJSONAndID(t *testing.T) {
	var stdout, stderr bytes.Buffer
	impl := stubImplementation(t, "validator", stubValidator)
	args := []string{"--id", "marketplace/V-SHAPE-2", "--implementation", impl, "--format", "json"}
	if err := cmdConformanceTo(args, &stdout, &stderr); err != nil {
		t.Fatalf("%v: %s", err, &stderr)
	}
	for _, s := range []string{`"implementation": "stub"`, `"id": "2.2"`, `"pass": 1`} {
		if !strings.Contains(stdout.String(), s) {
			t.Errorf("output lacks %s:\n%s", s, &stdout)
		}
	}
	if strings.Contains(stdout.String(), `"2.1"`) {
		t.Errorf("another vector's statement is reported:\n%s", &stdout)
	}
}

func TestConformanceCannotRun(t *testing.T) {
	bad := t.TempDir()
	if err := os.MkdirAll(filepath.Join(bad, "marketplace"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "marketplace", "V-SHAPE-1.yaml"), []byte("id: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"malformed vector":       {"--vectors", bad},
		"no vector folder":       {"--vectors", filepath.Join(bad, "none")},
		"unknown flag":           {"--nope"},
		"flag without a value":   {"--id"},
		"format":                 {"--format", "yaml"},
		"unknown spec":           {"nope"},
		"no implementation file": {"--implementation", filepath.Join(bad, "none")},
	} {
		var stdout, stderr bytes.Buffer
		if err := cmdConformanceTo(args, &stdout, &stderr); !errors.Is(err, errCannotRun) {
			t.Errorf("%s: err = %v, want errCannotRun", name, err)
		}
		if stdout.Len() != 0 {
			t.Errorf("%s: stdout %q", name, &stdout)
		}
	}
	var stderr bytes.Buffer
	_ = cmdConformanceTo([]string{"--format", "json", "nope"}, &bytes.Buffer{}, &stderr)
	if !strings.HasPrefix(stderr.String(), `{"error":`) {
		t.Errorf("want the error envelope, got %q", &stderr)
	}
}
