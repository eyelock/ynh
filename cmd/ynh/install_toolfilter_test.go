package main

import (
	"os"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
)

// Install refuses the tool filters ynh treats as invalid, and leaves nothing.
func TestInstall_RefusesInvalidToolFilter(t *testing.T) {
	server := func(tools string) string {
		return `"mcp_servers":{"m":{"command":"c","tools":` + tools + `}}`
	}
	for name, tc := range map[string]struct{ body, want string }{
		"overlap":        {server(`{"allow":["x"],"deny":["x"]}`), "both tools.allow and tools.deny"},
		"empty allow":    {server(`{"allow":[""]}`), "tools.allow holds an empty tool name"},
		"empty deny":     {server(`{"deny":[""]}`), "tools.deny holds an empty tool name"},
		"empty top deny": {`"tools":{"deny":[""]}`, "tools.deny holds an empty tool name"},
		"in a profile": {`"profiles":{"p":{` + server(`{"allow":["x"],"deny":["x"]}`) + `}}`,
			`profile "p": mcp_servers.m`},
	} {
		t.Run(name, func(t *testing.T) {
			fakeHome(t)
			src := t.TempDir()
			if err := writePluginJSONFile(src, []byte(`{"name":"hh","version":"0.1.0",`+tc.body+`}`)); err != nil {
				t.Fatal(err)
			}
			err := cmdInstall([]string{src})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want a refusal naming %q, got %v", tc.want, err)
			}
			if _, serr := os.Stat(harness.InstalledDirByID("local/hh")); !os.IsNotExist(serr) {
				t.Errorf("a refused install must leave no install folder (stat: %v)", serr)
			}
			if list, _ := harness.ListAll(); len(list) != 0 {
				t.Errorf("nothing should be installed, got %v", list)
			}
		})
	}
}
