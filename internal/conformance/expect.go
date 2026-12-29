package conformance

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/clischema"
)

var (
	semverRe = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	sha256Re = regexp.MustCompile(`^(sha256:)?[0-9a-f]{64}$`)
	uuidRe   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// absent is what a case writes for a vendor variable that must not be set.
const absent = "<absent>"

// placeholders are the typed stand-ins for values that change between runs.
// Each checks the form of the value.
var placeholders = map[string]func(any) bool{
	"<any>":     func(any) bool { return true },
	"<empty>":   func(v any) bool { a, is := v.([]any); return is && len(a) == 0 },
	"<path>":    stringThat(func(s string) bool { return strings.HasPrefix(s, "/") }),
	"<time>":    stringThat(utcTime),
	"<version>": stringThat(semverRe.MatchString),
	"<sha256>":  stringThat(sha256Re.MatchString),
	"<uuid>":    stringThat(uuidRe.MatchString),
}

func stringThat(ok func(string) bool) func(any) bool {
	return func(v any) bool {
		s, is := v.(string)
		return is && ok(s)
	}
}

func utcTime(s string) bool {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return false
	}
	_, offset := t.Zone()
	return offset == 0
}

// match compares a JSON value with what is expected. With contains, an object
// may hold more keys and an array more elements, in any order.
func match(want, got any, contains bool, at string) error {
	switch w := want.(type) {
	case string:
		if check, ok := placeholders[w]; ok {
			if !check(got) {
				return fmt.Errorf("%s: %s does not have the form %s", at, show(got), w)
			}
			return nil
		}
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: want an object, got %s", at, show(got))
		}
		for _, k := range sortedKeys(w) {
			v, ok := g[k]
			if !ok {
				return fmt.Errorf("%s: no field %q", at, k)
			}
			if err := match(w[k], v, contains, at+"."+k); err != nil {
				return err
			}
		}
		if !contains {
			for _, k := range sortedKeys(g) {
				if _, ok := w[k]; !ok {
					return fmt.Errorf("%s: unexpected field %q", at, k)
				}
			}
		}
		return nil
	case []any:
		g, ok := got.([]any)
		if !ok {
			return fmt.Errorf("%s: want an array, got %s", at, show(got))
		}
		if contains {
			if !assign(w, g, make([]bool, len(g))) {
				return fmt.Errorf("%s: %s does not contain %s", at, show(got), show(want))
			}
			return nil
		}
		if len(g) != len(w) {
			return fmt.Errorf("%s: want %d elements, got %d", at, len(w), len(g))
		}
		for i := range w {
			if err := match(w[i], g[i], contains, fmt.Sprintf("%s[%d]", at, i)); err != nil {
				return err
			}
		}
		return nil
	}
	if !reflect.DeepEqual(want, got) {
		return fmt.Errorf("%s: want %s, got %s", at, show(want), show(got))
	}
	return nil
}

// assign finds a different element of got for every element of want.
func assign(want, got []any, used []bool) bool {
	if len(want) == 0 {
		return true
	}
	for i, g := range got {
		if used[i] || match(want[0], g, true, "") != nil {
			continue
		}
		used[i] = true
		if assign(want[1:], got, used) {
			return true
		}
		used[i] = false
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func show(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	if len(data) > 200 {
		return string(data[:200]) + "..."
	}
	return string(data)
}

// oneValue decodes the single JSON value data holds.
func oneValue(data string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(data))
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("not JSON: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("more than one JSON value")
	}
	return v, nil
}

// normalise gives a value decoded from YAML the types JSON decoding would.
func normalise(v any) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	return out, json.Unmarshal(data, &out)
}

// checkStream checks one of stdout and stderr against what a case expects.
func checkStream(name string, want any, got string) []string {
	switch w := want.(type) {
	case nil:
		return nil
	case string:
		if w == "empty" {
			if got != "" {
				return []string{fmt.Sprintf("%s: want nothing, got %s", name, show(got))}
			}
			return nil
		}
		if _, err := oneValue(got); err != nil {
			return []string{name + ": " + err.Error()}
		}
		return nil
	}
	value, err := oneValue(got)
	if err != nil {
		return []string{name + ": " + err.Error()}
	}
	var failures []string
	for key, expected := range want.(map[string]any) {
		var err error
		switch key {
		case "json":
			err = match(expected, value, false, name)
		case "contains_json":
			err = match(expected, value, true, name)
		case "schema":
			sch, serr := clischema.Get(strings.TrimPrefix(fmt.Sprint(expected), "cli/"))
			if serr != nil {
				err = serr
			} else if verr := sch.Validate(value); verr != nil {
				err = fmt.Errorf("%s: does not match the schema %v: %w", name, expected, verr)
			}
		}
		if err != nil {
			failures = append(failures, err.Error())
		}
	}
	return failures
}

