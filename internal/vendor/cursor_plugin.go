package vendor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/eyelock/ynh/internal/plugin"
)

// A person's own Cursor run starts in the project and gets the harness as a
// plugin ynh builds in the sealed snapshot and passes with --plugin-dir, so
// nothing is written into the project (ynh #1295). The plugin is the assembled
// .cursor folder: its skills, agents, commands, rules and mcp.json already sit
// where a plugin's do, and ynh adds the manifest and the hooks file.
//
// Cursor delivers neither an instructions file nor an always-applied rule's
// body from a plugin (docs/vendor-parity.md, L34 and L26), but it does deliver
// a sessionStart hook's additional_context, so ynh puts both there with a hook
// of its own. Shown live on cursor-agent 2026.12.15-99da7c2, 2026-12-28.

// cursorSessionContextFile is the sealed JSON ynh's own sessionStart hook
// prints, relative to the plugin root.
const cursorSessionContextFile = "hooks/ynh-session-context.json"

// cursorProjectDirPrefix starts each harness hook command: Cursor runs a plugin
// hook in the plugin folder and names the project in CURSOR_PROJECT_DIR, while
// on every other vendor a hook runs in the project.
const cursorProjectDirPrefix = `cd "$CURSOR_PROJECT_DIR" && `

// cursorPluginArgs loads the plugin built in the run directory configPath.
func (c *Cursor) cursorPluginArgs(configPath string) []string {
	if !c.Plugin {
		return nil
	}
	return []string{"--plugin-dir", filepath.Join(configPath, c.ConfigDir())}
}

// SessionHookScriptDir is where the hooks' "./" scripts go: the plugin root in
// a plugin session, the run directory otherwise.
func (c *Cursor) SessionHookScriptDir() string {
	if c.Plugin {
		return c.ConfigDir()
	}
	return ""
}

// cursorPluginSessionHooks is GenerateHookConfig for a plugin session: the
// plugin hook file, its commands run in the project and its "./" scripts
// anchored to ${CURSOR_PLUGIN_ROOT}.
func (c *Cursor) cursorPluginSessionHooks(hooks map[string][]plugin.HookEntry) (map[string][]byte, error) {
	data, err := cursorHookDocument(hooks, pluginRootCommand("CURSOR_PLUGIN_ROOT"), cursorProjectDirPrefix)
	if err != nil || data == nil {
		return nil, err
	}
	files := map[string][]byte{filepath.Join(c.ConfigDir(), pluginHookFile(c.Name())): data}
	sessionContextFiles(files, filepath.Join(c.ConfigDir(), SessionContextScript), sessionContextMode("cursor"), hooks)
	return files, nil
}

// GenerateSessionPluginManifest names the plugin of a plugin session, and the
// hooks file PrepareLaunch writes. Any other tree gets none.
func (c *Cursor) GenerateSessionPluginManifest(hj *plugin.HarnessJSON, _ string) (map[string][]byte, error) {
	if !c.Plugin {
		return nil, nil
	}
	data, err := json.MarshalIndent(&cursorPluginJSON{
		Name:        hj.Name,
		Version:     hj.Version,
		Description: hj.Description,
		Author:      hj.Author,
		Keywords:    hj.Keywords,
		Hooks:       "./" + filepath.ToSlash(pluginHookFile(c.Name())),
	}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling plugin.json: %w", err)
	}
	return map[string][]byte{
		filepath.Join(c.ConfigDir(), c.PluginManifestDir(), "plugin.json"): append(data, '\n'),
	}, nil
}

// PrepareLaunch finishes a plugin session's plugin, after the hooks and the
// per-run instructions are in the tree and before it is sealed: the harness's
// instructions, the per-run ones and the body of each always-applied rule go
// into ynh's sessionStart hook, first in the list, and those rules leave
// rules/. A rule with globs, or one Cursor picks by its description, stays.
func (c *Cursor) PrepareLaunch(runDir string) error {
	if !c.Plugin {
		return nil
	}
	root := filepath.Join(runDir, c.ConfigDir())
	instructions, err := os.ReadFile(filepath.Join(runDir, c.InstructionsFile()))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("reading instructions: %w", err)
	}
	var sections []string
	if text := strings.TrimSpace(string(instructions)); text != "" {
		sections = append(sections, text)
	}
	rules, err := takeAlwaysAppliedRules(filepath.Join(root, "rules"))
	if err != nil {
		return err
	}
	sections = append(sections, rules...)

	hooksPath := filepath.Join(root, pluginHookFile(c.Name()))
	doc := struct {
		Version int                          `json:"version"`
		Hooks   map[string][]json.RawMessage `json:"hooks"`
	}{Version: 1}
	data, err := os.ReadFile(hooksPath)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("reading %s: %w", hooksPath, err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if doc.Hooks == nil {
		doc.Hooks = map[string][]json.RawMessage{}
	}
	if err := os.MkdirAll(filepath.Dir(hooksPath), 0o755); err != nil {
		return err
	}

	if len(sections) > 0 {
		payload, err := json.Marshal(map[string]string{sessionContextMode("cursor"): strings.Join(sections, "\n\n") + "\n"})
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, cursorSessionContextFile), payload, 0o644); err != nil {
			return fmt.Errorf("writing session context: %w", err)
		}
		entry, err := json.Marshal(map[string]string{"command": `cat "${CURSOR_PLUGIN_ROOT}"/` + cursorSessionContextFile})
		if err != nil {
			return err
		}
		start := cursorHookEventMap["on_session_start"]
		doc.Hooks[start] = append([]json.RawMessage{entry}, doc.Hooks[start]...)
	}

	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(hooksPath, append(out, '\n'), 0o644)
}

// takeAlwaysAppliedRules returns a section for each rule in dir marked
// alwaysApply: true, sorted by file name, and removes its file. The files are
// the .mdc renderings of cursorRule.
func takeAlwaysAppliedRules(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var sections []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".mdc")
		if e.IsDir() || !ok {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading rule %s: %w", e.Name(), err)
		}
		lines, body, ok := splitFrontmatter(data)
		if !ok {
			continue
		}
		always := false
		for _, entry := range frontmatterEntries(lines) {
			if entry.key == "alwaysApply" {
				always, _ = strconv.ParseBool(entry.scalar())
			}
		}
		if !always {
			continue
		}
		if text := strings.TrimSpace(string(body)); text != "" {
			sections = append(sections, "## Rule: "+name+"\n\n"+text)
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("removing rule %s: %w", e.Name(), err)
		}
	}
	return sections, nil
}
