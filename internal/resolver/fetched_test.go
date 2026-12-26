package resolver

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
)

func TestCheckFetchedSource(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("YNH_HOME", filepath.Join(root, ".ynh"))

	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// installed makes an installed copy with the record given, "" for none.
	installed := func(name, record string) string {
		dir := filepath.Join(config.HarnessesDir(), name)
		write(filepath.Join(dir, ".agents/harness/plugin.json"), `{"name":"h","version":"0.1.0"}`)
		if record != "" {
			write(filepath.Join(dir, ".agents/harness/installed.json"), record)
		}
		return dir
	}
	// cached makes a clone in the cache whose origin is the one given.
	cached := func(name, origin string) string {
		dir := filepath.Join(config.CacheDir(), name)
		if err := os.MkdirAll(filepath.Join(dir, "sub", "inner"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := gitCmd("-C", dir, "init", "-q"); err != nil {
			t.Fatal(err)
		}
		if err := gitCmd("-C", dir, "remote", "add", "origin", origin); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	network := cached("network", "https://example.invalid/a/b")
	fromFile := cached("from-file", "file:///srv/mirror")
	mine := filepath.Join(root, "mine")
	ownRepo := cached("own", mine)
	// A clone of a clone in ynh's home has the first clone's source.
	again := cached("again", network)

	remote := installed("remote", `{"source_type":"git","source":"https://example.invalid/a/b"}`)
	registry := installed("registry", `{"source_type":"registry","source":"github.com/a/b"}`)
	broken := installed("broken", `{`)
	local := installed("local", `{"source_type":"local","source":"/x"}`)
	noRecord := installed("no-record", "")

	deep := installed("deep", `{"source_type":"git","source":"https://example.invalid/a/b","path":"harnesses/h"}`)

	abs := harness.GitSource{Local: "/home/u/private"}
	gitAbs := harness.GitSource{Git: "/home/u/private"}
	gitFile := harness.GitSource{Git: "FILE:///home/u/private"}

	cases := []struct {
		name    string
		src     harness.GitSource
		dir     string
		refused bool
	}{
		{"cache, local", abs, network, true},
		{"cache, git path", gitAbs, network, true},
		{"cache, file URL", gitFile, network, true},
		{"cache, subfolder", abs, filepath.Join(network, "sub"), true},
		{"clone of a clone", abs, again, true},
		{"cache, relative local", harness.GitSource{Local: "sub"}, network, false},
		{"cache, own repo", harness.GitSource{Git: "."}, network, false},
		{"cache, sibling in the repo", harness.GitSource{Git: "../inner"}, filepath.Join(network, "sub", "inner"), false},
		{"cache, root of the repo", harness.GitSource{Git: "../.."}, filepath.Join(network, "sub", "inner"), false},
		{"cache, out of the repo", harness.GitSource{Git: "../from-file"}, network, true},
		{"cache, git@ that is a path", harness.GitSource{Git: "git@x/y:z"}, network, true},
		{"cache, git@ without a colon", harness.GitSource{Git: "git@x"}, network, true},
		{"cache, scp form", harness.GitSource{Git: "git@example.invalid:a/b"}, network, false},
		{"cache, https", harness.GitSource{Git: "https://example.invalid/a/b"}, network, false},
		{"cache, shorthand", harness.GitSource{Git: "example.invalid/a/b"}, network, false},
		{"file origin, file URL", gitFile, fromFile, false},
		{"file origin, git path", gitAbs, fromFile, true},
		{"file origin, local", abs, fromFile, true},
		{"the user's repo cloned", abs, ownRepo, false},
		{"installed from git", abs, remote, true},
		{"installed from a registry", abs, registry, true},
		{"installed, record unreadable", abs, broken, true},
		{"installed, subfolder", harness.GitSource{Git: "."}, remote, false},
		{"installed, out of the copy", harness.GitSource{Git: "../local"}, remote, true},
		{"installed subfolder, its repo root", harness.GitSource{Git: "../.."}, deep, false},
		{"installed subfolder, above its repo root", harness.GitSource{Git: "../../.."}, deep, true},
		{"installed subfolder, into ynh's cache", harness.GitSource{Git: "../../cache/network"}, deep, true},
		{"installed from a folder", abs, local, false},
		{"installed, no record", abs, noRecord, false},
		{"the user's folder", abs, mine, false},
		{"no directory", abs, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckFetchedSource(tc.src, tc.dir)
			if (err != nil) != tc.refused {
				t.Errorf("CheckFetchedSource(%+v, %s) = %v, want refused %v", tc.src, tc.dir, err, tc.refused)
			}
		})
	}
}
