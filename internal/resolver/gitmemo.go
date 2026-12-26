package resolver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// gitMemo remembers the answers to the questions a run asks git over and over:
// a launch with many includes and delegates asked "which working tree is this",
// "what is at HEAD" and "where was this cloned from" hundreds of times
// (ynh #1395). It is on only under RefreshOwnReposOnce. Every git command of
// ynh's that changes a repository goes through gitCmd, which forgets what was
// answered about it.
var gitMemo struct {
	mu   sync.Mutex
	on   bool
	done map[string]map[string]gitAnswer // by directory, then question
}

type gitAnswer struct {
	out string
	err error
}

func setGitMemo(on bool) {
	gitMemo.mu.Lock()
	defer gitMemo.mu.Unlock()
	gitMemo.on = on
	gitMemo.done = map[string]map[string]gitAnswer{}
}

// forgetGitAnswers forgets what was answered about the repository a git command
// works on, and about any directory inside it: the one after -C, or for a clone
// the directory it makes, its last argument.
func forgetGitAnswers(args []string) {
	if len(args) == 0 {
		return
	}
	changed := args[len(args)-1]
	if args[0] == "-C" && len(args) > 1 {
		changed = args[1]
	}
	gitMemo.mu.Lock()
	defer gitMemo.mu.Unlock()
	for dir := range gitMemo.done {
		if dirIdentity(dir) == dirIdentity(changed) || within(changed, dir) {
			delete(gitMemo.done, dir)
		}
	}
}

// askGit is the trimmed output of `git -C dir args...`, remembered. watch names
// files under dir/.git that another process rewrites when the answer changes (a
// concurrent `ynh update` of the same cache entry): the answer is reused only
// while they are untouched, and not remembered at all when one cannot be read.
// With no watch the answer cannot change within a run.
func askGit(dir string, watch []string, args ...string) (string, error) {
	key := strings.Join(args, "\x00")
	remember := true
	for _, name := range watch {
		info, err := os.Stat(filepath.Join(dir, ".git", name))
		if err != nil {
			remember = false
			break
		}
		key += fmt.Sprintf("\x00%d.%d", info.ModTime().UnixNano(), info.Size())
	}

	gitMemo.mu.Lock()
	remember = remember && gitMemo.on
	got, ok := gitMemo.done[dir][key]
	gitMemo.mu.Unlock()
	if remember && ok {
		return got.out, got.err
	}

	out, err := exec.Command(gitBin, append([]string{"-C", dir}, args...)...).Output()
	got = gitAnswer{out: strings.TrimSpace(string(out)), err: err}
	if remember {
		gitMemo.mu.Lock()
		if gitMemo.done[dir] == nil {
			gitMemo.done[dir] = map[string]gitAnswer{}
		}
		gitMemo.done[dir][key] = got
		gitMemo.mu.Unlock()
	}
	return got.out, got.err
}
