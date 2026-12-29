package telemetry

import "testing"

// The parent id is read from both variables, the standard one winning
// (ynr ADR-006, "The session resource variable").
func TestParentSessionID(t *testing.T) {
	for _, tc := range []struct{ name, otel, ynr, want string }{
		{"neither", "", "", ""},
		{"only the session variable", "", "ynh.session.id=aa,ynh.label.k=v", "aa"},
		{"the standard one wins", "ynh.session.id=bb", "ynh.session.id=aa", "bb"},
		{"an operator's standard variable without an id", "a=b", "ynh.session.id=aa", "aa"},
		{"an unexpanded reference", "", "${env:YNR_RESOURCE_ATTRIBUTES}", ""},
	} {
		env := map[string]string{resourceEnv: tc.otel, SessionResourceEnv: tc.ynr}
		if got := parentSessionID(func(k string) string { return env[k] }); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
