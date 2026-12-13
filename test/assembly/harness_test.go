//go:build unix

package assembly

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// The three binaries are built once per test run, from the working tree.
var (
	ynhBin string
	yndBin string
)

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	dir, err := os.MkdirTemp("", "ynh-assembly-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	root := repoRoot()
	for _, b := range []struct{ out, pkg string }{{"ynh", "./cmd/ynh"}, {"ynd", "./cmd/ynd"}} {
		out := filepath.Join(dir, b.out)
		cmd := exec.Command(goTool(), "build", "-o", out, b.pkg)
		cmd.Dir = root
		if msg, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "building %s: %v\n%s", b.pkg, err, msg)
			return 1
		}
	}
	ynhBin, yndBin = filepath.Join(dir, "ynh"), filepath.Join(dir, "ynd")
	return m.Run()
}

// goTool is the go command on PATH, which is the one running this test.
func goTool() string {
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	return "go"
}

// repoRoot is the repository root, from this file's location.
func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// jsonServerKeys are the objects an MCP config lists its servers under.
var jsonServerKeys = map[string]bool{"mcpServers": true, "servers": true}

// splitOwnServers puts a JSON file in canonical form, and takes the servers ynh
// adds itself (named "ynh-...") out of an MCP config, so that a config
// differing only by them reads as equal, and the servers are reported on their
// own as path#server. A file that is not JSON comes back unchanged.
func splitOwnServers(content string) (string, map[string]string) {
	perm, body, ok := strings.Cut(content, "\n")
	if !ok {
		return content, nil
	}
	var doc any
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		return content, nil
	}
	found := map[string]string{}
	var walk func(v any)
	walk = func(v any) {
		m, ok := v.(map[string]any)
		if !ok {
			return
		}
		for k, child := range m {
			if cm, isMap := child.(map[string]any); isMap && jsonServerKeys[k] {
				for name, srv := range cm {
					if strings.HasPrefix(name, "ynh-") {
						found[name] = perm + "\n" + canonicalJSON(srv)
						delete(cm, name)
					}
				}
			}
			walk(child)
		}
	}
	walk(doc)
	return perm + "\n" + canonicalJSON(doc), found
}

// canonicalJSON renders doc with sorted keys, so two files that say the same
// thing in another key order read as equal.
func canonicalJSON(doc any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(doc)
	return buf.String()
}

// tree is an assembled folder: each file's path relative to the folder, mapped
// to its permission bits and its content with the run-specific parts normalised.
type tree map[string]string

// readTree reads every file and symlink under dir, normalising its content.
func readTree(t *testing.T, dir string, norm *normaliser) tree {
	t.Helper()
	out := tree{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		info, lerr := os.Lstat(p)
		if lerr != nil {
			return lerr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, _ := os.Readlink(p)
			out[rel] = "symlink -> " + norm.apply(target)
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		content := fmt.Sprintf("perm=%04o\n%s", info.Mode().Perm(), norm.apply(string(data)))
		if strings.HasSuffix(rel, ".json") {
			rest, own := splitOwnServers(content)
			content = rest
			for name, srv := range own {
				out[rel+"#"+name] = srv
			}
		}
		out[rel] = content
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// normaliser rewrites what differs between two assemblies of one harness for
// no reason that matters: the folder each was assembled in, the fixtures'
// folder, the home folders, ports and tokens.
type normaliser struct {
	paths [][2]string // absolute path -> placeholder
}

var (
	portRe = regexp.MustCompile(`(127\.0\.0\.1|localhost|\[::1\]):\d+`)
	// A run assembles in .staging-N under a folder named from the harness's
	// path, and an agent run in <tmp>/ynh-agent-N.
	stagingRe = regexp.MustCompile(`\.staging-\d+`)
	inlineRe  = regexp.MustCompile(`_inline-[0-9a-f]+`)
	agentRe   = regexp.MustCompile(`<TMP>/ynh-agent-\d+`)
	tokenRe   = regexp.MustCompile(`(?i)(bearer )?\b[0-9a-f]{32,}\b`)
)

func (n *normaliser) add(path, placeholder string) {
	if path == "" {
		return
	}
	// A copy of a normaliser (n := *s.norm) shares the slice, so adding in
	// place would reorder and clip the original's list whenever the backing
	// array had room: which entries were lost then depended on the path
	// lengths of the host, and OpenCode's grant went unnormalised on Linux only.
	paths := append([][2]string(nil), n.paths...)
	paths = append(paths, [2]string{path, placeholder})
	if real, err := filepath.EvalSymlinks(path); err == nil && real != path {
		paths = append(paths, [2]string{real, placeholder})
	}
	sort.SliceStable(paths, func(i, j int) bool { return len(paths[i][0]) > len(paths[j][0]) })
	n.paths = paths
}

func (n *normaliser) apply(s string) string {
	for _, p := range n.paths {
		s = strings.ReplaceAll(s, p[0], p[1])
	}
	s = agentRe.ReplaceAllString(s, "<ASSEMBLED>")
	s = stagingRe.ReplaceAllString(s, ".staging-<N>")
	s = inlineRe.ReplaceAllString(s, "_inline-<H>")
	s = portRe.ReplaceAllString(s, "$1:<PORT>")
	return tokenRe.ReplaceAllString(s, "<TOKEN>")
}

// difference is one way two assemblies of one harness differ.
type difference struct {
	Path string
	Kind string // "run-only", "other-only" or "differs"
}

func (d difference) String() string { return d.Kind + " " + d.Path }

// diffTrees lists how left and right differ, sorted.
func diffTrees(left, right tree) []difference {
	var out []difference
	for p, l := range left {
		r, ok := right[p]
		switch {
		case !ok:
			out = append(out, difference{p, "run-only"})
		case r != l:
			out = append(out, difference{p, "differs"})
		}
	}
	for p := range right {
		if _, ok := left[p]; !ok {
			out = append(out, difference{p, "other-only"})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

// runCmd runs bin in dir with env and returns its output.
func runCmd(dir string, env []string, bin string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	return buf.String(), err
}
