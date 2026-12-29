// Package conformance runs the test vectors of ynh's specifications against an
// implementation of them: ynh itself, or any set of commands that play the
// same roles.
package conformance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	"github.com/eyelock/ynh/docs/schema"
	"github.com/eyelock/ynh/internal/clischema"
)

// Vector is one test vector file.
type Vector struct {
	Spec       string   `yaml:"-"`
	ID         string   `yaml:"id"`
	Statements []string `yaml:"statements"`
	Cases      []Case   `yaml:"cases"`
	// CheckedBy names the checker that checks these statements, for a vector
	// with no cases: it is reported elsewhere and never as a pass.
	CheckedBy string `yaml:"checked_by"`
	// Untested says why these statements have neither cases nor a checker:
	// they are reported untested, with the reason.
	Untested string `yaml:"untested"`
}

// Name is the vector's full name, <spec>/<ID>: ids repeat between specs.
func (v Vector) Name() string { return v.Spec + "/" + v.ID }

// Call is one invocation of a role.
type Call struct {
	Role string            `yaml:"role"`
	With map[string]string `yaml:"with"`
	Args []string          `yaml:"args"`
	// Result is what a setup call must do: accepted (the default) or refused.
	// The call under test says it in expect.
	Result string `yaml:"result"`
}

// Case is one fixture and what must be true of one call against it.
type Case struct {
	Name  string                  `yaml:"name"`
	Files map[string]File         `yaml:"files"`
	Repos map[string][]RepoCommit `yaml:"repos"`
	Env   map[string]string       `yaml:"env"`
	Setup []Call                  `yaml:"setup"`
	Call  `yaml:",inline"`
	// Allow, when given, names the case's repositories an install may fetch
	// from. An empty list allows none; no list allows any.
	Allow []string `yaml:"allow"`
	// Expect is what must be true after the call.
	Expect Expect `yaml:"expect"`
	// FakeVendor scripts what the fake vendor does, and FakeYnr what the
	// fake ynr does.
	FakeVendor FakeVendorScript `yaml:"fake_vendor"`
	FakeYnr    FakeYnrScript    `yaml:"fake_ynr"`
	// Open names an open point of the spec: the case runs and is reported, and
	// never fails the run.
	Open string `yaml:"open"`
}

// File is one file of a fixture tree: text, bytes, a symbolic link, or text
// with a mode.
type File struct {
	Text   *string `yaml:"text"`
	Base64 *string `yaml:"base64"`
	Link   *string `yaml:"link"`
	Mode   uint32  `yaml:"mode"`
}

// UnmarshalYAML accepts a plain string as the file's text.
func (f *File) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var s string
		if err := n.Decode(&s); err != nil {
			return err
		}
		f.Text = &s
		return nil
	}
	type plain File
	return n.Decode((*plain)(f))
}

// RepoCommit is one commit of a fixture Git repository.
type RepoCommit struct {
	Files map[string]File `yaml:"files"`
	Tag   string          `yaml:"tag"`
}

// Expect is what a case requires. Every part given must hold.
type Expect struct {
	Result string          `yaml:"result"`
	Exit   *int            `yaml:"exit"`
	Stdout any             `yaml:"stdout"`
	Stderr any             `yaml:"stderr"`
	Files  map[string]any  `yaml:"files"`
	Vendor *ExpectedVendor `yaml:"vendor"`

	Telemetry *ExpectedTelemetry `yaml:"telemetry"`
	Relay     *ExpectedRelay     `yaml:"relay"`
}

// FakeVendorScript is what the fake vendor does when a session starts it.
type FakeVendorScript struct {
	// Stdout is printed, and Exit is the status it leaves with.
	Stdout string `yaml:"stdout" json:"stdout,omitempty"`
	Exit   int    `yaml:"exit" json:"exit,omitempty"`
}

// FakeYnrScript is how the fake ynr answers.
type FakeYnrScript struct {
	// Info is what any command but relay prints.
	Info string `yaml:"info" json:"info,omitempty"`
	// Refuse is an argument `relay` will not take: it exits at once.
	Refuse string `yaml:"refuse" json:"refuse,omitempty"`
}

// ExpectedRelay is what a case requires of the ynr relay the call started.
type ExpectedRelay struct {
	Started *bool `yaml:"started"`
	// Args are arguments the last relay must have been started with, in this
	// order and next to each other.
	Args []string `yaml:"args"`
}

// ExpectedVendor is what a case requires of the vendor CLI.
type ExpectedVendor struct {
	Started        *bool             `yaml:"started"`
	Name           string            `yaml:"name"`
	Env            map[string]string `yaml:"env"`
	PromptContains string            `yaml:"prompt_contains"`
	Cwd            string            `yaml:"cwd"`
	// Spooled are records the spool already held when the vendor started,
	// each as "<signal> <name>".
	Spooled []string `yaml:"spooled"`
	// SpoolFiles is a pattern every record file's name matched then.
	SpoolFiles string `yaml:"spool_files"`
}

