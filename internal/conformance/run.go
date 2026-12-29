package conformance

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// CaseTimeout is how long one case may take, setup included.
const CaseTimeout = 60 * time.Second

// runner runs cases against one implementation.
type runner struct {
	impl    Implementation
	self    string // the program linked as the fake vendor
	timeout time.Duration
}

// runAll runs every vector's cases, cases in parallel.
func (r runner) runAll(vectors []Vector) ([]VectorResult, error) {
	results := make([]VectorResult, len(vectors))
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
	)
	slots := make(chan struct{}, runtime.NumCPU())
	for i, v := range vectors {
		results[i] = VectorResult{Name: v.Name(), Cases: make([]CaseResult, len(v.Cases))}
		for j, c := range v.Cases {
			wg.Add(1)
			slots <- struct{}{}
			go func() {
				defer func() { <-slots; wg.Done() }()
				res, err := r.runCase(c)
				if err != nil {
					mu.Lock()
					if first == nil {
						first = fmt.Errorf("%s, case %q: %w", v.Name(), c.Name, err)
					}
					mu.Unlock()
				}
				results[i].Cases[j] = res
			}()
		}
	}
	wg.Wait()
	for i, v := range vectors {
		if v.Untested != "" {
			results[i].Status, results[i].Reason = StatusUntested, v.Untested
			continue
		}
		if v.CheckedBy != "" {
			results[i].Status, results[i].Reason = StatusElsewhere, "checked by "+v.CheckedBy
			continue
		}
		results[i].settle()
	}
	return results, first
}

// env holds one case's folders and fills its placeholders.
type env struct {
	work, home, repos string
	shas              map[string][]string
}

var (
	refRe = regexp.MustCompile(`\{(work|home|repo:[^}]*|sha:[^}]*)\}`)
	shaRe = regexp.MustCompile(`^sha:(.+):(\d+)$`)
)

func (e env) expand(s string) (string, error) {
	var bad error
	out := refRe.ReplaceAllStringFunc(s, func(m string) string {
		ref := strings.Trim(m, "{}")
		switch ref {
		case "work":
			return e.work
		case "home":
			return e.home
		}
		if name, ok := strings.CutPrefix(ref, "repo:"); ok {
			if _, ok := e.shas[name]; ok {
				return "file://" + filepath.Join(e.repos, name)
			}
		}
		if p := shaRe.FindStringSubmatch(ref); p != nil {
			if n, err := strconv.Atoi(p[2]); err == nil && n >= 1 && n <= len(e.shas[p[1]]) {
				return e.shas[p[1]][n-1]
			}
		}
		bad = fmt.Errorf("%s names no repository or commit of the case", m)
		return m
	})
	return out, bad
}

// expandValue fills the placeholders in every string of a value.
func (e env) expandValue(v any) (any, error) {
	var err error
	switch t := v.(type) {
	case string:
		return e.expand(t)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if out[k], err = e.expandValue(val); err != nil {
				return nil, err
			}
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			if out[i], err = e.expandValue(val); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return v, nil
}

// path places a fixture or expected path: relative to the work folder, or under
// the home folder when it begins {home}/.
func (e env) path(p string) string {
	if rest, ok := strings.CutPrefix(p, "{home}/"); ok {
		return filepath.Join(e.home, rest)
	}
	return filepath.Join(e.work, p)
}

// allow writes the implementation's allow-list naming the directories of the
// case's repositories in names.
func (e env) allow(list AllowList, names []string) error {
	dirs := make([]string, 0, len(names))
	for _, name := range names {
		dirs = append(dirs, filepath.Join(e.repos, name))
	}
	data, err := json.Marshal(dirs)
	if err != nil {
		return err
	}
	file, err := e.expand(list.File)
	if err != nil {
		return err
	}
	content := strings.ReplaceAll(list.Content, "{allow}", string(data))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(content), 0o600)
}

