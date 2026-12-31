package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

// The content tier of the trust record (ynh #1026, K1). The run digest says
// what a harness can get executed; the content digests say what it tells the
// model: its instructions, skills (scripts and data included), agents, rules
// and commands. They are kept apart from Digest, so a content change never
// changes the run digest or its acceptance.
//
// One digest per source, so a report can name the source that changed: the
// harness itself, each include (within its pick list) and each native
// delegate. A source is fingerprinted as ynh would copy it, by logical path
// and bytes, before any vendor reshapes it, so the digest is the same for
// every vendor. An a2a delegate is not here: it is its own session, covered
// by its own record.

// contentScheme versions how a content digest is computed.
const contentScheme = 1

// contentSourceHarness names the harness's own source.
const contentSourceHarness = "harness"

// contentDigest is one source's content digest, as kept in a record.
type contentDigest struct {
	// Source is "harness", "include <chain>" or "delegate <name>".
	Source string `json:"source"`
	// Digest is "sha256:" and the hex of the source's files.
	Digest string `json:"digest"`
}

// contentArtifactTypes are the artifact types a source's folders hold.
var contentArtifactTypes = []string{"skills", "agents", "rules", "commands"}

// contentSrc is one source to fingerprint.
type contentSrc struct {
	name string
	base string
	// picks is the include's pick list; empty takes every artifact.
	picks []string
	// noInstructions leaves the instructions file out ("instructions": false).
	noInstructions bool
	// native reads the instructions as a native delegate does, which also
	// accepts CLAUDE.md.
	native bool
	// extra are further directories of the same source (a native delegate's
	// own includes), folded into the same digest.
	extra []contentSrc
}

// harnessContent returns the per-source content digests of p, sorted by
// source, and why they could not be read, if they could not.
func harnessContent(p *harness.Harness) ([]contentDigest, []string) {
	var srcs []contentSrc
	var problems []string
	srcs = append(srcs, contentSrc{name: contentSourceHarness, base: p.Dir})

	// One set across the harness and its profiles (D2): the includes any
	// profile adds count too.
	seen := map[string]bool{}
	addIncludes := func(h *harness.Harness) {
		if len(h.Includes) == 0 {
			return
		}
		resolved, err := resolver.ResolveIncludesLocal(h, harness.Selection{})
		if err != nil {
			problems = append(problems, fmt.Sprintf("includes: %v", err))
			return
		}
		for _, r := range resolved {
			name := "include " + r.Chain
			key := name + "\x00" + strings.Join(r.Content.Paths, "\x00")
			if seen[key] {
				continue
			}
			seen[key] = true
			if len(r.Content.Paths) > 0 {
				name += " (" + strings.Join(r.Content.Paths, ", ") + ")"
			}
			srcs = append(srcs, contentSrc{name: name, base: r.Content.BasePath, picks: r.Content.Paths, noInstructions: r.Content.NoInstructions})
		}
	}
	addIncludes(p)
	for _, name := range slices.Sorted(maps.Keys(p.Profiles)) {
		if r, err := harness.ResolveProfile(p, name); err == nil {
			addIncludes(r)
		}
	}

	flat, _, err := resolver.FlattenDelegatesBy(p.DelegatesTo, p.Dir, p.Name, p.Transport, true, resolver.ResolveDelegateLocal)
	if err != nil {
		problems = append(problems, fmt.Sprintf("delegates: %v", err))
	}
	for _, fd := range flat {
		d := contentSrc{name: "delegate " + fd.Harness.Name, base: fd.BasePath, native: true}
		if len(fd.Harness.Includes) > 0 {
			resolved, err := resolver.ResolveIncludesLocal(fd.Harness, harness.Selection{})
			if err != nil {
				problems = append(problems, fmt.Sprintf("delegate %s: includes: %v", fd.Harness.Name, err))
				continue
			}
			for _, r := range resolved {
				d.extra = append(d.extra, contentSrc{name: "include " + r.Chain, base: r.Content.BasePath, picks: r.Content.Paths, noInstructions: r.Content.NoInstructions})
			}
		}
		srcs = append(srcs, d)
	}
	if len(problems) > 0 {
		return nil, problems
	}

	var out []contentDigest
	names := map[string]bool{}
	for _, s := range srcs {
		if names[s.name] {
			continue
		}
		names[s.name] = true
		d, err := digestContent(s)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", s.name, err))
			continue
		}
		out = append(out, contentDigest{Source: s.name, Digest: d})
	}
	if len(problems) > 0 {
		return nil, problems
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Source < out[j].Source })
	return out, nil
}