// compileSchema compiles one of the root schemas of docs/schema.
func compileSchema(name string) (*jsonschema.Schema, error) {
	file := name + ".schema.json"
	data, err := schema.FS.ReadFile(file)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	url := "https://eyelock.github.io/ynh/schema/" + file
	c := jsonschema.NewCompiler()
	if err := c.AddResource(url, doc); err != nil {
		return nil, err
	}
	return c.Compile(url)
}

// decodeYAML reads one YAML document, checks it against the named schema and
// decodes it into out.
func decodeYAML(data []byte, schemaName string, out any) error {
	var doc any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	asJSON, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	var v any
	if err := json.Unmarshal(asJSON, &v); err != nil {
		return err
	}
	sch, err := compileSchema(schemaName)
	if err != nil {
		return err
	}
	if err := sch.Validate(v); err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	return dec.Decode(out)
}

// LoadVectors reads every vector of dir, laid out as <spec>/<ID>.yaml, and
// checks each against the statements it names.
func LoadVectors(dir fs.FS, statements map[string][]Statement) ([]Vector, error) {
	var out []Vector
	err := fs.WalkDir(dir, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		v, err := loadVector(dir, p, statements)
		if err != nil {
			return fmt.Errorf("vector %s: %w", p, err)
		}
		out = append(out, v)
		return nil
	})
	return out, err
}

func loadVector(dir fs.FS, p string, statements map[string][]Statement) (Vector, error) {
	var v Vector
	spec, file := path.Split(p)
	spec = strings.TrimSuffix(spec, "/")
	id, isYAML := strings.CutSuffix(file, ".yaml")
	tagged, known := statements[spec]
	if !isYAML || !known {
		return v, fmt.Errorf("not <spec>/<ID>.yaml with a spec of %s", strings.Join(Specs, ", "))
	}
	data, err := fs.ReadFile(dir, p)
	if err != nil {
		return v, err
	}
	if err := decodeYAML(data, "conformance-vector", &v); err != nil {
		return v, err
	}
	v.Spec = spec
	if v.ID != id {
		return v, fmt.Errorf("id %q does not match the file name", v.ID)
	}
	for _, n := range v.Statements {
		if !slices.ContainsFunc(tagged, func(s Statement) bool { return s.ID == n && slices.Contains(s.Vectors, v.ID) }) {
			return v, fmt.Errorf("the spec has no statement %q tagged [%s]", n, v.ID)
		}
	}
	for _, c := range v.Cases {
		if err := c.check(); err != nil {
			return v, fmt.Errorf("case %q: %w", c.Name, err)
		}
	}
	return v, nil
}

// check refuses what the schema cannot: paths that leave the case's folders
// and names of CLI schemas that are not published.
func (c Case) check() error {
	patterns := []string{}
	if v := c.Expect.Vendor; v != nil {
		patterns = append(patterns, v.SpoolFiles)
	}
	if t := c.Expect.Telemetry; t != nil {
		patterns = append(patterns, t.FileNames)
		if t.Spool != "" {
			rest, ok := strings.CutPrefix(t.Spool, "{work}/")
			if !ok {
				rest, ok = strings.CutPrefix(t.Spool, "{home}/")
			}
			if !ok || !localName(rest) {
				return errors.New("expect.telemetry.spool: not a folder under {work} or {home}")
			}
		}
	}
	for _, p := range patterns {
		if _, err := regexp.Compile(p); err != nil {
			return fmt.Errorf("file name pattern: %w", err)
		}
	}
	trees := []map[string]File{c.Files}
	for name, commits := range c.Repos {
		if !localName(name) {
			return fmt.Errorf("repository name %q is not a plain name", name)
		}
		for _, rc := range commits {
			trees = append(trees, rc.Files)
		}
	}
	for _, tree := range trees {
		for p := range tree {
			if !localName(strings.TrimPrefix(p, "{home}/")) {
				return fmt.Errorf("file %q leaves its folder", p)
			}
		}
	}
	for _, name := range c.Allow {
		if _, ok := c.Repos[name]; !ok {
			return fmt.Errorf("allow: %q is not a repository of the case", name)
		}
	}
	for p := range c.Expect.Files {
		if !localName(strings.TrimPrefix(p, "{home}/")) {
			return errors.New("expect.files: a path leaves its folder")
		}
	}
	for stream, want := range map[string]any{"stdout": c.Expect.Stdout, "stderr": c.Expect.Stderr} {
		m, _ := want.(map[string]any)
		if name, ok := m["schema"].(string); ok {
			if _, err := clischema.Get(strings.TrimPrefix(name, "cli/")); err != nil {
				return fmt.Errorf("expect.%s: %w", stream, err)
			}
		}
	}
	return nil
}
