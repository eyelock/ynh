package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledRecordStaysInItsDirectory(t *testing.T) {
	tests := map[string]struct {
		link    string // path under the harness replaced by a link
		refused bool
	}{
		"parent directory":   {link: AgentsDir, refused: true},
		"manifest directory": {link: PluginDir, refused: true},
		"record":             {link: PluginDir + "/" + InstalledFile},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir, outside := t.TempDir(), t.TempDir()
			// elsewhere is where a write that followed the link would land.
			rel, err := filepath.Rel(filepath.FromSlash(tt.link), filepath.Join(filepath.FromSlash(PluginDir), InstalledFile))
			if err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(outside, "target")
			elsewhere := filepath.Join(target, rel)
			if err := os.MkdirAll(filepath.Dir(elsewhere), 0o755); err != nil {
				t.Fatal(err)
			}
			const kept = `{"source":"kept"}`
			if err := os.WriteFile(elsewhere, []byte(kept), 0o644); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(dir, filepath.FromSlash(tt.link))
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Skipf("symlinks not supported: %v", err)
			}

			if _, err := LoadInstalledJSON(dir); err == nil {
				t.Error("record read through a link")
			}
			err = SaveInstalledJSON(dir, &InstalledJSON{Source: "new"})
			if tt.refused != (err != nil) {
				t.Errorf("save error = %v, want refused %v", err, tt.refused)
			}
			data, err := os.ReadFile(elsewhere)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != kept {
				t.Errorf("file outside the directory changed: %s", data)
			}
			if !tt.refused {
				ins, err := LoadInstalledJSON(dir)
				if err != nil || ins.Source != "new" {
					t.Errorf("record after save = %+v, %v", ins, err)
				}
			}
		})
	}
}
