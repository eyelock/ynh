package conformance

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// captureRe is a value that changes between runs but must be the same wherever
// a case writes the same name.
var captureRe = regexp.MustCompile(`<var:([a-z0-9_]+)>`)

// bindings are the values a case's captures have taken. Two names never hold
// the same value, so writing two names says the values differ.
type bindings map[string]string

func captured(s string) bool { return captureRe.MatchString(s) }

// bind matches got against want, which holds captures, and records what each
// one stands for.
func (b bindings) bind(want, got string) error {
	var names []string
	pattern, last := "^", 0
	for _, m := range captureRe.FindAllStringSubmatchIndex(want, -1) {
		pattern += regexp.QuoteMeta(want[last:m[0]]) + `([^,=\s]+)`
		names = append(names, want[m[2]:m[3]])
		last = m[1]
	}
	values := regexp.MustCompile(pattern + regexp.QuoteMeta(want[last:]) + "$").FindStringSubmatch(got)
	if values == nil {
		return fmt.Errorf("%q does not have the form %q", got, want)
	}
	for i, name := range names {
		value := values[i+1]
		if held, ok := b[name]; ok {
			if held != value {
				return fmt.Errorf("<var:%s> is %q in one place and %q in another", name, held, value)
			}
			continue
		}
		for other, held := range b {
			if held == value {
				return fmt.Errorf("<var:%s> and <var:%s> are both %q, and must differ", other, name, value)
			}
		}
		b[name] = value
	}
	return nil
}

// fill puts the bound values into s. A name nothing bound is left as it is.
func (b bindings) fill(s string) string {
	return captureRe.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := b[strings.TrimSuffix(strings.TrimPrefix(m, "<var:"), ">")]; ok {
			return v
		}
		return m
	})
}

// loosen is want with every captured attribute accepting any value, and
// holdsCapture reports whether there was one.
func loosen(want []ExpectedRecord) (out []ExpectedRecord, holdsCapture bool) {
	out = slices.Clone(want)
	for i := range out {
		for _, m := range []*map[string]any{&out[i].Attributes, &out[i].Resource} {
			loose := maps.Clone(*m)
			for k, v := range loose {
				if s, ok := v.(string); ok && captured(s) {
					loose[k], holdsCapture = "<any>", true
				}
			}
			*m = loose
		}
	}
	return out, holdsCapture
}

// bindRecord binds the captures of want to the values of got.
func (b bindings) bindRecord(want ExpectedRecord, got record) error {
	for _, pair := range []struct{ want, got map[string]any }{{want.Attributes, got.attributes}, {want.Resource, got.resource}} {
		for _, k := range sortedKeys(pair.want) {
			if s, ok := pair.want[k].(string); ok && captured(s) {
				value, _ := pair.got[k].(string)
				if err := b.bind(s, value); err != nil {
					return fmt.Errorf("%s %s, %s: %w", got.signal, got.name, k, err)
				}
			}
		}
	}
	return nil
}

// consistent finds a pairing of the expected records with those written under
// which every capture stands for one value. The records have already paired
// with every capture loosened.
func consistent(want []ExpectedRecord, got []record, b bindings) error {
	loose, holdsCapture := loosen(want)
	if !holdsCapture {
		return nil
	}
	var why error
	used := make([]bool, len(got))
	var pair func(w int, b bindings) bool
	pair = func(w int, b bindings) bool {
		if w == len(want) {
			return true
		}
		for g := range got {
			if used[g] || matchRecord(loose[w], got[g]) != nil {
				continue
			}
			next := maps.Clone(b)
			if err := next.bindRecord(want[w], got[g]); err != nil {
				why = err
				continue
			}
			used[g] = true
			if pair(w+1, next) {
				return true
			}
			used[g] = false
		}
		return false
	}
	if pair(0, maps.Clone(b)) {
		return nil
	}
	return why
}