// checkFile checks one file against what a case expects: "absent", its exact
// text, or a JSON value.
func checkFile(name, path string, want any) []string {
	data, err := os.ReadFile(path)
	if want == "absent" {
		if _, serr := os.Lstat(path); os.IsNotExist(serr) {
			return nil
		}
		return []string{fmt.Sprintf("file %s: want it absent, it exists", name)}
	}
	if err != nil {
		return []string{fmt.Sprintf("file %s: missing or unreadable", name)}
	}
	if text, ok := want.(string); ok {
		if string(data) != text {
			return []string{fmt.Sprintf("file %s: want %s, got %s", name, show(text), show(string(data)))}
		}
		return nil
	}
	value, err := oneValue(string(data))
	if err != nil {
		return []string{fmt.Sprintf("file %s: %v", name, err)}
	}
	if err := match(want.(map[string]any)["json"], value, false, "file "+name); err != nil {
		return []string{err.Error()}
	}
	return nil
}

// splitRelays separates the relays the fake ynr started from the vendor's
// invocations.
func splitRelays(records []vendorRecord) (relays, vendors []vendorRecord) {
	for _, r := range records {
		if r.Program == relayProgram {
			relays = append(relays, r)
		} else {
			vendors = append(vendors, r)
		}
	}
	return relays, vendors
}

// checkRelay checks the relays the call under test started.
func checkRelay(want ExpectedRelay, relays []vendorRecord, b bindings) []string {
	if want.Started != nil && !*want.Started {
		if len(relays) > 0 {
			return []string{"relay: want none started, one was"}
		}
		return nil
	}
	if len(relays) == 0 {
		return []string{"relay: want one started, none was"}
	}
	got := relays[len(relays)-1].Args
	if len(want.Args) == 0 {
		return nil
	}
	var why error
	for i := 0; i+len(want.Args) <= len(got); i++ {
		next := maps.Clone(b)
		why = nil
		for j, w := range want.Args {
			if captured(w) {
				why = next.bind(w, got[i+j])
			} else if w != got[i+j] {
				why = fmt.Errorf("differs")
			}
			if why != nil {
				break
			}
		}
		if why == nil {
			maps.Copy(b, next)
			return nil
		}
	}
	return []string{fmt.Sprintf("relay: its arguments %s do not hold %s", show(got), show(want.Args))}
}

// checkVendor checks what the fake vendor recorded.
func checkVendor(want ExpectedVendor, records []vendorRecord, b bindings) []string {
	sessions := slices.DeleteFunc(slices.Clone(records), vendorRecord.probe)
	if want.Started != nil && !*want.Started {
		if len(sessions) > 0 {
			return []string{fmt.Sprintf("vendor: want none started, %s was", sessions[0].Program)}
		}
		return nil
	}
	if want.Name != "" {
		sessions = slices.DeleteFunc(sessions, func(r vendorRecord) bool { return r.Program != vendorPrograms[want.Name] })
	}
	if len(sessions) == 0 {
		who := want.Name
		if who == "" {
			who = "a vendor"
		}
		return []string{fmt.Sprintf("vendor: want %s started, it was not", who)}
	}
	got := sessions[len(sessions)-1]
	var failures []string
	for _, k := range sortedKeys(want.Env) {
		v, set := got.Env[k]
		if want.Env[k] == absent {
			if set {
				failures = append(failures, fmt.Sprintf("vendor env %s: want it absent, got %q", k, v))
			}
			continue
		}
		if set && captured(want.Env[k]) {
			if err := b.bind(want.Env[k], v); err != nil {
				failures = append(failures, fmt.Sprintf("vendor env %s: %v", k, err))
			}
			continue
		}
		check, typed := placeholders[want.Env[k]]
		if !set || (typed && !check(v)) || (!typed && v != want.Env[k]) {
			failures = append(failures, fmt.Sprintf("vendor env %s: want %q, got %q (set: %t)", k, want.Env[k], v, set))
		}
	}
	if p := want.PromptContains; p != "" {
		if !strings.Contains(got.Stdin, p) && !slices.ContainsFunc(got.Args, func(a string) bool { return strings.Contains(a, p) }) {
			failures = append(failures, fmt.Sprintf("vendor: no argument or input holds %q", p))
		}
	}
	for _, s := range want.Spooled {
		if !slices.Contains(got.Spooled, s) {
			failures = append(failures, fmt.Sprintf("vendor: the spool did not yet hold %q when it started", s))
		}
	}
	if want.SpoolFiles != "" {
		failures = append(failures, checkFileNames("vendor", want.SpoolFiles, got.SpoolFiles)...)
	}
	if want.Cwd != "" && got.Cwd != want.Cwd {
		failures = append(failures, fmt.Sprintf("vendor cwd: want %q, got %q", want.Cwd, got.Cwd))
	}
	return failures
}