// write writes a fixture tree. Links go last, so no file is written through one.
func (e env) write(at func(string) string, tree map[string]File) error {
	var links []string
	for _, name := range sortedKeys(tree) {
		f := tree[name]
		if f.Link != nil {
			links = append(links, name)
			continue
		}
		var data []byte
		switch {
		case f.Base64 != nil:
			var err error
			if data, err = base64.StdEncoding.DecodeString(*f.Base64); err != nil {
				return fmt.Errorf("file %s: %w", name, err)
			}
		case f.Text != nil:
			text, err := e.expand(*f.Text)
			if err != nil {
				return fmt.Errorf("file %s: %w", name, err)
			}
			data = []byte(text)
		}
		mode := os.FileMode(0o644)
		if f.Mode != 0 {
			mode = os.FileMode(f.Mode)
		}
		full := at(name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, data, mode); err != nil {
			return err
		}
		if err := os.Chmod(full, mode); err != nil {
			return err
		}
	}
	for _, name := range links {
		target, err := e.expand(*tree[name].Link)
		if err != nil {
			return fmt.Errorf("link %s: %w", name, err)
		}
		full := at(name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.Symlink(target, full); err != nil {
			return err
		}
	}
	return nil
}

// buildRepos makes the case's Git repositories, with fixed authors and dates so
// a repository's commits are the same on every run.
func (e env) buildRepos(ctx context.Context, repos map[string][]RepoCommit, environ []string) error {
	for _, name := range sortedKeys(repos) {
		dir := filepath.Join(e.repos, name)
		git := func(args ...string) (string, error) {
			cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
			cmd.Env = append(append([]string{}, environ...),
				"GIT_AUTHOR_NAME=vector", "GIT_AUTHOR_EMAIL=vector@example.invalid", "GIT_AUTHOR_DATE=2000-01-01T00:00:00Z",
				"GIT_COMMITTER_NAME=vector", "GIT_COMMITTER_EMAIL=vector@example.invalid", "GIT_COMMITTER_DATE=2000-01-01T00:00:00Z")
			out, err := cmd.CombinedOutput()
			if err != nil {
				return "", fmt.Errorf("repository %s: git %s: %w: %s", name, args[0], err, out)
			}
			return strings.TrimSpace(string(out)), nil
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if _, err := git("init", "--quiet", "--initial-branch=main"); err != nil {
			return err
		}
		e.shas[name] = nil
		for i, c := range repos[name] {
			if err := e.write(func(p string) string { return filepath.Join(dir, p) }, c.Files); err != nil {
				return err
			}
			if _, err := git("add", "--all", "--force"); err != nil {
				return err
			}
			if _, err := git("commit", "--quiet", "--allow-empty", "-m", "commit "+strconv.Itoa(i+1)); err != nil {
				return err
			}
			sha, err := git("rev-parse", "HEAD")
			if err != nil {
				return err
			}
			e.shas[name] = append(e.shas[name], sha)
			if c.Tag != "" {
				if _, err := git("tag", c.Tag); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type callResult struct {
	exit           int
	stdout, stderr string
}

// run runs one command in its own process group, so nothing it starts outlives
// the case.
func run(ctx context.Context, argv, environ []string, dir string) (callResult, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env, cmd.Dir = environ, dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	res := callResult{stdout: stdout.String(), stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return res, ctx.Err()
	case errors.As(err, &exit):
		res.exit = exit.ExitCode()
	case err != nil && !errors.Is(err, exec.ErrWaitDelay):
		return res, err
	}
	return res, nil
}

// runCase runs one case in folders of its own. An error means the case could
// not be run at all; anything the implementation did wrong is in the result.
func (r runner) runCase(c Case) (CaseResult, error) {
	res := CaseResult{Name: c.Name, Status: StatusPass}
	for _, call := range append(append([]Call{}, c.Setup...), c.Call) {
		if _, ok := r.impl.Roles[call.Role]; !ok {
			res.Status, res.Reason = StatusUntested, fmt.Sprintf("the implementation has no %s role", call.Role)
			return res, nil
		}
	}

	if c.Allow != nil && r.impl.AllowList == nil {
		res.Status, res.Reason = StatusUntested, "the implementation has no allow_list"
		return res, nil
	}

	root, err := os.MkdirTemp("", "conformance-")
	if err != nil {
		return res, err
	}
	defer func() { _ = os.RemoveAll(root) }()
	// Resolved, so the folder a process reports matches the one named to it.
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return res, err
	}
	e := env{
		work: filepath.Join(root, "work"), home: filepath.Join(root, "home"),
		repos: filepath.Join(root, "repos"), shas: map[string][]string{},
	}
	bin, tmp, record := filepath.Join(root, "bin"), filepath.Join(root, "tmp"), filepath.Join(root, "vendor.jsonl")
	for _, dir := range []string{e.work, e.home, bin, tmp} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			return res, err
		}
	}
	for _, name := range append(vendorNames(), relayProgram) {
		if err := os.Symlink(r.self, filepath.Join(bin, name)); err != nil {
			return res, err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()

	// The environment is built from nothing. Only PATH is the caller's, behind
	// the fake vendors and ynr, so that git and the implementation can be found.
	vars := map[string]string{
		"PATH": bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME": e.home, "TMPDIR": tmp, vendorRecordEnv: record,
		"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.DevNull,
	}
	script, err := json.Marshal(fakeScript{Record: record, Vendor: c.FakeVendor, Ynr: c.FakeYnr})
	if err != nil {
		return res, err
	}
	vars[fakeScriptEnv] = filepath.Join(root, fakeScriptFile)
	if err := os.WriteFile(vars[fakeScriptEnv], script, 0o600); err != nil {
		return res, err
	}
	environ := func() []string {
		out := make([]string, 0, len(vars))
		for _, k := range sortedKeys(vars) {
			out = append(out, k+"="+vars[k])
		}
		return out
	}
	if err := e.buildRepos(ctx, c.Repos, environ()); err != nil {
		return res, err
	}
	// The spool is named only to a case that expects something of it, so no
	// other case runs with telemetry on.
	spoolDir := filepath.Join(root, "spool")
	if c.Expect.Telemetry != nil || c.Expect.Vendor != nil && (c.Expect.Vendor.Spooled != nil || c.Expect.Vendor.SpoolFiles != "") {
		if err := os.Mkdir(spoolDir, 0o755); err != nil {
			return res, err
		}
		vars["YNR_SPOOL"] = spoolDir
	}
	for _, set := range []map[string]string{r.impl.Env, c.Env} {
		for k, v := range set {
			if vars[k], err = e.expand(v); err != nil {
				return res, err
			}
		}
	}
	if err := e.write(e.path, c.Files); err != nil {
		return res, err
	}

	if c.Allow != nil {
		if err := e.allow(*r.impl.AllowList, c.Allow); err != nil {
			return res, err
		}
	}

	call := func(call Call) (callResult, error) {
		with := make(map[string]string, len(call.With))
		for k, v := range call.With {
			var err error
			if with[k], err = e.expand(v); err != nil {
				return callResult{}, err
			}
		}
		call.With = with
		argv, err := r.impl.argv(call, e.expand)
		if err != nil {
			return callResult{}, err
		}
		return run(ctx, argv, environ(), e.work)
	}
	fail := func(failures ...string) (CaseResult, error) {
		res.Status, res.Failures = StatusFail, failures
		if c.Open != "" {
			res.Status, res.Reason = StatusOpen, "open point "+c.Open
		}
		return res, nil
	}
	timedOut := fmt.Sprintf("timed out after %s", r.timeout)

	for i, s := range c.Setup {
		got, err := call(s)
		if errors.Is(err, context.DeadlineExceeded) {
			return fail(timedOut)
		}
		if err != nil {
			return res, err
		}
		if (got.exit != 0) != (s.Result == "refused") {
			return fail(fmt.Sprintf("setup %d (%s) exited %d: %s", i+1, s.Role, got.exit, show(got.stderr+got.stdout)))
		}
	}
	// Setup's own vendor calls are not the call under test's.
	if err := os.Remove(record); err != nil && !os.IsNotExist(err) {
		return res, err
	}
	if t := c.Expect.Telemetry; t != nil && !t.Setup {
		if err := clearSpool(spoolDir); err != nil {
			return res, err
		}
	}
	got, err := call(c.Call)
	if errors.Is(err, context.DeadlineExceeded) {
		return fail(timedOut)
	}
	if err != nil {
		return res, err
	}

	failures, err := e.check(c.Expect, got, record, spoolDir)
	if err != nil {
		return res, err
	}
	if len(failures) > 0 {
		return fail(failures...)
	}
	if c.Open != "" {
		res.Status, res.Reason = StatusOpen, "open point "+c.Open
	}
	return res, nil
}

// check compares what a call did with what the case expects.
func (e env) check(want Expect, got callResult, record, spoolDir string) ([]string, error) {
	var failures []string
	said := func() string { return show(got.stderr + got.stdout) }
	vars := bindings{}
	switch {
	case want.Result == "accepted" && got.exit != 0:
		failures = append(failures, fmt.Sprintf("want accepted, it exited %d: %s", got.exit, said()))
	case want.Result == "refused" && got.exit == 0:
		failures = append(failures, "want refused, it was accepted: "+said())
	}
	if want.Exit != nil && got.exit != *want.Exit {
		failures = append(failures, fmt.Sprintf("want exit %d, got %d: %s", *want.Exit, got.exit, said()))
	}
	streams := []struct {
		name string
		want any
		got  string
	}{{"stdout", want.Stdout, got.stdout}, {"stderr", want.Stderr, got.stderr}}
	for _, s := range streams {
		value, err := e.expected(s.want)
		if err != nil {
			return nil, err
		}
		failures = append(failures, checkStream(s.name, value, s.got)...)
	}
	for _, name := range sortedKeys(want.Files) {
		value, err := e.expected(want.Files[name])
		if err != nil {
			return nil, err
		}
		failures = append(failures, checkFile(name, e.path(name), value)...)
	}
	if want.Vendor != nil {
		records, err := readRecords(record)
		if err != nil {
			return nil, err
		}
		_, records = splitRelays(records)
		v := *want.Vendor
		for _, field := range []*string{&v.Cwd, &v.PromptContains} {
			if *field, err = e.expand(*field); err != nil {
				return nil, err
			}
		}
		filled := map[string]string{}
		for k, val := range v.Env {
			if filled[k], err = e.expand(val); err != nil {
				return nil, err
			}
		}
		v.Env = filled
		failures = append(failures, checkVendor(v, records, vars)...)
	}
	if want.Relay != nil {
		records, err := readRecords(record)
		if err != nil {
			return nil, err
		}
		relays, _ := splitRelays(records)
		failures = append(failures, checkRelay(*want.Relay, relays, vars)...)
	}
	if want.Telemetry != nil {
		filled, err := e.telemetry(*want.Telemetry)
		if err != nil {
			return nil, err
		}
		written, err := readSpool(cmp.Or(filled.Spool, spoolDir))
		if err != nil {
			// What the implementation wrote is wrong, not the run.
			return append(failures, "telemetry: "+err.Error()), nil
		}
		failures = append(failures, checkTelemetry(filled, written, vars)...)
	}
	return failures, nil
}

// expected fills the placeholders of an expected value and gives it JSON types.
func (e env) expected(v any) (any, error) {
	n, err := normalise(v)
	if err != nil {
		return nil, err
	}
	return e.expandValue(n)
}
