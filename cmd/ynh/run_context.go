package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/permission"
	"github.com/eyelock/ynh/internal/vendor"
)

// contextLimitEnv names the OpenCode model whose input limit ynh added to
// OPENCODE_CONFIG_CONTENT for this session, and the limit it had before, so a
// ynh run started from inside the session (a delegate) takes it out again.
const contextLimitEnv = "YNH_CONTEXT_LIMIT"

// claudeWindowEnv keeps the CLAUDE_CODE_AUTO_COMPACT_WINDOW ynh took out for
// its own session, so a ynh run started from inside it (a delegate) has it back.
const claudeWindowEnv = "YNH_CLAUDE_COMPACT_WINDOW"

// opencodeModelLimit is a variable so tests never run the real binary.
var opencodeModelLimit = vendor.OpencodeInputLimit

// applyContext puts a run's context level into the vendor's arguments and
// environment, and returns the arguments.
func applyContext(req delegation.ContextRequest) ([]string, error) {
	req.Model = lastModelArg(req.Args)
	req.OpencodeConfig = os.Getenv(permission.ConfigContentEnv)
	req.ModelLimit = func(model string) int {
		dir, err := os.Getwd()
		limit := 0
		if err == nil {
			limit, err = opencodeModelLimit(os.Environ(), dir, model)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "ynh: could not read OpenCode's input limit for %s, so the context level may be set above it: %v\n", model, err)
		}
		return limit
	}
	set, notice, err := delegation.ResolveContext(req)
	if err != nil {
		return nil, err
	}
	if notice != "" {
		fmt.Fprintln(os.Stderr, notice)
	}
	if req.Vendor == "claude" && len(set.Args) > 0 {
		if v, ok := os.LookupEnv(delegation.ClaudeCompactWindowEnv); ok {
			if err := os.Setenv(claudeWindowEnv, v); err != nil {
				return nil, err
			}
		}
		if err := os.Unsetenv(delegation.ClaudeCompactWindowEnv); err != nil {
			return nil, err
		}
	}
	if len(set.Env) > 0 {
		env, err := permission.MergeEnv(os.Environ(), set.Env)
		if err != nil {
			return nil, err
		}
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, permission.ConfigContentEnv+"="); ok {
				if err := os.Setenv(permission.ConfigContentEnv, v); err != nil {
					return nil, err
				}
			}
		}
		model, _, _ := strings.Cut(req.Model, "#")
		prior, _ := opencodeInput(req.OpencodeConfig, model, nil)
		if err := os.Setenv(contextLimitEnv, fmt.Sprintf("%s|%s", model, prior)); err != nil {
			return nil, err
		}
	}
	return append(set.Args, req.Args...), nil
}

// dropInheritedContext undoes what a parent ynh run did to the environment for
// its own session: it takes out the input limit it added and puts back the
// Claude Code window it removed.
func dropInheritedContext() error {
	if v, ok := os.LookupEnv(claudeWindowEnv); ok {
		if _, set := os.LookupEnv(delegation.ClaudeCompactWindowEnv); !set {
			if err := os.Setenv(delegation.ClaudeCompactWindowEnv, v); err != nil {
				return err
			}
		}
		if err := os.Unsetenv(claudeWindowEnv); err != nil {
			return err
		}
	}
	v, ok := os.LookupEnv(contextLimitEnv)
	if !ok {
		return nil
	}
	if i := strings.LastIndex(v, "|"); i >= 0 {
		prior := json.RawMessage(v[i+1:])
		if _, content := opencodeInput(os.Getenv(permission.ConfigContentEnv), v[:i], &prior); content != "" {
			if err := os.Setenv(permission.ConfigContentEnv, content); err != nil {
				return err
			}
		}
	}
	return os.Unsetenv(contextLimitEnv)
}

// opencodeInput is the input limit config holds for model (provider/model), as
// JSON, or "". With set, the limit is replaced by it (removed when empty) and
// the new config returned; content is "" when config does not hold the model.
func opencodeInput(config, model string, set *json.RawMessage) (limit, content string) {
	provider, id, _ := strings.Cut(model, "/")
	var doc map[string]any
	if json.Unmarshal([]byte(config), &doc) != nil {
		return "", ""
	}
	node := doc
	for _, key := range []string{"providers", provider, "models", id, "limit"} {
		next, ok := node[key].(map[string]any)
		if !ok {
			return "", ""
		}
		node = next
	}
	if v, ok := node["input"]; ok {
		b, _ := json.Marshal(v)
		limit = string(b)
	}
	if set == nil {
		return limit, ""
	}
	if len(*set) == 0 {
		delete(node, "input")
	} else {
		node["input"] = *set
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return limit, ""
	}
	return limit, string(b)
}

// lastModelArg is the model the vendor arguments name last, or "".
func lastModelArg(args []string) (model string) {
	for i, a := range args {
		if a == "--" {
			break
		}
		flag, value, joined := strings.Cut(a, "=")
		if flag != "--model" && flag != "-m" {
			continue
		}
		if !joined && i+1 < len(args) {
			value = args[i+1]
		}
		model = value
	}
	return model
}
