package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ExpectedTelemetry is what a case requires of the records written to its
// spool, the folder named to it in YNR_SPOOL.
type ExpectedTelemetry struct {
	// None requires that no record is written; a case writes it as the word.
	None bool `yaml:"-"`
	// Records, when given, are all the records written, in any order.
	Records []ExpectedRecord `yaml:"records"`
	// Without are strings no record may hold.
	Without []string `yaml:"without"`
	// Spool is the folder to read, when it is not the case's own spool.
	Spool string `yaml:"spool"`
	// Setup keeps the records the setup calls wrote.
	Setup bool `yaml:"setup"`
	// FileNames is a pattern every record file's name must match.
	FileNames string `yaml:"file_names"`
}

// ExpectedRecord is one span, event or metric.
type ExpectedRecord struct {
	Signal string `yaml:"signal"`
	Name   string `yaml:"name"`
	// Attributes are all the record's attributes.
	Attributes map[string]any `yaml:"attributes"`
	// Resource are attributes the record's resource holds; it may hold more,
	// since an SDK adds its own.
	Resource map[string]any `yaml:"resource_attributes"`
}

// UnmarshalYAML reads the word none, or the mapping of what is required.
func (t *ExpectedTelemetry) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		t.None = true
		return nil
	}
	type plain ExpectedTelemetry
	return n.Decode((*plain)(t))
}

// record is one record read from a spool.
type record struct {
	signal, name         string
	attributes, resource map[string]any
}

func (r record) String() string { return r.signal + " " + r.name }

// spool is what a case's spool holds: the records, and every batch as decoded.
type spool struct {
	records []record
	batches []any
	files   []string
}

// readSpool reads every .jsonl file under dir, one OTLP/JSON batch per line.
func readSpool(dir string) (spool, error) {
	var out spool
	seen := map[string]bool{}
	err := walkSpool(dir, func(path, name string) error {
		out.files = append(out.files, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range bytes.Split(data, []byte("\n")) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var raw any
			var batch otlpBatch
			if err := json.Unmarshal(line, &raw); err != nil {
				return fmt.Errorf("%s line %d is not an OTLP/JSON batch: %w", name, i+1, err)
			}
			if err := json.Unmarshal(line, &batch); err != nil {
				return fmt.Errorf("%s line %d is not an OTLP/JSON batch: %w", name, i+1, err)
			}
			out.batches = append(out.batches, raw)
			for _, r := range batch.records() {
				// A metric is exported again each period: once is enough.
				if r.signal == "metric" {
					key := show(r.name) + fmt.Sprint(r.attributes, r.resource)
					if seen[key] {
						continue
					}
					seen[key] = true
				}
				out.records = append(out.records, r)
			}
		}
		return nil
	})
	return out, err
}

// walkSpool calls fn for every record file under dir.
func walkSpool(dir string, fn func(path, name string) error) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// A program may remove its own spool folder: it then holds nothing.
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		return fn(path, d.Name())
	})
}

// clearSpool removes the record files of the setup calls.
func clearSpool(dir string) error {
	return walkSpool(dir, func(path, _ string) error { return os.Remove(path) })
}

type otlpAttribute struct {
	Key   string    `json:"key"`
	Value otlpValue `json:"value"`
}

type otlpValue map[string]any

type otlpResource struct {
	Attributes []otlpAttribute `json:"attributes"`
}

type otlpPoints struct {
	DataPoints []struct {
		Attributes []otlpAttribute `json:"attributes"`
	} `json:"dataPoints"`
}

