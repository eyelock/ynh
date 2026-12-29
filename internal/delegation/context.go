package delegation

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

// A context level is where a session compacts (ynh #1352). It does not change
// the model's context window: a level that does not fit the window leaves the
// vendor's own limit in charge. When nobody chooses one, ynh passes nothing.
//
//	level    tokens   claude          codex                                 opencode                          copilot  cursor
//	small    300000   --autocompact   -c model_auto_compact_token_limit=    the model's limit.input in        cannot   cannot
//	medium   500000   <tokens>        <tokens>                              OPENCODE_CONFIG_CONTENT
//	large    700000
var contextTokens = map[string]int{"small": 300_000, "medium": 500_000, "large": 700_000}

// ContextLevels are the values --context and default_context take.
var ContextLevels = []string{"small", "medium", "large"}

// ClaudeCompactWindowEnv beats --autocompact, so ynh leaves an inherited one
// out of the vendor's environment when a level applies.
const ClaudeCompactWindowEnv = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"

// IsContextLevel reports whether v is a context level.
func IsContextLevel(v string) bool { return slices.Contains(ContextLevels, v) }

// SupportsContext reports whether vendor takes a context level. OpenCode takes
// one only for a session whose model ynh knows.
func SupportsContext(vendor string) bool {
	return vendor == "claude" || vendor == "codex" || vendor == "opencode"
}

// ContextFromEnv carries the source of the --context a delegate's ynh run was
// given, so a delegate_default stays a default there and never refuses.
const ContextFromEnv = "YNH_CONTEXT_FROM"

