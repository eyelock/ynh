package telemetry

import (
	"slices"
	"testing"

	"go.opentelemetry.io/otel/attribute"
)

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

// What YNR_RESOURCE_ATTRIBUTES adds to ynh's own resource (ynr ADR-006): every
// pair that parses, but the tool's own service.* and labels this run did not
// resolve.
func TestSessionAttributes(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      []attribute.KeyValue
	}{
		{"unset", "", nil},
		{"an unexpanded reference", "${env:YNR_RESOURCE_ATTRIBUTES}", nil},
		{"encoded values", "ynh.session.id=aa,site=b%2Cc%3Dd", []attribute.KeyValue{
			attribute.String("ynh.session.id", "aa"), attribute.String("site", "b,c=d"),
		}},
		{"a bad pair does not cost the rest", "bare,=v,k%zz=v,v=%zz,team=a", []attribute.KeyValue{attribute.String("team", "a")}},
		{"the tool's own and labels are left out", "service.name=x,ynh.label.k=v,ynh%2Elabel.j=v", nil},
	} {
		if got := sessionAttributes(tc.raw); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
