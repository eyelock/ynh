package conformance

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

// Specs are the specifications that carry tagged statements, each named for its
// document.
var Specs = []string{"harness-manifest", "structured-output", "marketplace", "telemetry"}

// Statement is one tagged statement of a spec document.
type Statement struct {
	// ID is the statement's number (2.1). A tagged table row is its section's
	// number and the row's first cell (4 ls).
	ID string
	// Vectors are the vector ids the statement is tagged with.
	Vectors []string
	// Untestable is the spec's reason, when it says the statement has no vector.
	Untestable string
}

var (
	numberedRe  = regexp.MustCompile(`^(\d+(?:\.\d+)+)\. `)
	headingRe   = regexp.MustCompile(`^#{2,} +(?:(\d+(?:\.\d+)*)\.? +)?(.*)$`)
	tagRe       = regexp.MustCompile("`\\[(V-[A-Z0-9-]+|untestable:[^`]*)\\]`")
	codeSpanRe  = regexp.MustCompile("`([^`]*)`")
	spaceRunsRe = regexp.MustCompile(`\s+`)
)

// Statements reads the tagged statements of one spec document from docs.
//
// A statement starts at a numbered paragraph or numbered heading and runs to
// the next one. Sections about the vectors themselves are not read: their tags
// are examples and indexes, not statements.
func Statements(docs fs.FS, spec string) ([]Statement, error) {
	data, err := fs.ReadFile(docs, spec+".md")
	if err != nil {
		return nil, fmt.Errorf("reading spec %s: %w", spec, err)
	}

	var (
		out     []Statement
		id      string
		section string
		skip    bool
		block   []string
	)
	flush := func() {
		if id != "" {
			if s, ok := tagged(id, strings.Join(block, " ")); ok {
				out = append(out, s)
			}
		}
		id, block = "", nil
	}
	for _, line := range strings.Split(string(data), "\n") {
		if m := headingRe.FindStringSubmatch(line); m != nil {
			flush()
			section, id = m[1], m[1]
			skip = strings.Contains(m[2], "Vector")
			if skip {
				id = ""
			}
			continue
		}
		if skip {
			continue
		}
		if m := numberedRe.FindStringSubmatch(line); m != nil {
			flush()
			id = m[1]
		}
		if strings.HasPrefix(line, "|") {
			cells := strings.Split(strings.Trim(line, "|"), "|")
			name := strings.TrimSpace(codeSpanRe.ReplaceAllString(cells[0], "$1"))
			if s, ok := tagged(section+" "+name, line); ok {
				out = append(out, s)
			}
			continue
		}
		block = append(block, line)
	}
	flush()
	return out, nil
}

// tagged returns the statement id with the tags found in text, if any.
func tagged(id, text string) (Statement, bool) {
	s := Statement{ID: id}
	seen := map[string]bool{}
	for _, m := range tagRe.FindAllStringSubmatch(text, -1) {
		tag := m[1]
		if reason, ok := strings.CutPrefix(tag, "untestable:"); ok {
			s.Untestable = strings.TrimSpace(spaceRunsRe.ReplaceAllString(reason, " "))
		} else if !seen[tag] {
			seen[tag] = true
			s.Vectors = append(s.Vectors, tag)
		}
	}
	return s, len(s.Vectors) > 0 || s.Untestable != ""
}
