package main

import (
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/plugin"
)

// The tool lists of a harness (ynh #1503). A deny only narrows a run and an
// allow list only limits a server, so neither is in the digest: adding a deny
// must cost nobody an acceptance. Removing a deny, or widening an allow list,
// does widen a run, and a digest cannot tell the two directions apart. So the
// trust record keeps the lists, and every gate compares them with the harness.

// toolView is the tool lists of one resolved view of a harness, as a run of it
// would apply them.
type toolView struct {
	// Profile is empty for the harness itself.
	Profile string
	// Session is the top-level tools.deny.
	Session []string
	// Servers holds every MCP server the run composes, with its tools block,
	// nil when it has none. A native delegate's servers are not among them.
	Servers map[string]*plugin.MCPToolFilter
}

// toolDenyView is the denied tools of the harness, or of a profile whose denies
// differ from the harness's.
type toolDenyView struct {
	Profile string              `json:"profile,omitempty"`
	Session []string            `json:"session"`
	Servers map[string][]string `json:"servers"`
}

// toolAllowView is the tools.allow lists of the harness's servers, or of a
// profile whose lists differ. Only servers with a non-empty list are in it.
type toolAllowView struct {
	Profile string              `json:"profile,omitempty"`
	Servers map[string][]string `json:"servers"`
}

// removedDeny is a tool that was denied at acceptance and no longer is.
type removedDeny struct {
	Profile string `json:"profile,omitempty"`
	// Server is empty for the top-level tools.deny.
	Server string `json:"server,omitempty"`
	Tool   string `json:"tool"`
}

// widenedAllow is a server that now allows more than at acceptance: one tool
// more, or All when its list is gone.
type widenedAllow struct {
	Profile string `json:"profile,omitempty"`
	Server  string `json:"server"`
	Tool    string `json:"tool,omitempty"`
	All     bool   `json:"all,omitempty"`
}

func toolViewOf(profile string, session []string, servers map[string]plugin.MCPServer) toolView {
	v := toolView{Profile: profile, Session: session, Servers: map[string]*plugin.MCPToolFilter{}}
	for name, s := range servers {
		v.Servers[name] = s.Tools
	}
	return v
}

func sortedSet(in []string) []string {
	out := append([]string{}, in...)
	slices.Sort(out)
	return slices.Compact(out)
}

// denyViews is the tools_deny of a record: the harness's entry and one for each
// profile that differs from it, or empty (never nil, which marks a record from
// before the field) when nothing is denied.
func denyViews(views []toolView) []toolDenyView {
	out := []toolDenyView{}
	denies := false
	var base toolDenyView
	for _, v := range views {
		e := toolDenyView{Profile: v.Profile, Session: sortedSet(v.Session), Servers: map[string][]string{}}
		for name, f := range v.Servers {
			if f != nil && len(f.Deny) > 0 {
				e.Servers[name] = sortedSet(f.Deny)
			}
		}
		denies = denies || len(e.Session) > 0 || len(e.Servers) > 0
		if v.Profile == "" {
			base = e
		} else if slices.Equal(e.Session, base.Session) && reflect.DeepEqual(e.Servers, base.Servers) {
			continue
		}
		out = append(out, e)
	}
	if !denies {
		return []toolDenyView{}
	}
	return out
}

// allowViews is the tools_allow of a record, built as denyViews is.
func allowViews(views []toolView) []toolAllowView {
	out := []toolAllowView{}
	allows := false
	var base toolAllowView
	for _, v := range views {
		e := toolAllowView{Profile: v.Profile, Servers: map[string][]string{}}
		for name, f := range v.Servers {
			if f != nil && len(f.Allow) > 0 {
				e.Servers[name] = sortedSet(f.Allow)
			}
		}
		allows = allows || len(e.Servers) > 0
		if v.Profile == "" {
			base = e
		} else if reflect.DeepEqual(e.Servers, base.Servers) {
			continue
		}
		out = append(out, e)
	}
	if !allows {
		return []toolAllowView{}
	}
	return out
}

// recordTools writes the tool lists of set into r. Every route that makes a
// trust record calls it.
func (r *trustRecord) recordTools(set trustSet) {
	r.ToolsDeny, r.ToolsAllow = denyViews(set.Tools), allowViews(set.Tools)
}

