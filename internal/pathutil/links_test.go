package pathutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckLinks(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name  string
		links map[string]string // link path under the root -> target
		ok    bool
	}{
		{"file in the tree", map[string]string{"skills/a": "../dir/file"}, true},
		{"folder in the tree", map[string]string{"skills/a": "../dir"}, true},
		{"the root", map[string]string{"dir/up": ".."}, true},
		{"dangling in the tree", map[string]string{"a": "nowhere"}, true},
		{"chain in the tree", map[string]string{"a": "b", "b": "dir/file"}, true},
		{"absolute outside", map[string]string{"a": filepath.Join(outside, "secret")}, false},
		{"absolute folder outside", map[string]string{"a": outside}, false},
		{"relative climb", map[string]string{"dir/a": "../.."}, false},
		{"dangling outside", map[string]string{"a": "../nowhere"}, false},
		{"chain that ends outside", map[string]string{"a": "b", "b": "../x"}, false},
		{"climb after a link", map[string]string{"dir/a": "..", "b": "dir/a/../x"}, false},
		{"out and back in", map[string]string{"a": "../root/dir/file"}, false},
		{"into .git", map[string]string{"a": ".git/config"}, false},
		{"loop", map[string]string{"a": "b", "b": "a"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "root")
			for _, d := range []string{"dir", "skills", ".git"} {
				if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, "dir", "file"), []byte("f"), 0o600); err != nil {
				t.Fatal(err)
			}
			for name, target := range tc.links {
				if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(name))); err != nil {
					t.Fatal(err)
				}
			}
			err := CheckLinks(root)
			if (err == nil) != tc.ok {
				t.Errorf("CheckLinks = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestLinkLeaves(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink("../x", filepath.Join(root, "out")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("x", filepath.Join(root, "in")); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{"out": true, "in": false, "absent": false} {
		if got := LinkLeaves(root, rel); got != want {
			t.Errorf("LinkLeaves(%q) = %v, want %v", rel, got, want)
		}
	}
}