type otlpBatch struct {
	ResourceSpans []struct {
		Resource   otlpResource `json:"resource"`
		ScopeSpans []struct {
			Spans []struct {
				Name       string          `json:"name"`
				Attributes []otlpAttribute `json:"attributes"`
			} `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
	ResourceLogs []struct {
		Resource  otlpResource `json:"resource"`
		ScopeLogs []struct {
			LogRecords []struct {
				EventName  string          `json:"eventName"`
				Attributes []otlpAttribute `json:"attributes"`
			} `json:"logRecords"`
		} `json:"scopeLogs"`
	} `json:"resourceLogs"`
	ResourceMetrics []struct {
		Resource     otlpResource `json:"resource"`
		ScopeMetrics []struct {
			Metrics []struct {
				Name                 string      `json:"name"`
				Sum                  *otlpPoints `json:"sum"`
				Gauge                *otlpPoints `json:"gauge"`
				Histogram            *otlpPoints `json:"histogram"`
				ExponentialHistogram *otlpPoints `json:"exponentialHistogram"`
				Summary              *otlpPoints `json:"summary"`
			} `json:"metrics"`
		} `json:"scopeMetrics"`
	} `json:"resourceMetrics"`
}

// records flattens a batch. A log record with an event name is an event.
func (b otlpBatch) records() []record {
	var out []record
	for _, rs := range b.ResourceSpans {
		resource := attributeMap(rs.Resource.Attributes)
		for _, ss := range rs.ScopeSpans {
			for _, s := range ss.Spans {
				out = append(out, record{"span", s.Name, attributeMap(s.Attributes), resource})
			}
		}
	}
	for _, rl := range b.ResourceLogs {
		resource := attributeMap(rl.Resource.Attributes)
		for _, sl := range rl.ScopeLogs {
			for _, l := range sl.LogRecords {
				signal := "event"
				if l.EventName == "" {
					signal = "log"
				}
				out = append(out, record{signal, l.EventName, attributeMap(l.Attributes), resource})
			}
		}
	}
	for _, rm := range b.ResourceMetrics {
		resource := attributeMap(rm.Resource.Attributes)
		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				for _, p := range []*otlpPoints{m.Sum, m.Gauge, m.Histogram, m.ExponentialHistogram, m.Summary} {
					if p == nil {
						continue
					}
					for _, d := range p.DataPoints {
						out = append(out, record{"metric", m.Name, attributeMap(d.Attributes), resource})
					}
				}
			}
		}
	}
	return out
}

func attributeMap(attrs []otlpAttribute) map[string]any {
	out := make(map[string]any, len(attrs))
	for _, a := range attrs {
		out[a.Key] = a.Value.plain()
	}
	return out
}

// plain is an OTLP AnyValue as the JSON value a vector writes.
func (v otlpValue) plain() any {
	for kind, val := range v {
		switch kind {
		case "intValue":
			// OTLP/JSON writes a 64-bit integer as a string; numbers are
			// accepted too.
			if s, ok := val.(string); ok {
				if n, err := strconv.ParseFloat(s, 64); err == nil {
					return n
				}
			}
		case "arrayValue", "kvlistValue":
			data, err := json.Marshal(val)
			if err != nil {
				return val
			}
			var list struct {
				Values []json.RawMessage `json:"values"`
			}
			if json.Unmarshal(data, &list) != nil {
				return val
			}
			if kind == "kvlistValue" {
				var attrs []otlpAttribute
				for _, raw := range list.Values {
					var a otlpAttribute
					if json.Unmarshal(raw, &a) == nil {
						attrs = append(attrs, a)
					}
				}
				return attributeMap(attrs)
			}
			out := []any{}
			for _, raw := range list.Values {
				var item otlpValue
				if json.Unmarshal(raw, &item) == nil {
					out = append(out, item.plain())
				}
			}
			return out
		}
		return val
	}
	return nil
}

// checkTelemetry compares what was written to the spool with what a case
// expects. The case's placeholders must already be filled.
func checkTelemetry(want ExpectedTelemetry, got spool, b bindings) []string {
	var failures []string
	if want.None && len(got.records) > 0 {
		names := make([]string, len(got.records))
		for i, r := range got.records {
			names[i] = r.String()
		}
		failures = append(failures, fmt.Sprintf("telemetry: want no record, got %s", strings.Join(names, ", ")))
	}
	if want.FileNames != "" {
		failures = append(failures, checkFileNames("telemetry", want.FileNames, got.files)...)
	}
	if want.Records != nil {
		loose, _ := loosen(want.Records)
		records := checkRecords(loose, got.records)
		if len(records) == 0 {
			if err := consistent(want.Records, got.records, b); err != nil {
				records = []string{"telemetry " + err.Error()}
			}
		}
		failures = append(failures, records...)
	}
	for _, s := range want.Without {
		s = b.fill(s)
		if captured(s) {
			failures = append(failures, fmt.Sprintf("telemetry: without %q names a capture nothing bound", s))
			continue
		}
		if slices.ContainsFunc(got.batches, func(b any) bool { return holds(b, s) }) {
			failures = append(failures, fmt.Sprintf("telemetry: a record holds %q", s))
		}
	}
	return failures
}

// checkRecords pairs each expected record with one of its own, and reports
// what is left on either side.
func checkRecords(want []ExpectedRecord, got []record) []string {
	owner := make([]int, len(got)) // the expected record, plus one, holding each
	var pair func(w int, tried []bool) bool
	pair = func(w int, tried []bool) bool {
		for g := range got {
			if tried[g] || matchRecord(want[w], got[g]) != nil {
				continue
			}
			tried[g] = true
			if owner[g] == 0 || pair(owner[g]-1, tried) {
				owner[g] = w + 1
				return true
			}
		}
		return false
	}
	var missing []int
	for w := range want {
		if !pair(w, make([]bool, len(got))) {
			missing = append(missing, w)
		}
	}
	var failures []string
	explained := make([]bool, len(got))
	for _, w := range missing {
		name := want[w].Signal + " " + want[w].Name
		why := "missing"
		for g, r := range got {
			if owner[g] == 0 && !explained[g] && r.String() == name {
				why, explained[g] = matchRecord(want[w], r).Error(), true
				break
			}
		}
		failures = append(failures, fmt.Sprintf("telemetry %s: %s", name, why))
	}
	for g, r := range got {
		if owner[g] == 0 && !explained[g] {
			failures = append(failures, fmt.Sprintf("telemetry %s: not expected", r))
		}
	}
	return failures
}

func matchRecord(want ExpectedRecord, got record) error {
	if want.Signal != got.signal || want.Name != got.name {
		return fmt.Errorf("it is %s", got)
	}
	attributes := want.Attributes
	if attributes == nil {
		attributes = map[string]any{}
	}
	if err := match(attributes, got.attributes, false, "attributes"); err != nil {
		return err
	}
	if want.Resource == nil {
		return nil
	}
	return match(want.Resource, got.resource, true, "resource_attributes")
}

// holds reports whether any key or string of a decoded value contains s.
func holds(v any, s string) bool {
	switch t := v.(type) {
	case string:
		return strings.Contains(t, s)
	case []any:
		return slices.ContainsFunc(t, func(e any) bool { return holds(e, s) })
	case map[string]any:
		for k, e := range t {
			if strings.Contains(k, s) || holds(e, s) {
				return true
			}
		}
	}
	return false
}

// checkFileNames reports each name the pattern does not cover, and that there
// was none to check.
func checkFileNames(what, pattern string, names []string) []string {
	if len(names) == 0 {
		return []string{what + ": no record file to check the name of"}
	}
	re := regexp.MustCompile("^(?:" + pattern + ")$")
	var failures []string
	for _, name := range names {
		if !re.MatchString(name) {
			failures = append(failures, fmt.Sprintf("%s: record file %q does not match %s", what, name, pattern))
		}
	}
	return failures
}

// telemetry fills the case's placeholders in what it expects of its spool.
func (e env) telemetry(want ExpectedTelemetry) (ExpectedTelemetry, error) {
	out := want
	out.Without, out.Records = nil, nil
	spool, err := e.expand(want.Spool)
	if err != nil {
		return out, err
	}
	out.Spool = spool
	for _, s := range want.Without {
		filled, err := e.expand(s)
		if err != nil {
			return out, err
		}
		out.Without = append(out.Without, filled)
	}
	if want.Records != nil {
		out.Records = []ExpectedRecord{}
	}
	for _, r := range want.Records {
		for _, m := range []*map[string]any{&r.Attributes, &r.Resource} {
			if *m == nil {
				continue
			}
			v, err := e.expected(*m)
			if err != nil {
				return out, err
			}
			*m = v.(map[string]any)
		}
		out.Records = append(out.Records, r)
	}
	return out, nil
}
