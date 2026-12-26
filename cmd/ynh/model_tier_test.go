package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/modeltier"
)

func TestResolveModelArgs(t *testing.T) {
	cfg := &config.Config{ModelTiers: modeltier.Table{"claude": {"deep": "user-opus"}}}
	cases := []struct {
		args, want []string
	}{
		{[]string{"--model", "fast"}, []string{"--model", "haiku"}},
		{[]string{"--verbose", "--model=deep", "x"}, []string{"--verbose", "--model=user-opus", "x"}},
		{[]string{"--model", "opus"}, []string{"--model", "opus"}},
		{[]string{"--model=claude-opus-4"}, []string{"--model=claude-opus-4"}},
		{[]string{"--max-turns", "1"}, []string{"--max-turns", "1"}},
		{nil, nil},
	}
	for _, c := range cases {
		got, err := resolveModelArgs("claude", c.args, nil, cfg)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("resolveModelArgs(%v) = %v, %v; want %v", c.args, got, err, c.want)
		}
	}
	if _, err := resolveModelArgs("cursor", []string{"--model", "fast"}, nil, cfg); err == nil || !strings.Contains(err.Error(), "cursor") {
		t.Errorf("an unmapped vendor must be refused with a reason, got %v", err)
	}
}

func TestDelegateModelTiersRefusal(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	if got, err := resolveDelegateModel("claude", "fast", nil); err != nil || got != "haiku" {
		t.Errorf("claude fast = %q, %v", got, err)
	}
	if got, err := resolveDelegateModel("copilot", "gpt-5.4", nil); err != nil || got != "gpt-5.4" {
		t.Errorf("direct value = %q, %v", got, err)
	}
	if _, err := resolveDelegateModel("copilot", "fast", nil); err == nil {
		t.Error("an unmapped vendor must be refused")
	}
}
