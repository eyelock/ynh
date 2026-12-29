package vendor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/eyelock/ynh/internal/warn"
)

// A person's own Cursor run starts in the project, not the sealed snapshot
// (ynh #1116 C), and nothing is written into the project: the harness reaches it
// as a plugin (cursor_plugin.go). Cursor keys its chats by the folder they started in and
// records no instructions ynh could mark, so --resume finds ynh's own sessions
// by a launch log: ynh notes each launch (folder, start time), and a chat is
// ynh's only when it started in exactly that folder, at or just after one of
// those launches. A chat the person started there without ynh is never picked.

// CursorLaunchWindow is how long after a launch a chat's creation still counts
// as that launch's: cursor-agent creates its chat as it starts.
const CursorLaunchWindow = 2 * time.Minute

// cursorLaunchLogMax bounds the launches kept.
const cursorLaunchLogMax = 100

// CursorLaunch is one noted launch of a person's own Cursor run.
type CursorLaunch struct {
	Folder  string `json:"folder"`
	StartMs int64  `json:"start_ms"`
}

// ReadCursorLaunches reads the launch log at path. A missing log is no
// launches; an unreadable one is an error.
func ReadCursorLaunches(path string) ([]CursorLaunch, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var l []CursorLaunch
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("reading Cursor launch log %s: %w", path, err)
	}
	return l, nil
}

// NoteCursorLaunch appends a launch of folder at the given time to the log at
// path, keeping the newest cursorLaunchLogMax. A log that cannot be read is
// started afresh: the cost is a resume that finds nothing, never a wrong one.
func NoteCursorLaunch(path, folder string, at time.Time) error {
	l, _ := ReadCursorLaunches(path)
	l = append(l, CursorLaunch{Folder: folder, StartMs: at.UnixMilli()})
	if len(l) > cursorLaunchLogMax {
		l = l[len(l)-cursorLaunchLogMax:]
	}
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".launches-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// cursorChatMetaFull adds the creation time to what is read of a chat's meta.
type cursorChatMetaFull struct {
	Cwd         string `json:"cwd"`
	CreatedAtMs int64  `json:"createdAtMs"`
	UpdatedAtMs int64  `json:"updatedAtMs"`
}

// ResolveProjectSession returns the newest Cursor chat that started in folder
// itself (not a folder below it) at or within CursorLaunchWindow after one of
// the launches noted for folder. No match is ErrNoResumableSession.
func (c *Cursor) ResolveProjectSession(folder string) (string, error) {
	if c.LaunchLog == "" {
		return "", ErrNoResumableSession
	}
	launches, err := ReadCursorLaunches(c.LaunchLog)
	if err != nil {
		return "", err
	}
	want := dirCandidates(folder)
	same := func(cwd string) bool {
		for _, a := range dirCandidates(cwd) {
			for _, w := range want {
				if a == w {
					return true
				}
			}
		}
		return false
	}
	var starts []int64
	for _, l := range launches {
		if same(l.Folder) {
			starts = append(starts, l.StartMs)
		}
	}
	if len(starts) == 0 {
		return "", ErrNoResumableSession
	}

	home, err := vendorHomeDir()
	if err != nil {
		return "", err
	}
	chats := filepath.Join(home, ".cursor", "chats")
	groups, err := os.ReadDir(chats)
	if err != nil {
		if os.IsNotExist(err) {
			return "", ErrNoResumableSession
		}
		return "", fmt.Errorf("reading Cursor chats: %w", err)
	}
	var candidates []sessionCandidate
	readable := false
	for _, g := range groups {
		if !g.IsDir() {
			continue
		}
		chatDirs, err := os.ReadDir(filepath.Join(chats, g.Name()))
		if err != nil {
			continue
		}
		for _, cd := range chatDirs {
			data, err := os.ReadFile(filepath.Join(chats, g.Name(), cd.Name(), "meta.json"))
			if err != nil {
				continue
			}
			var m cursorChatMetaFull
			if json.Unmarshal(data, &m) != nil || m.Cwd == "" || m.CreatedAtMs == 0 {
				continue
			}
			readable = true
			if !same(m.Cwd) {
				continue
			}
			for _, s := range starts {
				if m.CreatedAtMs >= s && m.CreatedAtMs <= s+CursorLaunchWindow.Milliseconds() {
					candidates = append(candidates, sessionCandidate{id: cd.Name(), modTime: time.UnixMilli(m.UpdatedAtMs)})
					break
				}
			}
		}
	}
	if len(candidates) == 0 && !readable && len(groups) > 0 {
		for _, g := range groups {
			if g.IsDir() {
				return "", errors.New("no Cursor chat has a readable meta.json with a cwd and createdAtMs (the format may have changed)")
			}
		}
	}
	return newestCandidate(candidates, time.Time{})
}

// CursorMemoryWarning says that a chosen memory size reaches no hook of a baked
// image's harness on Cursor: ynh does not load that harness into the session.
// The variable is still set, so a hook of the project's own sees it (ynh #1348).
func CursorMemoryWarning(size string) warn.Warning {
	return warn.Warning{
		Message: fmt.Sprintf("memory size %s: Cursor does not run this image's harness hooks, so none of them reads AGENT_MEMORY_SIZE", size),
		Fix:     "read it from a sessionStart hook in the project's .cursor/hooks.json, or run with another vendor",
	}
}

// CursorWorkerMemoryWarning is the same for the `ynh agent run` worker, which
// runs no harness's hooks and has no image.
func CursorWorkerMemoryWarning(size string) warn.Warning {
	return warn.Warning{
		Message: fmt.Sprintf("memory size %s: the Cursor worker does not run a harness's hooks, so none of them reads AGENT_MEMORY_SIZE", size),
		Fix:     "read it from a sessionStart hook in the project's .cursor/hooks.json, or use another backend",
	}
}

// CursorProjectLaunchLine is the one line a person's own Cursor run prints.
func CursorProjectLaunchLine(project string) string {
	return fmt.Sprintf("ynh: Cursor runs in %s with this harness loaded as a plugin from outside it; a one-shot run needs a folder Cursor already trusts.", project)
}

// CursorImageLaunchLine is that line for a baked image's run, whose tree is in
// Cursor's project layout and is not loaded.
func CursorImageLaunchLine(project string) string {
	return fmt.Sprintf("ynh: Cursor runs in %s without this image's harness: ynh does not load a baked harness into Cursor yet; a one-shot run needs a folder Cursor already trusts.", project)
}
