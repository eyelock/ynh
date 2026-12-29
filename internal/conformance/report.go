package conformance

import (
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"
)

// The statuses of a case, a vector and a statement. Only pass counts as a pass.
const (
	StatusPass       = "pass"
	StatusFail       = "fail"
	StatusOpen       = "open"
	StatusUntested   = "untested"
	StatusUntestable = "untestable"
	StatusElsewhere  = "elsewhere"
)

// CaseResult is how one case went.
type CaseResult struct {
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Reason   string   `json:"reason,omitempty"`
	Failures []string `json:"failures,omitempty"`
}

// VectorResult is how one vector went.
type VectorResult struct {
	Name   string       `json:"name"`
	Status string       `json:"status"`
	Reason string       `json:"reason,omitempty"`
	Cases  []CaseResult `json:"cases"`
}

// worst is the order in which one status outranks another.
var worst = []string{StatusFail, StatusUntested, StatusOpen, StatusElsewhere, StatusPass, StatusUntestable}

func (v *VectorResult) settle() {
	v.Status, v.Reason = StatusPass, ""
	for _, c := range v.Cases {
		if slices.Index(worst, c.Status) < slices.Index(worst, v.Status) {
			v.Status, v.Reason = c.Status, c.Reason
		}
	}
}

// StatementResult is one tagged statement and how its vectors went.
type StatementResult struct {
	ID      string         `json:"id"`
	Status  string         `json:"status"`
	Reason  string         `json:"reason,omitempty"`
	Vectors []VectorResult `json:"vectors"`
}

// SpecResult is the statements of one spec.
type SpecResult struct {
	Spec       string            `json:"spec"`
	Statements []StatementResult `json:"statements"`
}

// Summary counts statements by status.
type Summary struct {
	Pass       int `json:"pass"`
	Fail       int `json:"fail"`
	Open       int `json:"open"`
	Untested   int `json:"untested"`
	Untestable int `json:"untestable"`
	Elsewhere  int `json:"elsewhere"`
}

// Report is what a run found.
type Report struct {
	Implementation string       `json:"implementation"`
	Specs          []SpecResult `json:"specs"`
	Summary        Summary      `json:"summary"`
}

// Options are what one run is asked to do.
type Options struct {
	// Docs holds the spec documents, <spec>.md.
	Docs fs.FS
	// Vectors holds the vectors, <spec>/<ID>.yaml.
	Vectors fs.FS
	// Specs limits the report to these specs; empty means all of them.
	Specs []string
	// ID limits the run to one vector, <spec>/<ID>.
	ID             string
	Implementation Implementation
	// Self is the program to link as the fake vendors and ynr. It must call FakeVendor.
	// Empty means this program.
	Self string
	// Timeout bounds each case; zero means CaseTimeout.
	Timeout time.Duration
}

// Run runs the vectors and reports every tagged statement. An error means the
// run could not be made.
func Run(o Options) (Report, error) {
	report := Report{Implementation: o.Implementation.Name, Specs: []SpecResult{}}
	statements := map[string][]Statement{}
	for _, spec := range Specs {
		s, err := Statements(o.Docs, spec)
		if err != nil {
			return report, err
		}
		statements[spec] = s
	}
	specs := o.Specs
	for _, s := range specs {
		if !slices.Contains(Specs, s) {
			return report, fmt.Errorf("unknown spec %q (want one of %s)", s, strings.Join(Specs, ", "))
		}
	}
	all, err := LoadVectors(o.Vectors, statements)
	if err != nil {
		return report, err
	}
	if o.ID != "" {
		i := slices.IndexFunc(all, func(v Vector) bool { return v.Name() == o.ID })
		if i < 0 {
			return report, fmt.Errorf("no vector %q", o.ID)
		}
		if len(specs) > 0 && !slices.Contains(specs, all[i].Spec) {
			return report, fmt.Errorf("vector %q is not in the specs asked for", o.ID)
		}
		all, specs = all[i:i+1], []string{all[i].Spec}
	}
	if len(specs) == 0 {
		specs = Specs
	}
	var vectors []Vector
	var roles []string
	for _, v := range all {
		if !slices.Contains(specs, v.Spec) {
			continue
		}
		vectors = append(vectors, v)
		for _, c := range v.Cases {
			for _, call := range append(append([]Call{}, c.Setup...), c.Call) {
				roles = append(roles, call.Role)
			}
		}
	}
	if err := o.Implementation.resolve(roles); err != nil {
		return report, err
	}

	r := runner{impl: o.Implementation, self: o.Self, timeout: o.Timeout}
	if r.self == "" {
		if r.self, err = os.Executable(); err != nil {
			return report, err
		}
	}
	if r.timeout == 0 {
		r.timeout = CaseTimeout
	}
	ran, err := r.runAll(vectors)
	if err != nil {
		return report, err
	}

	for _, spec := range Specs {
		if !slices.Contains(specs, spec) {
			continue
		}
		sr := SpecResult{Spec: spec, Statements: []StatementResult{}}
		for _, s := range statements[spec] {
			if o.ID != "" && !slices.Contains(vectors[0].Statements, s.ID) {
				continue
			}
			result := statementResult(spec, s, vectors, ran)
			report.Summary.count(result.Status)
			sr.Statements = append(sr.Statements, result)
		}
		report.Specs = append(report.Specs, sr)
	}
	return report, nil
}

// statementResult settles one statement from the vectors it is tagged with.
func statementResult(spec string, s Statement, vectors []Vector, ran []VectorResult) StatementResult {
	out := StatementResult{ID: s.ID, Vectors: []VectorResult{}}
	if len(s.Vectors) == 0 {
		out.Status, out.Reason = StatusUntestable, s.Untestable
		return out
	}
	for _, id := range s.Vectors {
		name := spec + "/" + id
		vr := VectorResult{Name: name, Status: StatusUntested, Reason: "no vector yet", Cases: []CaseResult{}}
		i := slices.IndexFunc(vectors, func(v Vector) bool { return v.Name() == name })
		if i >= 0 && slices.Contains(vectors[i].Statements, s.ID) {
			vr = ran[i]
		}
		out.Vectors = append(out.Vectors, vr)
		if out.Status == "" || slices.Index(worst, vr.Status) < slices.Index(worst, out.Status) {
			out.Status, out.Reason = vr.Status, vr.Reason
		}
	}
	return out
}

func (s *Summary) count(status string) {
	switch status {
	case StatusPass:
		s.Pass++
	case StatusFail:
		s.Fail++
	case StatusOpen:
		s.Open++
	case StatusUntested:
		s.Untested++
	case StatusUntestable:
		s.Untestable++
	case StatusElsewhere:
		s.Elsewhere++
	}
}
