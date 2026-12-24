package delegation

import (
	"slices"
	"strings"
	"testing"
)

func TestResolveContext(t *testing.T) {
	oc := func(limit string) []string {
		return []string{`OPENCODE_CONFIG_CONTENT={"providers":{"p":{"models":{"m/x":{"limit":{"input":` + limit + `}}}}}}`}
	}
	cases := []struct {
		name            string
		req             ContextRequest
		args, env       []string
		notice, refused string
	}{
		{name: "nobody chooses", req: ContextRequest{Vendor: "claude"}},
		{name: "claude", req: ContextRequest{Vendor: "claude", Chosen: "small"}, args: []string{"--autocompact", "100000"}},
		{name: "chosen over default", req: ContextRequest{Vendor: "claude", Chosen: "large", Default: "small"}, args: []string{"--autocompact", "400000"}},
		{name: "codex default", req: ContextRequest{Vendor: "codex", Default: "medium"}, args: []string{"-c", "model_auto_compact_token_limit=200000"}},
		{name: "opencode, variant removed", req: ContextRequest{Vendor: "opencode", Chosen: "small", Model: "p/m/x#high"}, env: oc("117648")},
		{name: "opencode large", req: ContextRequest{Vendor: "opencode", Chosen: "large", Model: "p/m/x"}, env: oc("470589")},
		{name: "opencode keeps a lower limit", req: ContextRequest{Vendor: "opencode", Chosen: "large", Model: "p/m/x",
			OpencodeConfig: `{"providers":{"p":{"models":{"m/x":{"limit":{"input":50000}}}}}}`}, env: oc("50000")},
		{name: "opencode, no model", req: ContextRequest{Vendor: "opencode", Chosen: "small"}, refused: "--model provider/model"},
		{name: "opencode default, no model", req: ContextRequest{Vendor: "opencode", Default: "small"}, notice: "default_context small is not applied"},
		{name: "copilot", req: ContextRequest{Vendor: "copilot", Chosen: "small"}, refused: "Copilot CLI"},
		{name: "cursor", req: ContextRequest{Vendor: "cursor", Chosen: "small"}, refused: "cursor has no setting"},
		{name: "cursor default", req: ContextRequest{Vendor: "cursor", Default: "medium"}, notice: "default_context medium is not applied"},
		{name: "claude by hand", req: ContextRequest{Vendor: "claude", Chosen: "small", Args: []string{"--autocompact=5"}}, refused: "--autocompact"},
		{name: "claude by hand beats default", req: ContextRequest{Vendor: "claude", Default: "small", Args: []string{"--autocompact", "5"}}},
		{name: "codex -c by hand", req: ContextRequest{Vendor: "codex", Chosen: "small", Args: []string{"-c", "model_auto_compact_token_limit=5"}}, refused: "model_auto_compact_token_limit"},
		{name: "codex --config= by hand", req: ContextRequest{Vendor: "codex", Chosen: "small", Args: []string{"--config=model_auto_compact_token_limit=5"}}, refused: "model_auto_compact_token_limit"},
		{name: "codex -c= by hand beats default", req: ContextRequest{Vendor: "codex", Default: "small", Args: []string{"-c=model_auto_compact_token_limit=5"}}},
		{name: "codex other key", req: ContextRequest{Vendor: "codex", Chosen: "small", Args: []string{"-c", "model=x"}}, args: []string{"-c", "model_auto_compact_token_limit=100000"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			set, notice, err := ResolveContext(tc.req)
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("err = %v, want %q", err, tc.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(set.Args, tc.args) || !slices.Equal(set.Env, tc.env) {
				t.Errorf("got %q %q, want %q %q", set.Args, set.Env, tc.args, tc.env)
			}
			if (tc.notice == "") != (notice == "") || !strings.Contains(notice, tc.notice) || strings.Contains(notice, "\n") {
				t.Errorf("notice = %q, want %q on one line", notice, tc.notice)
			}
		})
	}
}

func TestContextOpencodeModelLimit(t *testing.T) {
	for _, c := range []struct {
		own  int
		want string
	}{{168000, `"input":168000`}, {922000, `"input":235295`}, {0, `"input":235295`}} {
		asked := ""
		set, _, err := ResolveContext(ContextRequest{Vendor: "opencode", Chosen: "medium", Model: "p/m#high",
			ModelLimit: func(m string) int { asked = m; return c.own }})
		if err != nil {
			t.Fatal(err)
		}
		if asked != "p/m" || !strings.Contains(set.Env[0], c.want) {
			t.Errorf("own %d: asked %q, env %v, want %s", c.own, asked, set.Env, c.want)
		}
	}
}

// What `ynh vendors` says takes a level is what VendorContext gives one.
func TestSupportsContext(t *testing.T) {
	for _, v := range []string{"claude", "codex", "opencode", "copilot", "cursor"} {
		_, err := VendorContext(v, "small", "p/m", "", 0)
		if got := SupportsContext(v); got != (err == nil) {
			t.Errorf("SupportsContext(%q) = %v, VendorContext err = %v", v, got, err)
		}
	}
}