// DelegateContext reports whether a delegate on vendor, started on model, is
// given the level, which came from from (a From word). A level the call or the
// entry chose that the vendor cannot take is an error; the delegate's own
// default is not, and is reported as not applied.
func DelegateContext(vendor, level, from, model string) (bool, error) {
	if level == "" {
		return false, nil
	}
	if err := CheckContext(level); err != nil {
		return false, err
	}
	if _, err := VendorContext(vendor, level, model, "", 0); err != nil {
		if from == FromDelegateDefault {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// CheckContext reports a value that is not a context level. Empty is accepted.
func CheckContext(v string) error {
	if v == "" || IsContextLevel(v) {
		return nil
	}
	return fmt.Errorf("%q is not a context level; use %s", v, strings.Join(ContextLevels, ", "))
}

// OpenCode compacts when a session reaches its model's input window less a
// buffer of 15%, and at least 16k, so the window is set that much above the
// level. OpenCode itself takes the smaller of this and the model's context.
const (
	opencodeBufferShare = 0.15
	opencodeBufferMin   = 16_000
)

func opencodeInputLimit(tokens int) int {
	return max(int(math.Ceil(float64(tokens)/(1-opencodeBufferShare))), tokens+opencodeBufferMin)
}

// ContextSetting is what a vendor is given for a level: arguments, and
// "NAME=value" variables. OPENCODE_CONFIG_CONTENT is to be merged, not set.
type ContextSetting struct {
	Args []string
	Env  []string
}

// VendorContext maps a level onto a vendor. model is the model the session is
// started on, or empty when ynh does not know it; opencodeConfig is the
// OPENCODE_CONFIG_CONTENT the vendor would otherwise get, and modelLimit the
// input limit OpenCode already holds for the model (0 when not known): a lower
// limit in either is kept. A vendor that cannot take a level is an error
// that says why and what to do instead.
func VendorContext(vendor, level, model, opencodeConfig string, modelLimit int) (ContextSetting, error) {
	tokens, ok := contextTokens[level]
	if !ok {
		return ContextSetting{}, CheckContext(level)
	}
	switch vendor {
	case "claude":
		return ContextSetting{Args: []string{"--autocompact", fmt.Sprint(tokens)}}, nil
	case "codex":
		return ContextSetting{Args: []string{"-c", fmt.Sprintf("model_auto_compact_token_limit=%d", tokens)}}, nil
	case "opencode":
		return opencodeContext(level, tokens, model, opencodeConfig, modelLimit)
	case "copilot":
		return ContextSetting{}, fmt.Errorf("context %q cannot be honoured: Copilot CLI sets compaction as a share of a window ynh does not know; "+
			"run without a context level, or use claude, codex or opencode", level)
	}
	return ContextSetting{}, fmt.Errorf("context %q cannot be honoured: %s has no setting for where a session compacts; "+
		"run without a context level, or use claude, codex or opencode", level, vendor)
}

func opencodeContext(level string, tokens int, model, config string, modelLimit int) (ContextSetting, error) {
	model, _, _ = strings.Cut(model, "#")
	provider, id, ok := strings.Cut(model, "/")
	if !ok || provider == "" || id == "" {
		return ContextSetting{}, fmt.Errorf("context %q cannot be honoured: OpenCode sets compaction on a model, and ynh does not know which this session runs; "+
			"name it with --model provider/model, or run without a context level", level)
	}
	limit := opencodeInputLimit(tokens)
	if modelLimit > 0 {
		limit = min(limit, modelLimit)
	}
	var doc struct {
		Providers map[string]struct {
			Models map[string]struct {
				Limit struct {
					Input int `json:"input"`
				} `json:"limit"`
			} `json:"models"`
		} `json:"providers"`
	}
	// A config that is not an object is reported by the merge that follows.
	if json.Unmarshal([]byte(config), &doc) == nil {
		if own := doc.Providers[provider].Models[id].Limit.Input; own > 0 {
			limit = min(limit, own)
		}
	}
	b, err := json.Marshal(map[string]any{"providers": map[string]any{provider: map[string]any{
		"models": map[string]any{id: map[string]any{"limit": map[string]any{"input": limit}}}}}})
	if err != nil {
		return ContextSetting{}, err
	}
	return ContextSetting{Env: []string{"OPENCODE_CONFIG_CONTENT=" + string(b)}}, nil
}

// contextByHand names the vendor's own compaction setting among args, or "".
func contextByHand(vendor string, args []string) string {
	const codexKey = "model_auto_compact_token_limit"
	for i, a := range args {
		if a == "--" {
			break
		}
		switch vendor {
		case "claude":
			if a == "--autocompact" || strings.HasPrefix(a, "--autocompact=") {
				return "--autocompact"
			}
		case "codex":
			flag, value, joined := strings.Cut(a, "=")
			switch {
			case flag == "-c" || flag == "--config":
				if !joined && i+1 < len(args) {
					value = args[i+1]
				}
			case strings.HasPrefix(a, "-c"):
				value = strings.TrimPrefix(a, "-c")
			default:
				continue
			}
			if key, _, _ := strings.Cut(value, "="); strings.TrimSpace(key) == codexKey {
				return "-c " + codexKey
			}
		}
	}
	return ""
}

// ContextRequest is one run's context level and where it goes.
type ContextRequest struct {
	Vendor string
	// Chosen is the level the run named (--context); Default the harness's
	// default_context, used when Chosen is empty.
	Chosen, Default string
	Model           string
	Args            []string // the vendor arguments given by hand
	// InteractiveResume is true when the run continues a session in the
	// vendor's interactive screen, where OpenCode cannot take a level.
	InteractiveResume bool
	OpencodeConfig    string
	// ModelLimit reads the input limit OpenCode holds for a provider/model,
	// 0 when not known. It is asked only when an OpenCode level applies.
	ModelLimit func(model string) int
}

// ResolveContext is what the vendor is given for a run. A chosen level the
// vendor cannot take, or one beside the vendor's own setting, is an error. A
// default gives way to the vendor's own setting, and where the vendor cannot
// take it, returns the line that says so.
func ResolveContext(r ContextRequest) (set ContextSetting, notice string, err error) {
	level, chosen := r.Chosen, r.Chosen != ""
	if !chosen {
		level = r.Default
	}
	if level == "" {
		return ContextSetting{}, "", nil
	}
	if own := contextByHand(r.Vendor, r.Args); own != "" {
		if chosen {
			return ContextSetting{}, "", fmt.Errorf("--context %s and %s both say where the session compacts; give one of them", level, own)
		}
		return ContextSetting{}, "", nil
	}
	if r.Vendor == "opencode" && r.InteractiveResume {
		// Naming a model would not help: it is refused on such a resume.
		err = fmt.Errorf("context %q cannot be honoured on a session resumed interactively: OpenCode sets compaction on a model, "+
			"and the session keeps its own, which ynh does not know; "+
			"resume one-shot with --model provider/model and a prompt, or run without a context level", level)
	} else {
		own := 0
		if model, _, _ := strings.Cut(r.Model, "#"); r.Vendor == "opencode" && r.ModelLimit != nil && strings.Contains(model, "/") {
			own = r.ModelLimit(model)
		}
		set, err = VendorContext(r.Vendor, level, r.Model, r.OpencodeConfig, own)
	}
	if err != nil && !chosen {
		return ContextSetting{}, fmt.Sprintf("ynh: default_context %s is not applied: %v", level, err), nil
	}
	return set, "", err
}
