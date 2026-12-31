package permission

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/vendor"
)

// opencodeEditsInProject is OpenCode's edit rule at edits: a file in the
// project is approved; one outside it, or one that configures OpenCode, is
// asked about, which `opencode run` rejects. OpenCode names a file in the
// project by its relative path and any other by its absolute one, its "*"
// crosses "/", and the last rule that matches wins (MergeJSON and
// json.Marshal write the keys sorted, so "*" comes first).
var opencodeEditsInProject = map[string]string{
	"*": "allow", "/*": "ask", "*.opencode/*": "ask", "*opencode.json*": "ask",
}

// opencodeRestricted is OpenCode's mapping for a level below all, passed in
// OPENCODE_CONFIG_CONTENT. Without --standalone, `opencode run` goes through a
// background service that ignores it (P0, ynh #1059).
//
// A refused tool is "ask", not "deny", where OpenCode asks about it: a deny
// leaves the tool out of what OpenCode offers the model, so nothing is refused
// and nothing can be reported (ynh #1227), while an ask offers it, and
// `opencode run` rejects every ask at once ("This non-interactive run cannot
// ask the user for permission"). webfetch covers fetch too, which reaches
// OpenCode's own server API. The tools OpenCode never asks about are denied.
func opencodeRestricted(edit any) (Mapping, error) {
	rules := map[string]any{"edit": edit, "bash": "ask", "webfetch": "ask"}
	for _, a := range slices.Concat(vendor.OpenCodeEscapeActions, vendor.OpenCodeReachActions) {
		rules[a] = "deny"
	}
	b, err := json.Marshal(map[string]any{"permission": rules})
	if err != nil {
		return Mapping{}, err
	}
	env := append([]string{ConfigContentEnv + "=" + string(b)}, vendor.OpenCodeProjectOff...)
	return Mapping{Args: []string{"--standalone"}, Env: env}, nil
}

// OpenCodeProjectOffEnv is what a restricted OpenCode session started in dir
// is given before ynh runs any OpenCode command, on top of env: the variables
// that turn project config off, and the AGENTS.md files from the repository
// root down to dir, which OpenCode no longer finds by itself with it off.
func OpenCodeProjectOffEnv(env []string, dir string) ([]string, error) {
	add := slices.Clone(vendor.OpenCodeProjectOff)
	found := agentsFiles(dir)
	if len(found) == 0 {
		return add, nil
	}
	return withContent(env, add, func(doc map[string]any) {
		list, _ := doc["instructions"].([]any)
		for _, f := range found {
			if !slices.Contains(list, any(f)) {
				list = append(list, f)
			}
		}
		doc["instructions"] = list
	})
}

// OpenCodeGrantEdits approves edits in the granted workspace folders, which
// are outside the project, except to files that configure OpenCode. It changes
// nothing unless env holds the edits level's rules: at none, or with edit
// denied, a grant approves no edit.
func OpenCodeGrantEdits(env, dirs []string) ([]string, error) {
	if len(dirs) == 0 {
		return nil, nil
	}
	return withContent(env, nil, func(doc map[string]any) {
		perm, _ := doc["permission"].(map[string]any)
		edit, _ := perm["edit"].(map[string]any)
		if edit["/*"] != "ask" {
			return
		}
		for _, d := range dirs {
			edit[strings.TrimRight(d, "/")+"/*"] = "allow"
		}
		// The last match wins and the keys are written sorted, so the rules
		// that keep config asked about must sort after every "/..." grant
		// above. "?" does, and it matches the "/" an absolute path starts with.
		edit["?*.opencode/*"] = "ask"
		edit["?*opencode.json*"] = "ask"
		for _, d := range openCodeConfigHomes(env) {
			edit["?"+d[1:]+"/*"] = "ask"
		}
	})
}

// openCodeConfigHomes lists the folders outside any project that OpenCode
// loads config and plugins from: the global config folder and
// OPENCODE_CONFIG_DIR, each also as its symlinks resolve. It reads ynh's own
// environment as well as the session's env, which for an agent worker drops
// the variables the operator's later sessions still follow.
func openCodeConfigHomes(env []string) []string {
	var homes []string
	for _, kv := range slices.Concat(os.Environ(), env) {
		name, v, _ := strings.Cut(kv, "=")
		if v == "" {
			continue
		}
		switch name {
		case "HOME":
			homes = append(homes, filepath.Join(v, ".config", "opencode"))
		case "XDG_CONFIG_HOME":
			homes = append(homes, filepath.Join(v, "opencode"))
		case "OPENCODE_CONFIG_DIR":
			homes = append(homes, v)
		}
	}
	var out []string
	for _, d := range homes {
		if !filepath.IsAbs(d) {
			continue
		}
		d = filepath.Clean(d)
		out = append(out, d)
		if real, err := filepath.EvalSymlinks(d); err == nil && real != d {
			out = append(out, real)
		}
	}
	return out
}

// OpenCodeHoldAgents repeats the session's refusals on each agent of the
// harness assembled at configPath. An agent's own rules (those ynh writes from
// its `tools:` list among them) are applied after the session's, so an agent
// that allows the shell would otherwise have it at none. Only "ask" and "deny"
// are repeated, so no agent gains a tool. It changes nothing unless env is a
// restricted session's.
func OpenCodeHoldAgents(env []string, configPath string) ([]string, error) {
	if configPath == "" || !slices.Contains(env, vendor.OpenCodeProjectOff[0]) {
		return nil, nil
	}
	names, err := vendor.OpenCodeAgentNames(configPath)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	return withContent(env, nil, func(doc map[string]any) {
		rules := refusals(doc["permission"])
		if len(rules) == 0 {
			return
		}
		agents, _ := doc["agent"].(map[string]any)
		if agents == nil {
			agents = map[string]any{}
		}
		for _, name := range names {
			agent, _ := agents[name].(map[string]any)
			if agent == nil {
				agent = map[string]any{}
			}
			agent["permission"] = rules
			agents[name] = agent
		}
		doc["agent"] = agents
	})
}

// refusals is the "ask" and "deny" entries of a permission block.
func refusals(block any) map[string]any {
	rules, _ := block.(map[string]any)
	out := map[string]any{}
	for key, v := range rules {
		switch v := v.(type) {
		case string:
			if v != "allow" {
				out[key] = v
			}
		case map[string]any:
			if kept := refusals(v); len(kept) > 0 {
				out[key] = kept
			}
		}
	}
	return out
}

// withContent returns add plus env's effective OPENCODE_CONFIG_CONTENT as
// change left it.
func withContent(env, add []string, change func(map[string]any)) ([]string, error) {
	doc := map[string]any{}
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], ConfigContentEnv+"="); ok {
			if strings.TrimSpace(v) != "" {
				if err := json.Unmarshal([]byte(v), &doc); err != nil {
					return nil, fmt.Errorf("your %s is not a JSON object: %w", ConfigContentEnv, err)
				}
			}
			break
		}
	}
	change(doc)
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return append(add, ConfigContentEnv+"="+string(b)), nil
}

// agentsFiles lists the AGENTS.md files from the repository root down to dir,
// or dir's own when it is in no repository.
func agentsFiles(dir string) []string {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	var found []string
	for d := dir; ; d = filepath.Dir(d) {
		f := filepath.Join(d, "AGENTS.md")
		if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() {
			found = append(found, f)
		}
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			slices.Reverse(found)
			return found
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	// No repository: only dir's own.
	if own := filepath.Join(dir, "AGENTS.md"); slices.Contains(found, own) {
		return []string{own}
	}
	return nil
}
