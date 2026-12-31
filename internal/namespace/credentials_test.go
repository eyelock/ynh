package namespace

import "testing"

func TestSplitCredentials(t *testing.T) {
	tests := []struct{ in, clean, credential string }{
		{"https://user:dummy-token@example.com/org/repo", "https://example.com/org/repo", "user:dummy-token"},
		{"https://dummy-token@example.com/org/repo.git", "https://example.com/org/repo.git", "dummy-token"},
		{"HTTPS://dummy-token@example.com:8443/org/repo", "HTTPS://example.com:8443/org/repo", "dummy-token"},
		{"http://user:dummy@token@example.com/org/repo", "http://example.com/org/repo", "user:dummy@token"},
		{"https://user:dummy-token@example.com", "https://example.com", "user:dummy-token"},
		{"ssh://git:dummy-token@example.com/org/repo", "ssh://git@example.com/org/repo", "dummy-token"},
		{"user:dummy-token@example.com/org/repo", "example.com/org/repo", "user:dummy-token"},
		{"dummy-token@example.com/org/repo", "example.com/org/repo", "dummy-token"},
		{"https://example.com/org/repo@v1", "https://example.com/org/repo@v1", ""},
		{"ssh://git@example.com/org/repo", "ssh://git@example.com/org/repo", ""},
		{"git@example.com:org/repo.git", "git@example.com:org/repo.git", ""},
		{"deploy@example.com:org/repo", "deploy@example.com:org/repo", ""},
		{"david@eyelock/assistants", "david@eyelock/assistants", ""},
		{"david@my.registry", "david@my.registry", ""},
		{"file:///tmp/a@b/repo", "file:///tmp/a@b/repo", ""},
		{"./a@b.c/repo", "./a@b.c/repo", ""},
		{"", "", ""},
	}
	for _, tt := range tests {
		clean, credential := SplitCredentials(tt.in)
		if clean != tt.clean || credential != tt.credential {
			t.Errorf("SplitCredentials(%q) = %q, %q; want %q, %q", tt.in, clean, credential, tt.clean, tt.credential)
		}
	}
}

func TestIDsIgnoreCredentials(t *testing.T) {
	const bare = "https://example.com/org/repo"
	for _, in := range []string{
		"https://user:dummy-token@example.com/org/repo",
		"https://dummy-token@example.com/org/repo",
	} {
		if got, want := CanonicalID(in, "planner"), CanonicalID(bare, "planner"); got != want {
			t.Errorf("CanonicalID(%q) = %q, want %q", in, got, want)
		}
		if got, want := DeriveFromURL(in), DeriveFromURL(bare); got != want {
			t.Errorf("DeriveFromURL(%q) = %q, want %q", in, got, want)
		}
	}
	if got := DeriveFromURL("https://dummy-token@example.com/repo"); got != "example.com/repo" {
		t.Errorf("DeriveFromURL with two segments = %q", got)
	}
}
