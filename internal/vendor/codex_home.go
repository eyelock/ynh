package vendor

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// Codex loads skills only from its own home (CODEX_HOME/skills), the user's
// ~/.agents/skills and <folder>/.codex/skills, and ynh writes nothing into the
// folder a session works in. So a Codex session that works in a folder other
// than its snapshot and carries skills (a delegate in its parent's folder,
// ynh #1098) runs with CODEX_HOME pointing at a per-session home: a folder of
// links to everything in the user's own Codex home, except skills/, which is a
// real folder holding the user's own skills and the harness's. Nothing is
// written into the project folder or the user's Codex home beyond what Codex
// itself writes through the links, as in a plain run.

// CodexSessionHome is a per-session CODEX_HOME.
type CodexSessionHome struct {
	// Dir is the session home, the CODEX_HOME of the session.
	Dir string
	// UserHome is the user's own Codex home it links into.
	UserHome string
	// Clashes names the user's skills the harness's skill of the same name
	// replaced in the session.
	Clashes []string
}

// codexPidFile names the file in a session home that holds its owner's pid,
// so a later launch can tell a home a crashed session left behind.
const codexPidFile = ".ynh-pid"

// CodexUserHome is the user's Codex home: $CODEX_HOME if the user set it, else
// ~/.codex.
func CodexUserHome() (string, error) { return codexHomeDir() }

// PrepareCodexSessionHome makes the session home under homesRoot (ynh's own
// state, never the project or the snapshot) for a session whose harness's
// skills are in runDir/.codex/skills. userHome is the user's Codex home.
// Homes of sessions that have since died are removed first.
func PrepareCodexSessionHome(homesRoot, runDir, userHome string) (*CodexSessionHome, error) {
	if err := os.MkdirAll(homesRoot, 0o700); err != nil {
		return nil, fmt.Errorf("creating the Codex session homes folder: %w", err)
	}
	SweepCodexSessionHomes(homesRoot)
	dir, err := os.MkdirTemp(homesRoot, "codex-")
	if err != nil {
		return nil, fmt.Errorf("creating a Codex session home: %w", err)
	}
	h := &CodexSessionHome{Dir: dir, UserHome: userHome}
	if err := h.populate(runDir); err != nil {
		h.Remove()
		return nil, err
	}
	return h, nil
}

func (h *CodexSessionHome) populate(runDir string) error {
	if err := os.WriteFile(filepath.Join(h.Dir, codexPidFile), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	// Codex keeps the sessions of a run in <home>/sessions: make sure the
	// user's exists, so a session through the link is kept where a plain run
	// keeps it and --resume finds it. The two lock files are shared the same
	// way, so two sessions refreshing a token share one lock.
	if err := os.MkdirAll(filepath.Join(h.UserHome, "sessions"), 0o700); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Join(h.UserHome, "sessions"), err)
	}
	for _, lock := range []string{"auth.lock", "auth.json.lock"} {
		p := filepath.Join(h.UserHome, lock)
		if _, err := os.Lstat(p); err != nil {
			f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return fmt.Errorf("creating %s: %w", p, err)
			}
			_ = f.Close()
		}
	}
	entries, err := os.ReadDir(h.UserHome)
	if err != nil {
		return fmt.Errorf("reading the Codex home %s: %w", h.UserHome, err)
	}
	for _, e := range entries {
		if e.Name() == "skills" || e.Name() == codexPidFile {
			continue
		}
		if err := os.Symlink(filepath.Join(h.UserHome, e.Name()), filepath.Join(h.Dir, e.Name())); err != nil {
			return err
		}
	}
	skills := filepath.Join(h.Dir, "skills")
	if err := os.MkdirAll(skills, 0o700); err != nil {
		return err
	}
	linked := map[string]bool{}
	if ue, err := os.ReadDir(filepath.Join(h.UserHome, "skills")); err == nil {
		for _, e := range ue {
			if e.Name() == ".system" {
				continue // Codex writes its own into the session's folder
			}
			if err := os.Symlink(filepath.Join(h.UserHome, "skills", e.Name()), filepath.Join(skills, e.Name())); err != nil {
				return err
			}
			linked[e.Name()] = true
		}
	}
	he, err := os.ReadDir(filepath.Join(runDir, ".codex", "skills"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range he {
		target := filepath.Join(skills, e.Name())
		if linked[e.Name()] {
			h.Clashes = append(h.Clashes, e.Name())
			_ = os.Remove(target)
		}
		// Resolve the snapshot's own link so the session reads the sealed copy.
		src, err := filepath.EvalSymlinks(filepath.Join(runDir, ".codex", "skills", e.Name()))
		if err != nil {
			return err
		}
		if err := os.Symlink(src, target); err != nil {
			return err
		}
	}
	sort.Strings(h.Clashes)
	return nil
}

// Remove deletes the session home. It removes links, never what they point
// at.
func (h *CodexSessionHome) Remove() {
	if h == nil || h.Dir == "" {
		return
	}
	_ = os.RemoveAll(h.Dir)
}

// SweepCodexSessionHomes removes the session homes under homesRoot whose
// owning process is gone: a crashed session leaves only links and Codex's own
// skills/.system.
func SweepCodexSessionHomes(homesRoot string) {
	entries, err := os.ReadDir(homesRoot)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "codex-") {
			continue
		}
		dir := filepath.Join(homesRoot, e.Name())
		data, err := os.ReadFile(filepath.Join(dir, codexPidFile))
		if err != nil {
			continue // still being made, or not ours
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil || pid <= 0 {
			continue
		}
		if proc, _ := os.FindProcess(pid); proc != nil {
			if sigErr := proc.Signal(syscall.Signal(0)); sigErr == nil || sigErr == syscall.EPERM {
				continue
			}
		}
		_ = os.RemoveAll(dir)
	}
}

// CodexHomeHookState is the hooks.state entries (a quoted key and an inline
// table, as the hook-state override carries them) that keep the hooks the user
// trusted firing in a session whose CODEX_HOME is sessionHome: Codex keys a
// trusted hook by its hooks.json path under its home, so each entry of the
// user's config.toml keyed under userHome's hooks.json is repeated, with the
// same hash, under sessionHome's. A hook the user had not trusted gets no
// entry.
func CodexHomeHookState(userHome, sessionHome string) []string {
	f, err := os.Open(filepath.Join(userHome, "config.toml"))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	oldPrefix := filepath.Join(userHome, "hooks.json") + ":"
	newPrefix := filepath.Join(sessionHome, "hooks.json") + ":"
	var out []string
	key := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			key = ""
			const hdr = "[hooks.state."
			if rest, ok := strings.CutPrefix(line, hdr); ok && strings.HasSuffix(rest, "]") {
				if k, err := strconv.Unquote(strings.TrimSuffix(rest, "]")); err == nil {
					key = k
				}
			}
			continue
		}
		if key == "" || !strings.HasPrefix(key, oldPrefix) {
			continue
		}
		name, val, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(name) != "trusted_hash" {
			continue
		}
		hash, err := strconv.Unquote(strings.TrimSpace(val))
		if err != nil {
			continue
		}
		out = append(out, tomlString(newPrefix+strings.TrimPrefix(key, oldPrefix))+"={trusted_hash="+tomlString(hash)+"}")
	}
	return out
}

// CodexHomeHookStateArgs is the one -c override that carries only the carried
// hook state, for a session whose harness has no hooks of its own.
func CodexHomeHookStateArgs(state []string) []string {
	if len(state) == 0 {
		return nil
	}
	return []string{"-c", "hooks.state={" + strings.Join(state, ",") + "}"}
}
