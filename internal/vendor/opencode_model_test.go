package vendor

import (
	"errors"
	"reflect"
	"testing"
)

func stubOpencodeModels(t *testing.T, listed string) {
	t.Helper()
	old := opencodeModelsProbe
	t.Cleanup(func() { opencodeModelsProbe = old })
	opencodeModelsProbe = func(string, []string) (string, error) { return listed, nil }
}

func TestOpenCodeInteractiveModel(t *testing.T) {
	o := &OpenCode{}
	launches := map[string]struct {
		run  func(extra []string) error
		args []string
	}{
		"no prompt": {
			func(extra []string) error { return o.LaunchInteractive(t.TempDir(), extra) },
			[]string{"opencode", "--standalone", "--auto"},
		},
		"initial prompt": {
			func(extra []string) error { return o.LaunchWithInitialPrompt(t.TempDir(), "--model", extra) },
			[]string{"opencode", "--standalone", "--prompt", "--model", "--auto"},
		},
	}
	forms := [][]string{
		{"--model", "p/m#high", "--auto"},
		{"--model=p/m#high", "--auto"},
		{"-m", "p/m#high", "--auto"},
		{"-m=p/other", "--auto", "--model=p/m#high"},
	}
	for name, l := range launches {
		for _, extra := range forms {
			call := stubOpencode(t, "opencode v2.5.1")
			stubOpencodeModels(t, "p/other\np/m\n")
			t.Setenv("OPENCODE_CONFIG_CONTENT", `{"theme":"dark","model":"p/old"}`)
			if err := l.run(extra); err != nil {
				t.Fatalf("%s %v: %v", name, extra, err)
			}
			if !reflect.DeepEqual(call.args, l.args) {
				t.Errorf("%s %v: args = %q, want %q", name, extra, call.args, l.args)
			}
			want := `{"model":"p/m#high","theme":"dark"}`
			if got := envValue(call.env, "OPENCODE_CONFIG_CONTENT"); got != want {
				t.Errorf("%s %v: config content = %s, want %s", name, extra, got, want)
			}
		}
	}
}

func TestOpenCodeInteractiveModelRefused(t *testing.T) {
	o := &OpenCode{}
	cases := []struct {
		name    string
		content string
		run     func() error
		want    error
	}{
		{"unlisted", "", func() error { return o.LaunchInteractive(t.TempDir(), []string{"--model=p/nosuch"}) }, errOpencodeModelUnknown},
		{"unlisted with prompt", "", func() error { return o.LaunchWithInitialPrompt(t.TempDir(), "go", []string{"-m", "m"}) }, errOpencodeModelUnknown},
		{"resume", "", func() error { return o.LaunchResume(t.TempDir(), "ses_1", "", false, []string{"--model=p/m"}) }, errOpencodeModelResume},
		{"resume with prompt", "", func() error { return o.LaunchResume(t.TempDir(), "", "go", true, []string{"-m", "p/m"}) }, errOpencodeModelResume},
		{"content null", "null", func() error { return o.LaunchInteractive(t.TempDir(), []string{"--model=p/m"}) }, nil},
		{"no value", "", func() error { return o.LaunchInteractive(t.TempDir(), []string{"--model"}) }, nil},
		{"content not JSON", "nope", func() error { return o.LaunchInteractive(t.TempDir(), []string{"--model=p/m"}) }, nil},
	}
	for _, flags := range [][]string{
		{"-c"}, {"--continue"}, {"-s", "ses_1"}, {"-s=ses_1"}, {"--session", "ses_1"}, {"--session=ses_1"},
	} {
		extra := append([]string{"--model=p/m"}, flags...)
		cases = append(cases, []struct {
			name    string
			content string
			run     func() error
			want    error
		}{
			{"passed through " + flags[0], "", func() error { return o.LaunchInteractive(t.TempDir(), extra) }, errOpencodeModelResume},
			{"passed through with prompt " + flags[0], "", func() error { return o.LaunchWithInitialPrompt(t.TempDir(), "go", extra) }, errOpencodeModelResume},
		}...)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := stubOpencode(t, "opencode v2.5.1")
			stubOpencodeModels(t, "p/m\n")
			t.Setenv("OPENCODE_CONFIG_CONTENT", tc.content)
			err := tc.run()
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if call.args != nil {
				t.Errorf("OpenCode was started with %q", call.args)
			}
		})
	}
}
