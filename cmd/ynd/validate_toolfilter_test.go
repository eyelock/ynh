package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateHarness_RefusesInvalidToolFilter(t *testing.T) {
	server := func(tools string) string {
		return `"mcp_servers":{"m":{"command":"c","tools":` + tools + `}}`
	}
	for name, body := range map[string]string{
		"overlap":            server(`{"allow":["x"],"deny":["x"]}`),
		"overlap in profile": `"profiles":{"p":{` + server(`{"allow":["x"],"deny":["x"]}`) + `}}`,
		"empty allow":        server(`{"allow":[""]}`),
		"empty deny":         server(`{"deny":[""]}`),
		"empty top deny":     `"tools":{"deny":[""]}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			manifest := filepath.Join(dir, ".agents/harness", "plugin.json")
			writeFile(t, manifest, []byte(`{"$schema":"https://eyelock.github.io/ynh/schema/plugin.schema.json","name":"hh","version":"0.1.0",`+body+`}`))

			if err := validateHarness(dir); err == nil {
				t.Fatal("expected a validation error")
			}
			// An object entry is never explained as "want null".
			for _, issue := range lintHarnessJSON(manifest) {
				if strings.Contains(issue.Message, "want null") {
					t.Errorf("misleading line: %s", issue.Message)
				}
			}
		})
	}
}
