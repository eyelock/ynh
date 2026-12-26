package vendor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// OpenCode 2.5.1 takes --model on `run` and `mini`, but its interactive root
// command exits with "Unrecognized flag: --model" (ynh #1368). The interactive
// launch therefore names the model with the `model` key of
// OPENCODE_CONFIG_CONTENT, the highest-precedence config, for that launch only.
// CONFIRMED by hand against v2.5.1: a new session starts on it, "#variant"
// included. Two cases OpenCode gets wrong in silence, so ynh refuses them: a
// model it does not list starts another one, and a resumed session keeps its own.

var (
	errOpencodeModelUnknown = errors.New("OpenCode does not list the model, and its interactive screen would start on another one instead")
	errOpencodeModelResume  = errors.New("OpenCode cannot change the model of a session resumed interactively: " +
		"leave --model out and pick it with /models, or resume one-shot with a prompt")
)

// opencodeModelsTimeout bounds `opencode models`, which starts a server.
var opencodeModelsTimeout = 60 * time.Second

// opencodeModelsProbe runs `<bin> models --standalone` in env and returns its
// output, one provider/model per line. A variable so tests never run the real
// binary.
var opencodeModelsProbe = func(bin string, env []string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), opencodeModelsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "models", "--standalone")
	cmd.Env = env
	out, err := cmd.Output()
	return string(out), err
}

// takeOpencodeModel removes --model and -m, as two arguments or joined with
// "=", from the arguments before any "--", and returns the model named last.
func takeOpencodeModel(args []string) (rest []string, model string, named bool, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(rest, args[i:]...), model, named, nil
		}
		flag, value, joined := strings.Cut(a, "=")
		if flag != "--model" && flag != "-m" {
			rest = append(rest, a)
			continue
		}
		if !joined && i+1 < len(args) {
			i++
			value = args[i]
		}
		if value == "" {
			return nil, "", false, fmt.Errorf("%s requires a value", flag)
		}
		model, named = value, true
	}
	return rest, model, named, nil
}

// ContinuesSession reports whether the arguments before any "--" name a
// session to continue: -c, --continue, -s or --session, alone or joined with
// "=". -s with an id that does not exist creates the session, which ynh cannot
// tell apart, so it counts too.
func ContinuesSession(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		switch flag, _, _ := strings.Cut(a, "="); flag {
		case "-c", "--continue", "-s", "--session":
			return true
		}
	}
	return false
}

// opencodeModelEnv returns env with model set in OPENCODE_CONFIG_CONTENT,
// keeping what it already holds, after checking that OpenCode lists the model.
func opencodeModelEnv(bin string, env []string, model string) ([]string, error) {
	const name = "OPENCODE_CONFIG_CONTENT"
	doc := map[string]json.RawMessage{}
	if existing := envValue(env, name); strings.TrimSpace(existing) != "" {
		if err := json.Unmarshal([]byte(existing), &doc); err != nil {
			return nil, fmt.Errorf("your %s is not a JSON object: %w", name, err)
		}
		if doc == nil { // "null" unmarshals without an error
			return nil, fmt.Errorf("your %s is not a JSON object: it is null", name)
		}
	}
	quoted, err := json.Marshal(model)
	if err != nil {
		return nil, err
	}
	doc["model"] = quoted
	content, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	out := slices.DeleteFunc(slices.Clone(env), func(e string) bool {
		return strings.HasPrefix(e, name+"=")
	})
	out = append(out, name+"="+string(content))

	listed, err := opencodeModelsProbe(bin, out)
	if err != nil {
		return nil, fmt.Errorf("checking the model with %s models: %w", opencodeCLI, err)
	}
	// A variant is part of the model named, not of the listed id.
	id, _, _ := strings.Cut(model, "#")
	for _, line := range strings.Split(listed, "\n") {
		if strings.TrimSpace(line) == id {
			return out, nil
		}
	}
	return nil, fmt.Errorf("%w: %q (list them with: %s models)", errOpencodeModelUnknown, model, opencodeCLI)
}
