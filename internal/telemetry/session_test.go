package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWithSessionID(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", "ynh.session.id=abc"},
		{"deployment.environment.name=dev", "deployment.environment.name=dev,ynh.session.id=abc"},
		{"a=b,,c=d", "a=b,c=d,ynh.session.id=abc"},
		// An inherited launch's id is replaced: a delegate's session is its own.
		{"ynh.session.id=old,a=b", "a=b,ynh.session.id=abc"},
		{"ynh%2Esession.id=old", "ynh.session.id=abc"},
	} {
		if got := withSessionID(tc.in, "abc"); got != tc.want {
			t.Errorf("withSessionID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := withSessionID("", "a b,c=d"); got != "ynh.session.id=a%20b%2Cc=d" {
		t.Errorf("the id is percent-encoded, got %q", got)
	}
}

func TestSessionIDsAreNewPerLaunch(t *testing.T) {
	a, b := NewSessionID(), NewSessionID()
	if a == b || len(a) != 32 || strings.Trim(a, "0123456789abcdef") != "" {
		t.Errorf("ids %q %q", a, b)
	}
}

func TestSession_OffGivesNoEnvironment(t *testing.T) {
	clearTelemetryEnv(t)
	tel := Setup("test", Options{}, nil)
	defer tel.Shutdown()
	s := tel.StartSession()
	if env := s.Env(func(string) string { return "x=y" }); env != nil {
		t.Errorf("off, env = %v", env)
	}
	if s.ApplyEnv() {
		t.Error("off, ApplyEnv set something")
	}
	s.Finish(SessionOutcomeExited, true)
}

func TestWithLabels(t *testing.T) {
	l := map[string]string{"wheelhouse": "ynw", "batch": "a/b#1"}
	for _, tt := range []struct{ name, raw, want string }{
		{"empty", "", "ynh.label.batch=a%2Fb%231,ynh.label.wheelhouse=ynw"},
		{"kept, and an operator's label replaced", "team=a,ynh.label.site=lab", "team=a,ynh.label.batch=a%2Fb%231,ynh.label.wheelhouse=ynw"},
	} {
		if got := WithLabels(tt.raw, l); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
	if got := WithLabels("team=a,ynh.label.site=lab", nil); got != "team=a" {
		t.Errorf("no labels: %q", got)
	}
}

func TestInheritedSessionID(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"a=b", ""},
		{"ynh.session.id=abc", "abc"},
		{"a=b,ynh.session.id=abc,c=d", "abc"},
		{"ynh%2Esession.id=a%20c", "a c"},
	} {
		if got := inheritedSessionID(tc.in); got != tc.want {
			t.Errorf("inheritedSessionID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// startAttr finds an attribute among the ones a session started with.
func startAttr(s *Session, key string) (string, bool) {
	for _, kv := range s.start {
		if string(kv.Key) == key {
			return kv.Value.AsString(), true
		}
	}
	return "", false
}

func TestSession_RecordsParentID(t *testing.T) {
	// A delegate and a nested run both inherit the enclosing launch's id.
	for _, name := range []string{"delegate", "nested"} {
		t.Run(name, func(t *testing.T) {
			clearTelemetryEnv(t)
			t.Setenv(resourceEnv, "a=b,ynh.session.id=parentparentparent")
			tel := Setup("test", Options{}, nil)
			defer tel.Shutdown()
			s := tel.StartSession()
			defer s.Finish(SessionOutcomeExited, true)
			if got, ok := startAttr(s, "ynh.session.parent_id"); !ok || got != "parentparentparent" {
				t.Errorf("parent_id = %q, %v", got, ok)
			}
			if got, _ := startAttr(s, "ynh.session.id"); got == "parentparentparent" || got != s.ID() {
				t.Errorf("own id = %q", got)
			}
		})
	}
}

func TestSession_TopLevelHasNoParentID(t *testing.T) {
	clearTelemetryEnv(t)
	t.Setenv(resourceEnv, "a=b")
	tel := Setup("test", Options{}, nil)
	defer tel.Shutdown()
	s := tel.StartSession()
	defer s.Finish(SessionOutcomeExited, true)
	if got, ok := startAttr(s, "ynh.session.parent_id"); ok {
		t.Errorf("top-level launch has parent_id %q", got)
	}
}

// A child launch inherits its parent's ynh.session.id in the environment. Its
// own records must carry its own id on the resource as well as on the span,
// and the parent's id only as ynh.session.parent_id.
func TestSession_ResourceCarriesOwnID(t *testing.T) {
	clearTelemetryEnv(t)
	dir := filepath.Join(t.TempDir(), "spool")
	t.Setenv("YNR_SPOOL", dir)
	t.Setenv(resourceEnv, "a=b,ynh.session.id=parentparentparent")
	tel := Setup("1.0.0", Options{}, nil)
	s := tel.StartSession()
	own := s.ID()
	s.Finish(SessionOutcomeExited, true)
	tel.Shutdown()
	if own == "parentparentparent" {
		t.Fatal("child reused the parent's id")
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("no spool files: %v", err)
	}
	seen := 0
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var req struct {
				ResourceSpans []struct{ Resource resourceDoc }
				ResourceLogs  []struct{ Resource resourceDoc }
			}
			if err := json.Unmarshal([]byte(line), &req); err != nil {
				t.Fatal(err)
			}
			var resources []resourceDoc
			for _, r := range req.ResourceSpans {
				resources = append(resources, r.Resource)
			}
			for _, r := range req.ResourceLogs {
				resources = append(resources, r.Resource)
			}
			for _, r := range resources {
				seen++
				got := r.attrs()
				if got["ynh.session.id"] != own {
					t.Errorf("resource ynh.session.id = %q, want the launch's own %q", got["ynh.session.id"], own)
				}
				if got["a"] != "b" {
					t.Errorf("resource lost the operator's attribute a: %v", got)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no resource found in the spool")
	}
}

// An agent run is not a launch. Under a launch it inherits that launch's
// ynh.session.id; its resource must keep it, not swap in a random id no
// session span has.
func TestRun_NotLaunchKeepsInheritedSessionID(t *testing.T) {
	for _, tc := range []struct {
		name, env, want string
	}{
		{"under a launch", "a=b,ynh.session.id=launchlaunch", "launchlaunch"},
		{"top level", "a=b", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearTelemetryEnv(t)
			dir := filepath.Join(t.TempDir(), "spool")
			t.Setenv("YNR_SPOOL", dir)
			t.Setenv(resourceEnv, tc.env)
			tel := Setup("1.0.0", Options{NotLaunch: true}, nil)
			r := tel.StartRun()
			r.Finish(RunOutcomeConverged, true)
			tel.Shutdown()

			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) == 0 {
				t.Fatalf("no spool files: %v", err)
			}
			seen := 0
			for _, e := range entries {
				data, err := os.ReadFile(filepath.Join(dir, e.Name()))
				if err != nil {
					t.Fatal(err)
				}
				for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
					var req struct {
						ResourceSpans []struct{ Resource resourceDoc }
						ResourceLogs  []struct{ Resource resourceDoc }
					}
					if err := json.Unmarshal([]byte(line), &req); err != nil {
						t.Fatal(err)
					}
					var rs []resourceDoc
					for _, x := range req.ResourceSpans {
						rs = append(rs, x.Resource)
					}
					for _, x := range req.ResourceLogs {
						rs = append(rs, x.Resource)
					}
					for _, x := range rs {
						seen++
						if got := x.attrs()["ynh.session.id"]; got != tc.want {
							t.Errorf("resource ynh.session.id = %q, want %q", got, tc.want)
						}
					}
				}
			}
			if seen == 0 {
				t.Fatal("no resource found in the spool")
			}
		})
	}
}
