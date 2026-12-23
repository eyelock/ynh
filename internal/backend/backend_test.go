package backend

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
)

func TestParseSpec(t *testing.T) {
	tests := []struct {
		spec string
		want Spec
	}{
		{"claude", Spec{Vendor: "claude"}},
		{"ollama/claude", Spec{Backend: "ollama", Vendor: "claude"}},
		{"ollama/claude/qwen3", Spec{Backend: "ollama", Vendor: "claude", Model: "qwen3"}},
		{"ollama/claude/org/model:tag", Spec{Backend: "ollama", Vendor: "claude", Model: "org/model:tag"}},
		{"", Spec{Vendor: ""}}, // single empty segment, not an error at this layer
	}

	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			got, err := ParseSpec(tt.spec)
			if err != nil {
				t.Fatalf("ParseSpec(%q) failed: %v", tt.spec, err)
			}
			if got != tt.want {
				t.Errorf("ParseSpec(%q) = %+v, want %+v", tt.spec, got, tt.want)
			}
		})
	}
}

func TestLookup(t *testing.T) {
	cfg := &config.Config{
		Backends: map[string]config.BackendDef{
			"ollama": {
				Type: "ollama",
				Vendors: map[string]config.BackendConnection{
					"claude": {BaseURL: "http://localhost:11434", AuthToken: "ollama"},
				},
			},
		},
	}

	t.Run("found", func(t *testing.T) {
		conn, err := Lookup(cfg, Spec{Backend: "ollama", Vendor: "claude"})
		if err != nil {
			t.Fatalf("Lookup failed: %v", err)
		}
		if conn.BaseURL != "http://localhost:11434" {
			t.Errorf("BaseURL = %q", conn.BaseURL)
		}
	})

	t.Run("unknown backend", func(t *testing.T) {
		if _, err := Lookup(cfg, Spec{Backend: "does-not-exist", Vendor: "claude"}); err == nil {
			t.Fatal("expected error for unknown backend")
		}
	})

	// The backend names come from a config map, so the list in the error
	// must be sorted or it changes order between calls (#520).
	t.Run("unknown backend lists names sorted", func(t *testing.T) {
		multi := &config.Config{Backends: map[string]config.BackendDef{
			"zeta": {}, "alpha": {}, "mu": {}, "beta": {}, "omega": {},
		}}
		want := `unknown backend "nope" (available: [alpha beta mu omega zeta])`
		for range 50 {
			_, err := Lookup(multi, Spec{Backend: "nope", Vendor: "claude"})
			if err == nil {
				t.Fatal("expected error for unknown backend")
			}
			if err.Error() != want {
				t.Fatalf("Lookup error = %q, want %q", err.Error(), want)
			}
		}
	})

	t.Run("unknown vendor for known backend", func(t *testing.T) {
		if _, err := Lookup(cfg, Spec{Backend: "ollama", Vendor: "codex"}); err == nil {
			t.Fatal("expected error for backend with no config for this vendor")
		}
	})
}

func TestOllamaOrigin(t *testing.T) {
	tests := []struct {
		baseURL string
		want    string
	}{
		{"http://localhost:11434", "http://localhost:11434"},
		{"http://localhost:11434/", "http://localhost:11434"},
		{"http://localhost:11434/v1/", "http://localhost:11434"},
		{"http://localhost:11434/v1", "http://localhost:11434"},
	}
	for _, tt := range tests {
		if got := ollamaOrigin(tt.baseURL); got != tt.want {
			t.Errorf("ollamaOrigin(%q) = %q, want %q", tt.baseURL, got, tt.want)
		}
	}
}

func TestListModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"qwen3:latest"},{"name":"gpt-oss:120b"}]}`))
	}))
	defer server.Close()

	cfg := &config.Config{
		Backends: map[string]config.BackendDef{
			"ollama": {
				Type: "ollama",
				Vendors: map[string]config.BackendConnection{
					"claude": {BaseURL: server.URL},
					"codex":  {BaseURL: server.URL + "/v1/"},
				},
			},
			"untyped": {
				Vendors: map[string]config.BackendConnection{
					"claude": {BaseURL: server.URL},
				},
			},
		},
	}

	t.Run("lists and sorts models", func(t *testing.T) {
		models, err := ListModels(cfg, "ollama")
		if err != nil {
			t.Fatalf("ListModels failed: %v", err)
		}
		want := []string{"gpt-oss:120b", "qwen3:latest"}
		if strings.Join(models, ",") != strings.Join(want, ",") {
			t.Errorf("models = %v, want %v", models, want)
		}
	})

	t.Run("unrecognized type errors", func(t *testing.T) {
		if _, err := ListModels(cfg, "untyped"); err == nil {
			t.Fatal("expected error for backend with no recognized type")
		}
	})

	t.Run("unknown backend errors", func(t *testing.T) {
		if _, err := ListModels(cfg, "does-not-exist"); err == nil {
			t.Fatal("expected error for unknown backend")
		}
	})
}

func TestApplyClaude(t *testing.T) {
	t.Setenv("ANTHROPIC_BASE_URL", "")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "should-be-cleared")

	conn := config.BackendConnection{
		BaseURL:   "http://localhost:11434",
		AuthToken: "ollama",
		Env:       map[string]string{"EXTRA_VAR": "extra-value"},
	}

	args, err := Apply("claude", "ollama", conn, "qwen3")
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	if len(args) != 0 {
		t.Errorf("args = %v, want none — model must travel via ANTHROPIC_MODEL, not a CLI flag", args)
	}

	if v := os.Getenv("ANTHROPIC_BASE_URL"); v != "http://localhost:11434" {
		t.Errorf("ANTHROPIC_BASE_URL = %q", v)
	}
	if v := os.Getenv("ANTHROPIC_AUTH_TOKEN"); v != "ollama" {
		t.Errorf("ANTHROPIC_AUTH_TOKEN = %q", v)
	}
	if v := os.Getenv("ANTHROPIC_API_KEY"); v != "" {
		t.Errorf("ANTHROPIC_API_KEY = %q, want cleared", v)
	}
	if v := os.Getenv("ANTHROPIC_MODEL"); v != "qwen3" {
		t.Errorf("ANTHROPIC_MODEL = %q, want %q", v, "qwen3")
	}
	if v := os.Getenv("EXTRA_VAR"); v != "extra-value" {
		t.Errorf("EXTRA_VAR = %q", v)
	}
}

func TestApplyClaudeNoModel(t *testing.T) {
	conn := config.BackendConnection{BaseURL: "http://localhost:11434", AuthToken: "ollama"}
	args, err := Apply("claude", "ollama", conn, "")
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if len(args) != 0 {
		t.Errorf("args = %v, want none when model is unset", args)
	}
}

func TestApplyCodexWritesConfigToml(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	conn := config.BackendConnection{BaseURL: "http://localhost:11434/v1/"}

	args, err := Apply("codex", "ollama", conn, "gpt-oss:120b")
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	wantArgs := []string{"-c", "model_provider=ynh-ollama", "-c", "model=gpt-oss:120b"}
	if strings.Join(args, " ") != strings.Join(wantArgs, " ") {
		t.Errorf("args = %v, want %v", args, wantArgs)
	}

	data, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		t.Fatalf("reading config.toml: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "[model_providers.ynh-ollama]") {
		t.Errorf("config.toml missing provider section:\n%s", content)
	}
	if !strings.Contains(content, `base_url = "http://localhost:11434/v1/"`) {
		t.Errorf("config.toml missing base_url:\n%s", content)
	}
	if !strings.Contains(content, `wire_api = "responses"`) {
		t.Errorf("config.toml missing wire_api:\n%s", content)
	}
}

func TestApplyCodexIsIdempotentAndPreservesOtherContent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	configPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	preexisting := "profile = \"default\"\n\n[model_providers.other]\nname = \"other\"\nbase_url = \"https://example.com\"\n"
	if err := os.WriteFile(configPath, []byte(preexisting), 0o644); err != nil {
		t.Fatal(err)
	}

	conn := config.BackendConnection{BaseURL: "http://localhost:11434/v1/"}
	if _, err := Apply("codex", "ollama", conn, "qwen3"); err != nil {
		t.Fatalf("first Apply failed: %v", err)
	}
	if _, err := Apply("codex", "ollama", conn, "gpt-oss:120b"); err != nil {
		t.Fatalf("second Apply failed: %v", err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("reading config.toml: %v", err)
	}
	content := string(data)

	if strings.Count(content, "[model_providers.ynh-ollama]") != 1 {
		t.Errorf("expected exactly one ynh-ollama section, got:\n%s", content)
	}
	if !strings.Contains(content, "[model_providers.other]") {
		t.Errorf("pre-existing provider section was lost:\n%s", content)
	}
	if !strings.Contains(content, "profile = \"default\"") {
		t.Errorf("pre-existing top-level content was lost:\n%s", content)
	}
	if !strings.Contains(content, `base_url = "https://example.com"`) {
		t.Errorf("other provider's base_url was clobbered:\n%s", content)
	}
}

func TestApplyCodexNeverWritesReservedProvider(t *testing.T) {
	for _, name := range []string{"amazon-bedrock", "lmstudio", "ollama", "openai"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)

			args, err := Apply("codex", name, config.BackendConnection{BaseURL: "http://localhost:1/v1/"}, "")
			if err != nil {
				t.Fatalf("Apply failed: %v", err)
			}
			if want := "-c model_provider=ynh-" + name; strings.Join(args, " ") != want {
				t.Errorf("args = %v, want %s", args, want)
			}
			data, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
			if err != nil {
				t.Fatalf("reading config.toml: %v", err)
			}
			if strings.Contains(string(data), "[model_providers."+name+"]") {
				t.Errorf("reserved provider written:\n%s", data)
			}
		})
	}
}

func TestApplyCodexRemovesReservedEntryYnhWrote(t *testing.T) {
	stale := func(name string) string {
		return "[model_providers." + name + "]\nname = \"" + name + "\"\nbase_url = \"http://localhost:11434/v1/\"\nwire_api = \"responses\"\n"
	}
	own := "[model_providers.openai]\nname = \"openai\"\nbase_url = \"https://example.com\"\nwire_api = \"responses\"\nenv_key = \"MY_KEY\"\n"
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := "profile = \"default\"\n\n" + stale("ollama") + "\n" + own + "\n" + stale("lmstudio")
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	// A different backend still repairs: the stale entries stop Codex whichever
	// provider the run selects.
	if _, err := Apply("codex", "local", config.BackendConnection{BaseURL: "http://localhost:1/v1/"}, ""); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading config.toml: %v", err)
	}
	content := string(data)
	for _, gone := range []string{"[model_providers.ollama]", "[model_providers.lmstudio]"} {
		if strings.Contains(content, gone) {
			t.Errorf("%s was not removed:\n%s", gone, content)
		}
	}
	for _, kept := range []string{"profile = \"default\"", own, "[model_providers.local]"} {
		if !strings.Contains(content, kept) {
			t.Errorf("lost %q:\n%s", kept, content)
		}
	}
}

func TestApplyUnsupportedVendorErrors(t *testing.T) {
	_, err := Apply("cursor", "ollama", config.BackendConnection{}, "")
	if err == nil {
		t.Fatal("expected error for unsupported vendor")
	}
}

// A backend server is a third party: ynh's one HTTP call carries no trace
// context, even when ynh itself runs inside a trace (ynr ADR-006, rule 4).
func TestListModels_SendsNoTraceContext(t *testing.T) {
	t.Setenv("TRACEPARENT", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	t.Setenv("TRACESTATE", "vendor=value")
	var got http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer server.Close()
	cfg := &config.Config{Backends: map[string]config.BackendDef{
		"ollama": {Type: "ollama", Vendors: map[string]config.BackendConnection{"claude": {BaseURL: server.URL}}},
	}}
	if _, err := ListModels(cfg, "ollama"); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"Traceparent", "Tracestate", "Baggage"} {
		if v := got.Get(h); v != "" {
			t.Errorf("request carried %s: %q", h, v)
		}
	}
}