// contentSetDigest is one digest over a record's per-source list, for the
// image label dev.ynh.harness.content-digest: it moves when any source's
// digest does, or a source is added or removed. "" for an empty list.
func contentSetDigest(list []contentDigest) string {
	if len(list) == 0 {
		return ""
	}
	h := sha256.New()
	field(h, fmt.Sprintf("ynh-content-set/%d", contentScheme))
	sorted := slices.Clone(list)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Source < sorted[j].Source })
	for _, c := range sorted {
		field(h, c.Source)
		field(h, c.Digest)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// digestContent fingerprints one source, and the sources folded into it.
func digestContent(s contentSrc) (string, error) {
	h := sha256.New()
	field(h, fmt.Sprintf("ynh-content/%d", contentScheme))
	for _, part := range append([]contentSrc{s}, s.extra...) {
		field(h, "source")
		field(h, part.name)
		files, err := contentFiles(part)
		if err != nil {
			return "", err
		}
		for _, f := range files {
			if err := writeContentFile(h, f); err != nil {
				return "", err
			}
		}
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// contentFile is one file of a source: its logical name, which does not
// depend on where the tree keeps its artifacts, and where it is.
type contentFile struct {
	name string
	path string
}

// contentFiles lists what ynh would copy from the source, sorted by logical
// name.
func contentFiles(s contentSrc) ([]contentFile, error) {
	byName := map[string]string{}
	add := func(name, path string) { byName[name] = path }

	if !s.noInstructions {
		for _, n := range instructionNames(s.native) {
			// Stat, as composition does: a link that leads to no file is
			// passed over for the next name.
			if _, err := os.Stat(filepath.Join(s.base, n)); err == nil {
				add(n, filepath.Join(s.base, n))
				break
			}
		}
	}

	// walk follows every link, to a file or a folder, as the copy does, so a
	// folder that is itself a link is read as what it leads to.
	var walk func(logical, dir string, ancestors []string) error
	walk = func(logical, dir string, ancestors []string) error {
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return err
		}
		// A link back to a folder already being read is listed, not followed.
		if slices.Contains(ancestors, resolved) {
			add(logical, dir)
			return nil
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() && e.Name() == ".git" {
				continue
			}
			name, path := logical+"/"+e.Name(), filepath.Join(dir, e.Name())
			if fi, err := os.Stat(path); err == nil && fi.IsDir() {
				if err := walk(name, path, append(ancestors, resolved)); err != nil {
					return err
				}
				continue
			}
			add(name, path)
		}
		return nil
	}
	addTree := func(logical, path string) error {
		fi, err := os.Stat(path)
		if err != nil {
			// A pick that is not there copies nothing now; a pick that
			// appears later changes the digest.
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if fi.IsDir() {
			return walk(logical, path, nil)
		}
		add(logical, path)
		return nil
	}

	if len(s.picks) == 0 {
		for _, typ := range contentArtifactTypes {
			dir := harness.ArtifactDir(s.base, typ)
			entries, err := os.ReadDir(dir)
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				return nil, err
			}
			for _, e := range entries {
				if err := addTree(typ+"/"+e.Name(), filepath.Join(dir, e.Name())); err != nil {
					return nil, err
				}
			}
		}
	} else {
		for _, pick := range s.picks {
			if harness.TopLevelSkill(s.base, pick) {
				name := filepath.ToSlash(filepath.Clean(pick))
				if err := addTree("skills/"+name, filepath.Join(s.base, name)); err != nil {
					return nil, err
				}
				continue
			}
			parts := strings.SplitN(filepath.ToSlash(pick), "/", 2)
			if len(parts) < 2 || !filepath.IsLocal(filepath.FromSlash(pick)) || !slices.Contains(contentArtifactTypes, parts[0]) {
				continue
			}
			if err := addTree(filepath.ToSlash(filepath.Clean(pick)), filepath.Join(harness.ArtifactDir(s.base, parts[0]), parts[1])); err != nil {
				return nil, err
			}
		}
	}

	out := make([]contentFile, 0, len(byName))
	for _, n := range slices.Sorted(maps.Keys(byName)) {
		out = append(out, contentFile{name: n, path: byName[n]})
	}
	return out, nil
}

// instructionNames are the instructions files a source may hold, first match
// wins, as ynh reads them: instructions.md, else AGENTS.md, and for a native
// delegate also CLAUDE.md.
func instructionNames(native bool) []string {
	names := []string{"instructions.md", "AGENTS.md"}
	if native {
		names = append(names, "CLAUDE.md")
	}
	return names
}

// writeContentFile adds one file to a digest. A link is followed wherever it
// leads, inside the source or out of it, because composition follows it: what
// the model is told is what is read. What is not a regular file is never
// opened, and says so in the digest, so changing it is noticed.
func writeContentFile(w io.Writer, f contentFile) error {
	field(w, f.name)
	fi, err := os.Stat(f.path)
	if err != nil {
		field(w, "skipped")
		field(w, "a link that does not resolve")
		return nil
	}
	if !fi.Mode().IsRegular() {
		field(w, "skipped")
		field(w, "not a regular file")
		return nil
	}
	file, err := os.Open(f.path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	fh := sha256.New()
	if _, err := io.Copy(fh, file); err != nil {
		return err
	}
	field(w, hex.EncodeToString(fh.Sum(nil)))
	return nil
}

// contentReport is the content block of a trust report: whether what the
// harness tells the model still matches what was accepted, one entry for each
// source. It never changes the state of the harness itself (D5).
type contentReport struct {
	// State is "unreviewed" (no record), "accepted" (every source matches) or
	// "changed" (at least one differs, or the record predates content
	// digests and so records none: fail closed, C3).
	State   string          `json:"state"`
	Sources []contentSource `json:"sources"`
	// Note says why a record with no content digests reads as changed.
	Note string `json:"note,omitempty"`
}

// contentSource is one source's state.
type contentSource struct {
	Source string `json:"source"`
	// State is "unreviewed", "accepted" or "changed" (differs from the record,
	// is new to it, or is gone from the harness).
	State          string `json:"state"`
	Digest         string `json:"digest"`
	AcceptedDigest string `json:"accepted_digest,omitempty"`
}

const (
	contentUnreviewed = "unreviewed"
	contentAccepted   = "accepted"
	contentChanged    = "changed"
	contentUnreadable = "unreadable"
)

const contentPredatesNote = "this record was written before content digests existed, so its content reads as changed until it is accepted again"

// contentStatus compares the current per-source digests with a record's.
// haveRecord is false when nothing is accepted.
func contentStatus(current []contentDigest, rec trustRecord, haveRecord bool) *contentReport {
	r := &contentReport{State: contentUnreviewed, Sources: []contentSource{}}
	accepted := map[string]string{}
	for _, c := range rec.Content {
		accepted[c.Source] = c.Digest
	}
	for _, c := range current {
		cs := contentSource{Source: c.Source, Digest: c.Digest, State: contentUnreviewed}
		if haveRecord {
			acc, ok := accepted[c.Source]
			switch {
			case ok && acc == c.Digest:
				cs.State = contentAccepted
			default:
				cs.State = contentChanged
				cs.AcceptedDigest = acc
			}
		}
		r.Sources = append(r.Sources, cs)
	}
	if !haveRecord {
		return r
	}
	r.State = contentAccepted
	for _, s := range r.Sources {
		if s.State != contentAccepted {
			r.State = contentChanged
		}
	}
	// A source the record kept that is gone now is a change too.
	for _, src := range slices.Sorted(maps.Keys(accepted)) {
		if !slices.ContainsFunc(current, func(c contentDigest) bool { return c.Source == src }) {
			r.Sources = append(r.Sources, contentSource{Source: src, State: contentChanged, AcceptedDigest: accepted[src]})
			r.State = contentChanged
		}
	}
	if len(rec.Content) == 0 {
		r.State = contentChanged
		r.Note = contentPredatesNote
	}
	return r
}

// withContentProblems turns a content report into "unreadable" when the content
// could not be read, naming why and the files' own fix. It leaves the
// harness's state alone.
func withContentProblems(r *contentReport, problems []string) *contentReport {
	if len(problems) == 0 {
		return r
	}
	return &contentReport{
		State:   contentUnreadable,
		Sources: []contentSource{},
		Note:    "content could not be read, so it is not compared: " + strings.Join(problems, "; ") + ". Make the file readable; this does not change the harness's state",
	}
}

// changedSources names the sources whose content differs from the record.
func (r *contentReport) changedSources() []string {
	var out []string
	if r == nil {
		return nil
	}
	for _, s := range r.Sources {
		if s.State == contentChanged {
			out = append(out, s.Source)
		}
	}
	return out
}

// printContentSection writes the content block of `trust show`.
func printContentSection(w io.Writer, r *contentReport) {
	if r == nil || (len(r.Sources) == 0 && r.State != contentUnreadable) {
		return
	}
	_, _ = fmt.Fprintf(w, "\nContent (instructions, skills, agents, rules and commands), by source: %s\n\n", r.State)
	for _, s := range r.Sources {
		_, _ = fmt.Fprintf(w, "  %-9s %s\n", s.State, s.Source)
	}
	if r.Note != "" {
		_, _ = fmt.Fprintf(w, "\n  %s.\n", r.Note)
	}
}
