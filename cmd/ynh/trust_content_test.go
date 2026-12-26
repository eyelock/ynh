package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/clischema"
	"github.com/eyelock/ynh/internal/harness"
)

func writeTree(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func contentMap(t *testing.T, h *harness.Harness) map[string]string {
	t.Helper()
	got, problems := harnessContent(h)
	if len(problems) > 0 {
		t.Fatalf("content problems: %v", problems)
	}
	m := map[string]string{}
	for _, c := range got {
		m[c.Source] = c.Digest
	}
	return m
}

// changed names the sources whose digest differs between two reads.
func changedSources(a, b map[string]string) []string {
	var out []string
	for k, v := range b {
		if a[k] != v {
			out = append(out, k)
		}
	}
	return out
}

var contentFiles1 = []string{
	"skills/a/SKILL.md",
	"skills/a/scripts/run.sh",
	"skills/a/data/table.csv",
	"agents/helper.md",
	"rules/style.md",
	"commands/go.md",
}

func seedContent(t *testing.T, root string) {
	t.Helper()
	for _, f := range contentFiles1 {
		writeTree(t, root, f, "v1 "+f)
	}
	writeTree(t, root, "AGENTS.md", "v1 instructions")
}

// Changing one file of the harness's own content, of any kind, changes that
// source's digest and no other.
func TestContentDigestMovesWithEachKindOfOwnFile(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	seedContent(t, root)
	writeTree(t, filepath.Join(root, "inc"), "skills/x/SKILL.md", "inc v1")
	h := &harness.Harness{Name: "h", Dir: root, Includes: []harness.Include{{GitSource: harness.GitSource{Local: "inc"}}}}

	for _, f := range append([]string{"AGENTS.md"}, contentFiles1...) {
		before := contentMap(t, h)
		writeTree(t, root, f, "v2 changed")
		after := contentMap(t, h)
		got := changedSources(before, after)
		if len(got) != 1 || got[0] != contentSourceHarness {
			t.Errorf("changing %s: sources changed %v, want only %q", f, got, contentSourceHarness)
		}
	}
}

// An include counts only within its pick list, and its instructions file
// counts when the include brings it.
func TestContentDigestOfIncludeFollowsItsPickList(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	writeTree(t, root, "AGENTS.md", "own")
	inc := filepath.Join(root, "inc")
	writeTree(t, inc, "skills/a/SKILL.md", "a v1")
	writeTree(t, inc, "skills/a/scripts/run.sh", "run v1")
	writeTree(t, inc, "skills/b/SKILL.md", "b v1")
	writeTree(t, inc, "agents/x.md", "x v1")
	h := &harness.Harness{Name: "h", Dir: root, Includes: []harness.Include{{
		GitSource: harness.GitSource{Local: "inc"}, Pick: []string{"skills/a"},
	}}}

	for _, f := range []string{"skills/a/SKILL.md", "skills/a/scripts/run.sh"} {
		before := contentMap(t, h)
		writeTree(t, inc, f, "changed")
		got := changedSources(before, contentMap(t, h))
		if len(got) != 1 || !strings.HasPrefix(got[0], "include ") {
			t.Errorf("changing picked %s: changed %v, want that one include", f, got)
		}
	}
	for _, f := range []string{"skills/b/SKILL.md", "agents/x.md"} {
		before := contentMap(t, h)
		writeTree(t, inc, f, "changed outside the pick list")
		if got := changedSources(before, contentMap(t, h)); len(got) != 0 {
			t.Errorf("changing %s, outside the pick list, moved %v", f, got)
		}
	}

	// The include's instructions file is composed whatever it picks, so it
	// counts; "instructions": false takes it out.
	before := contentMap(t, h)
	writeTree(t, inc, "AGENTS.md", "instructions v2")
	if got := changedSources(before, contentMap(t, h)); len(got) != 1 {
		t.Errorf("a picked include's instructions: changed %v, want one include", got)
	}
	off := false
	h.Includes[0].Instructions = &off
	before = contentMap(t, h)
	writeTree(t, inc, "AGENTS.md", "instructions v3")
	if got := changedSources(before, contentMap(t, h)); len(got) != 0 {
		t.Errorf("instructions: false, but its instructions moved %v", got)
	}
	h.Includes[0].Instructions = nil

	// With no pick list, everything it would copy counts, instructions too.
	all := &harness.Harness{Name: "h", Dir: root, Includes: []harness.Include{{GitSource: harness.GitSource{Local: "inc"}}}}
	for _, f := range []string{"skills/b/SKILL.md", "agents/x.md", "AGENTS.md"} {
		before := contentMap(t, all)
		writeTree(t, inc, f, "changed again "+f)
		if got := changedSources(before, contentMap(t, all)); len(got) != 1 {
			t.Errorf("no pick list, changing %s: changed %v, want one include", f, got)
		}
	}
}

// A native delegate's own files, CLAUDE.md among them, are covered by its
// parent's record; an a2a delegate's are not.
func TestContentDigestCoversNativeDelegateNotA2A(t *testing.T) {
	h, write := ownRepoWithDelegate(t, "")
	repo := h.Dir
	del := filepath.Join(repo, "harnesses", "del")
	commit := func() {
		gitRun(t, repo, "add", "-A")
		gitRun(t, repo, "commit", "-q", "-m", "c")
	}
	_ = write
	writeTree(t, del, "skills/s/SKILL.md", "v1")
	writeTree(t, del, "agents/a.md", "v1")
	writeTree(t, del, "rules/r.md", "v1")
	writeTree(t, del, "commands/c.md", "v1")
	writeTree(t, del, "CLAUDE.md", "v1")
	commit()

	for _, f := range []string{"skills/s/SKILL.md", "agents/a.md", "rules/r.md", "commands/c.md", "CLAUDE.md"} {
		before := contentMap(t, h)
		if _, ok := before["delegate del"]; !ok {
			t.Fatalf("no delegate source in %v", before)
		}
		writeTree(t, del, f, "v2 "+f)
		commit()
		got := changedSources(before, contentMap(t, h))
		if len(got) != 1 || got[0] != "delegate del" {
			t.Errorf("changing %s: changed %v, want only the delegate", f, got)
		}
	}

	// An a2a entry is its own session: not read here, not a source.
	h.DelegatesTo[0].Transport = harness.TransportA2A
	m := contentMap(t, h)
	if _, ok := m["delegate del"]; ok || len(m) != 1 {
		t.Errorf("an a2a delegate is in the parent's content: %v", m)
	}
}

// The digest reads source files, so no vendor choice reaches it.
func TestContentDigestIsTheSameForEveryVendor(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	seedContent(t, root)
	h := &harness.Harness{Name: "h", Dir: root}
	t.Setenv("YNH_VENDOR", "claude")
	a := contentMap(t, h)
	t.Setenv("YNH_VENDOR", "codex")
	if changedSources(a, contentMap(t, h)) != nil {
		t.Error("the vendor moved the content digest")
	}
	h.DefaultVendor = "cursor"
	if changedSources(a, contentMap(t, h)) != nil {
		t.Error("default_vendor moved the content digest")
	}
}

// A content change is reported by trust show, naming the source, without
// moving the run digest or the harness's state; a record from before reads as
// changed, and what is accepted records one digest each source.
func TestTrustShowReportsContentChangePerSource(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	seedContent(t, root)
	writeTree(t, filepath.Join(root, "inc"), "skills/x/SKILL.md", "inc v1")
	h := hookHarness("ynm hook a")
	h.Dir = root
	h.Includes = []harness.Include{{GitSource: harness.GitSource{Local: "inc"}}}

	empty := trustStore{Harnesses: map[string]trustRecord{}}
	st := trustStatusFor("id", h, empty, nil)
	if st.Content == nil || st.Content.State != contentUnreviewed || len(st.Content.Sources) != 2 {
		t.Fatalf("unreviewed content block: %+v", st.Content)
	}

	rec := newAcceptance(h, harnessExecutables(h), viaAccept, "2026-12-18T00:00:00Z")
	if len(rec.Content) != 2 {
		t.Fatalf("record holds %d content digests, want 2", len(rec.Content))
	}
	store := trustStore{Harnesses: map[string]trustRecord{"id": rec}}
	ok := trustStatusFor("id", h, store, nil)
	if ok.State != trustAccepted || ok.Content.State != contentAccepted {
		t.Fatalf("freshly accepted: state %q content %+v", ok.State, ok.Content)
	}

	writeTree(t, filepath.Join(root, "inc"), "skills/x/SKILL.md", "inc v2")
	st2 := trustStatusFor("id", h, store, nil)
	if st2.State != trustAccepted || st2.Digest != ok.Digest {
		t.Errorf("a content change moved the run digest or state: %q", st2.State)
	}
	if got := st2.Content.changedSources(); st2.Content.State != contentChanged || len(got) != 1 || !strings.HasPrefix(got[0], "include ") {
		t.Errorf("content %+v, changed %v", st2.Content, got)
	}
	if out := showText(t, st2); !strings.Contains(out, "changed   include") || !strings.Contains(out, "accepted  harness") {
		t.Errorf("trust show does not say which source changed:\n%s", out)
	}
	var ls bytes.Buffer
	if err := printTrustList(&ls, []trustStatus{st2}); err != nil {
		t.Fatal(err)
	}
	if out := ls.String(); !strings.Contains(out, "accepted (content changed)") || !strings.Contains(out, "'ynh trust accept <harness>' restores it") {
		t.Errorf("trust ls does not show the content change:\n%s", out)
	}
	ls.Reset()
	if err := printTrustList(&ls, []trustStatus{ok}); err != nil {
		t.Fatal(err)
	}
	if out := ls.String(); strings.Contains(out, "content changed") {
		t.Errorf("trust ls reports a change where there is none:\n%s", out)
	}
	raw, err := json.Marshal(st2)
	if err != nil || !strings.Contains(string(raw), `"content":{"state":"changed"`) {
		t.Errorf("json: %v %s", err, raw)
	}

	// A record written before content digests: changed, with the reason.
	old := rec
	old.Content = nil
	pre := trustStatusFor("id", h, trustStore{Harnesses: map[string]trustRecord{"id": old}}, nil)
	if pre.Content.State != contentChanged || pre.Content.Note == "" {
		t.Errorf("a pre-content record must read as changed: %+v", pre.Content)
	}
}

func TestContentReadFailureStaysOutOfRunState(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	t.Setenv("YNH_HOME", t.TempDir())
	root := t.TempDir()
	seedContent(t, root)
	data := filepath.Join(root, "skills/s1/data.txt")
	writeTree(t, root, "skills/s1/data.txt", "data")
	h := hookHarness("ynm hook a")
	h.Dir = root

	rec := newAcceptance(h, harnessExecutables(h), viaAccept, "2026-12-18T00:00:00Z")
	store := trustStore{Harnesses: map[string]trustRecord{"id": rec}}
	if err := os.Chmod(data, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(data, 0o600) })

	set := harnessExecutables(h)
	if len(set.Problems) != 0 {
		t.Fatalf("a content read error must not make the run set unavailable: %v", set.Problems)
	}
	st := trustStatusFor("id", h, store, nil)
	if st.State != trustAccepted {
		t.Errorf("state %q, want accepted: a content read failure must not move it", st.State)
	}
	if st.Content == nil || st.Content.State != contentUnreadable || !strings.Contains(st.Content.Note, "data.txt") {
		t.Errorf("content block must name the unreadable file: %+v", st.Content)
	}
	if out := showText(t, st); !strings.Contains(out, "unreadable") || !strings.Contains(out, "data.txt") {
		t.Errorf("trust show hides the content read failure:\n%s", out)
	}

	// The unreadable state is in the published schemas: the same status as JSON
	// validates, as the goldens do.
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"state":"unreadable"`) {
		t.Fatalf("fixture has no unreadable content: %s", raw)
	}
	// trust-show takes the one status; trust takes a list of them.
	for name, doc := range map[string]any{"trust-show": v, "trust": []any{v}} {
		schema, err := clischema.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(doc); err != nil {
			t.Errorf("%s schema rejects unreadable content: %v\n%s", name, err, raw)
		}
	}
}