// toolChanges compares rec's lists with the views the harness has now. A view's
// baseline is the recorded entry for its profile, else the harness's own. A
// server the view no longer has is skipped: the digest decides that. A record
// from before the lists has none, so nothing is found. A tool removed or added
// in several views is listed once, for the first of them.
func toolChanges(rec trustRecord, views []toolView) (removed []removedDeny, widened []widenedAllow) {
	seen := map[[2]string]bool{}
	deny := func(profile, server, tool string) {
		if k := [2]string{server, tool}; !seen[k] {
			seen[k] = true
			removed = append(removed, removedDeny{Profile: profile, Server: server, Tool: tool})
		}
	}
	allowed := map[[2]string]bool{}
	allow := func(w widenedAllow) {
		if k := [2]string{w.Server, w.Tool}; !allowed[k] {
			allowed[k] = true
			widened = append(widened, w)
		}
	}
	for _, v := range views {
		d := baselineFor(rec.ToolsDeny, v.Profile, func(e toolDenyView) string { return e.Profile })
		for _, tool := range d.Session {
			if !slices.Contains(v.Session, tool) {
				deny(v.Profile, "", tool)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(d.Servers)) {
			f, has := v.Servers[name]
			if !has {
				continue
			}
			for _, tool := range d.Servers[name] {
				if f == nil || !slices.Contains(f.Deny, tool) {
					deny(v.Profile, name, tool)
				}
			}
		}
		a := baselineFor(rec.ToolsAllow, v.Profile, func(e toolAllowView) string { return e.Profile })
		for _, name := range slices.Sorted(maps.Keys(a.Servers)) {
			f, has := v.Servers[name]
			if !has {
				continue
			}
			if f == nil || len(f.Allow) == 0 {
				allow(widenedAllow{Profile: v.Profile, Server: name, All: true})
				continue
			}
			for _, tool := range sortedSet(f.Allow) {
				if !slices.Contains(a.Servers[name], tool) {
					allow(widenedAllow{Profile: v.Profile, Server: name, Tool: tool})
				}
			}
		}
	}
	return removed, widened
}

func baselineFor[T any](entries []T, profile string, of func(T) string) T {
	var base T
	for _, e := range entries {
		switch of(e) {
		case profile:
			return e
		case "":
			base = e
		}
	}
	return base
}

// listsUnrecorded reports whether rec predates the lists and the harness has
// something they would cover: a server, or a denied tool.
func listsUnrecorded(rec trustRecord, views []toolView) bool {
	if rec.ToolsDeny != nil && rec.ToolsAllow != nil {
		return false
	}
	return slices.ContainsFunc(views, func(v toolView) bool { return len(v.Session) > 0 || len(v.Servers) > 0 })
}

const unrecordedListsNote = "Your acceptance predates the record of tool lists, so a removed tools.deny entry or a\n" +
	"wider tools.allow list is not noticed until you accept it again."

// toolReasons says, one line each, why the lists no longer match what was
// accepted on date. Empty when they do.
func toolReasons(date string, removed []removedDeny, widened []widenedAllow) []string {
	var out []string
	if len(removed) > 0 {
		names := make([]string, len(removed))
		for i, r := range removed {
			names[i] = r.Tool
			if r.Server != "" {
				names[i] += " (MCP server " + r.Server + ")"
			}
			names[i] += scopeSuffix(r.Profile)
		}
		out = append(out, fmt.Sprintf("it no longer denies tools it denied when you accepted it on %s: %s", date, strings.Join(names, ", ")))
	}
	if len(widened) > 0 {
		names := make([]string, len(widened))
		for i, w := range widened {
			tool := w.Tool
			if w.All {
				tool = "all tools"
			}
			names[i] = tool + " (MCP server " + w.Server + ")" + scopeSuffix(w.Profile)
		}
		out = append(out, fmt.Sprintf("it allows more tools than when you accepted it on %s: %s", date, strings.Join(names, ", ")))
	}
	return out
}

func (s trustStatus) toolReasons() []string {
	return toolReasons(s.AcceptedAt, s.ToolsDenyRemoved, s.ToolsAllowWidened)
}

// executesDiffers reports whether a changed state is down to anything but the
// tool lists: the digest, or where the harness was installed from.
func (s trustStatus) executesDiffers() bool {
	return s.Digest != s.AcceptedDigest || s.Moved != ""
}

// printToolLists lists what the harness denies and what its servers allow.
func printToolLists(w io.Writer, denies []toolDenyView, allows []toolAllowView) {
	if len(denies) > 0 {
		_, _ = fmt.Fprintf(w, "\nTools denied (removing one needs a new accept):\n\n")
		for _, d := range denies {
			if len(d.Session) == 0 && len(d.Servers) == 0 {
				_, _ = fmt.Fprintf(w, "  (none)%s\n", scopeSuffix(d.Profile))
			}
			if len(d.Session) > 0 {
				_, _ = fmt.Fprintf(w, "  %s%s\n", strings.Join(d.Session, ", "), scopeSuffix(d.Profile))
			}
			for _, name := range slices.Sorted(maps.Keys(d.Servers)) {
				_, _ = fmt.Fprintf(w, "  MCP server %s: %s%s\n", name, strings.Join(d.Servers[name], ", "), scopeSuffix(d.Profile))
			}
		}
	}
	if len(allows) > 0 {
		_, _ = fmt.Fprintf(w, "\nTools allowed, per MCP server (widening a list needs a new accept):\n\n")
		for _, a := range allows {
			if len(a.Servers) == 0 {
				_, _ = fmt.Fprintf(w, "  (no list)%s\n", scopeSuffix(a.Profile))
			}
			for _, name := range slices.Sorted(maps.Keys(a.Servers)) {
				_, _ = fmt.Fprintf(w, "  MCP server %s: %s%s\n", name, strings.Join(a.Servers[name], ", "), scopeSuffix(a.Profile))
			}
		}
	}
}
