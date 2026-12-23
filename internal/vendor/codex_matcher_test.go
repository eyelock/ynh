package vendor

import (
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

// The expectations are what the Rust regex crate 1.12.3 says, which Codex
// (rust-v0.177.1) compiles a matcher with.
func TestValidateCodexMatcher(t *testing.T) {
	accepted := []string{
		"", "*", "Bash", "Edit|Write", "mcp__.*__write.*", "^Bash$", "a**", "()*",
		"(?i)bash", "(?:Edit|Write)File", "(?P<tool>Bash)", "(?<tool>Bash)",
		"(?x) Bash # the shell", "a{2,}", "a{ 2 , 3 }", `\bBash\b`, `\<Bash\>`,
		`\b{start}Bash`, `\.\-\/`, `\x41\u0042\U00000043\x{44}`, `\pL\p{Greek}\p{sc=Latin}`,
		"[[:alpha:]]", "[a-z&&[^aeiou]]", "[]a]", "[-a]", "[a-]", "a}", "a]",
	}
	for _, m := range accepted {
		if err := validateCodexMatcher(m); err != nil {
			t.Errorf("validateCodexMatcher(%q) = %v, want accepted", m, err)
		}
	}

	refused := []string{
		"^(?!Read).*", "(?=a)", "(?<=a)b", "(?<!a)b", `(a)\1`,
		// Go's regexp accepts these; Rust does not.
		"a{,5}", "a{", `\Qa\E`, `\01`, "[[]", "(?)",
		"(", "a)", "[", "[z-a]", "*a", "a|*", "(?i)*", "a{3,1}", `\`, `\k`,
		`\p{Nope}`, `[\b]`, "(?P<n>a)(?P<n>b)", "(?q)a", "(?-u).",
	}
	for _, m := range refused {
		if err := validateCodexMatcher(m); err == nil {
			t.Errorf("validateCodexMatcher(%q) accepted it", m)
		}
	}
}

func TestCodexHookConfigRefusesUnparseableMatcher(t *testing.T) {
	c := &Codex{}
	generators := map[string]func(map[string][]plugin.HookEntry) (map[string][]byte, error){
		"session": c.GenerateHookConfig,
		"plugin":  c.GeneratePluginHookConfig,
	}
	const matcher = "^(?!Read).*"
	for name, generate := range generators {
		for _, event := range []string{"before_tool", "after_tool", "on_session_start", "on_session_end"} {
			_, err := generate(map[string][]plugin.HookEntry{event: {{Matcher: matcher, Command: "guard"}}})
			if err == nil {
				t.Errorf("%s %s: no error", name, event)
				continue
			}
			for _, want := range []string{`"` + matcher + `"`, event, "look-around"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%s %s: error %q does not name %q", name, event, err, want)
				}
			}
		}
		// Codex ignores a matcher on these, so there is nothing to refuse.
		for _, event := range []string{"before_prompt", "on_stop"} {
			if _, err := generate(map[string][]plugin.HookEntry{event: {{Matcher: matcher, Command: "guard"}}}); err != nil {
				t.Errorf("%s %s: %v", name, event, err)
			}
		}
	}
}

func TestHookWarningsNameUnparseableCodexMatcher(t *testing.T) {
	hooks := map[string][]plugin.HookEntry{
		"before_tool": {{Matcher: "(?=a)", Command: "guard"}, {Matcher: "Bash", Command: "guard"}},
		"on_stop":     {{Matcher: "(?=a)", Command: "guard"}},
	}
	got := HookWarnings("codex", hooks)
	if len(got) != 1 || !strings.Contains(got[0].Message, `"(?=a)" on before_tool`) {
		t.Errorf("codex warnings = %+v, want one naming the before_tool matcher", got)
	}
	for _, w := range HookWarnings("claude", hooks) {
		if strings.Contains(w.Message, "cannot be parsed") {
			t.Errorf("claude warned: %s", w.Message)
		}
	}
}
