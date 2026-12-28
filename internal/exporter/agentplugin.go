package exporter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/eyelock/ynh/internal/agentplugin"
	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

// AgentPluginVendor is the ExportResult.Vendor value for a portable package.
const AgentPluginVendor = "agent-plugin"

// exportAgentPlugin writes one Agent Plugins package (agent-plugins.org,
// specification 1.0.0) to opts.OutputDir.
//
// The portable core is the same whatever vendors are selected: root
// plugin.json, skills/ and mcp.json. The selected vendors decide what else
// the package carries, each through its AgentPluginLayout: a client that
// loads the format gets its namespace directory and extension data; one
// that does not (Claude Code) gets its own manifest and legacy layout at the
// root, which the specification calls a compatibility package. The two
// never collide, because the portable files and every vendor's files have
// distinct names.
//
// The output is validated against the specification before this returns.
// A fatal finding is an error: ynh must not publish a package it would
// itself refuse to load.
func exportAgentPlugin(opts ExportOptions, hj *plugin.HarnessJSON, p *harness.Harness, hs assembler.HookSet, content []resolver.ResolvedContent, instructions []byte, vendors []string) ([]ExportResult, error) {
	out := opts.OutputDir
	result := ExportResult{Vendor: AgentPluginVendor, OutputDir: out}

	if err := os.RemoveAll(out); err != nil {
		return nil, fmt.Errorf("cleaning output: %w", err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, fmt.Errorf("creating output: %w", err)
	}

	// Portable core: skills. Only immediate children of skills/ are
	// discovered by a client (§7.1), which is also all ynh ever ships there.
	skillsOnly := map[string]string{"skills": "skills"}
	if err := copyContent(out, restrictContent(content, skillsOnly), skillsOnly, nil); err != nil {
		return nil, err
	}
	result.Skills = countDir(filepath.Join(out, "skills"))

	// AGENTS.md is not a portable component, but it is how ynh carries
	// instructions and what ynh reads back on import. It stays for Codex
	// too: a Codex plugin does not load it (warned below), but the package
	// is one portable tree.
	if len(instructions) > 0 {
		if err := os.WriteFile(filepath.Join(out, "AGENTS.md"), instructions, 0o644); err != nil {
			return nil, fmt.Errorf("writing AGENTS.md: %w", err)
		}
	}

	extensions := map[string]json.RawMessage{}
	carried := map[string]bool{} // artifact types some selected vendor receives
	hooksCarried := false
	var adapters []vendor.Adapter
	for _, v := range vendors {
		a, err := vendor.Get(v)
		if err != nil {
			return nil, err
		}
		adapters = append(adapters, a)
	}

	for _, a := range adapters {
		layout := a.AgentPluginLayout()
		name := a.Name()

		if len(instructions) > 0 && !vendor.ExportCarriesInstructions(a) {
			result.Warnings = append(result.Warnings, noInstructionsWarning(name))
		}

		// Non-portable artifacts and delegates, where the client can take them.
		if layout.ArtifactDir != "" {
			dirs := a.ExportArtifactDirs()
			if dirs == nil {
				dirs = a.ArtifactDirs()
			}
			delete(dirs, "skills")
			var transform assembler.ArtifactTransform
			if t, ok := a.(assembler.ArtifactTransformer); ok {
				transform = t.TransformArtifact
			}
			target := filepath.Join(out, filepath.FromSlash(layout.ArtifactDir))
			if len(dirs) > 0 {
				if err := copyContent(target, restrictContent(content, dirs), dirs, transform); err != nil {
					return nil, fmt.Errorf("%s artifacts: %w", name, err)
				}
			}
			for t := range dirs {
				carried[t] = true
			}
			if len(opts.delegates) > 0 && a.SupportsExportDelegates() {
				if err := WriteDelegates(target, opts.delegates, delegateCarrier(a)); err != nil {
					return nil, fmt.Errorf("%s delegates: %w", name, err)
				}
				result.Warnings = append(result.Warnings, DelegateMCPWarnings(opts.delegates, a)...)
				result.Warnings = append(result.Warnings, delegateContextWarnings(opts.delegates)...)
				carried["delegates"] = true
			}
			result.Agents += countDir(filepath.Join(target, "agents"))
		}

		// Hooks, in the vendor's plugin shape (commands anchored at the
		// plugin root, #498), at the place it reads them.
		if len(p.Hooks) > 0 {
			result.Warnings = append(result.Warnings, vendor.ExportHookWarnings(name, p.Hooks)...)
		}
		if len(p.Hooks) > 0 && layout.Hooks != "" {
			generate := a.GenerateHookConfig
			if ma, ok := a.(vendor.MCPAwareHooks); ok {
				generate = func(h map[string][]plugin.HookEntry) (map[string][]byte, error) {
					return ma.GenerateHookConfigForServers(h, hookServerNames(p, opts.delegates))
				}
			}
			if pg, ok := a.(PluginHookGenerator); ok {
				generate = pg.GeneratePluginHookConfig
			}
			files, err := generate(p.Hooks)
			if err != nil {
				return nil, fmt.Errorf("%s hooks: %w", name, err)
			}
			if data := singleFile(files); data != nil {
				if err := writeGeneratedFiles(out, map[string][]byte{filepath.FromSlash(layout.Hooks): data}); err != nil {
					return nil, err
				}
				hooksCarried = true
				if layout.HooksExtension && layout.Namespace != "" {
					ext, err := json.Marshal(map[string]string{"hooks": "./" + layout.Hooks})
					if err != nil {
						return nil, err
					}
					extensions[layout.Namespace] = ext
				}
			}
		}

		// MCP for a client that does not read the portable mcp.json, before
		// its manifest, which names the file only when it is there (#482).
		if len(p.MCPServers) > 0 && layout.MCP != "" {
			generate := a.GenerateMCPConfig
			if pg, ok := a.(PluginMCPGenerator); ok {
				generate = pg.GeneratePluginMCPConfig
			}
			servers, anchorWarnings := vendor.AnchorMCPServers(name, p.MCPServers)
			result.Warnings = append(result.Warnings, anchorWarnings...)
			files, err := generate(servers)
			if err != nil {
				return nil, fmt.Errorf("%s MCP config: %w", name, err)
			}
			if data := singleFile(files); data != nil {
				if err := writeGeneratedFiles(out, map[string][]byte{filepath.FromSlash(layout.MCP): data}); err != nil {
					return nil, err
				}
			}
		}

		// A client outside the format gets its own manifest and instruction
		// files at the root, written after its hooks and MCP files so the
		// manifest's pointers name what is there.
		if !layout.LoadsFormat {
			manifest, err := PluginManifest(a, hj, out)
			if err != nil {
				return nil, fmt.Errorf("%s manifest: %w", name, err)
			}
			if err := writeGeneratedFiles(out, manifest); err != nil {
				return nil, err
			}
			if len(instructions) > 0 && vendor.ExportCarriesInstructions(a) {
				if err := writeGeneratedFiles(out, a.GenerateSystemPrompt(instructions)); err != nil {
					return nil, err
				}
			}
		}
	}

	// The scripts the hooks run ship with the package, once: every vendor's
	// hook file anchors them at the same plugin root (#498).
	if hooksCarried {
		warnings, err := assembler.CopyHookScripts(p.Dir, out, hs, "the plugin")
		if err != nil {
			return nil, err
		}
		result.Warnings = append(result.Warnings, warnings...)
	}

	// Portable MCP configuration, pruned to the servers the format can
	// express, then the manifest.
	if len(p.MCPServers) > 0 {
		warnings, err := writePortableMCP(out, p.MCPServers, adapters)
		if err != nil {
			return nil, err
		}
		result.Warnings = append(result.Warnings, warnings...)
		// The portable mcp.json names a ./ command as the specification
		// defines it, so the script it names must be in the package.
		scriptWarnings, err := assembler.CopyMCPScripts(p.Dir, out, p.MCPServers, "the plugin")
		if err != nil {
			return nil, err
		}
		result.Warnings = append(result.Warnings, scriptWarnings...)
	}

	// A harness name starts with an alphanumeric (harness.LoadDir enforces
	// it), so normalisation always leaves something.
	name, ok := agentplugin.NormalizeName(hj.Name)
	if !ok {
		result.Warnings = append(result.Warnings, warn.Warning{
			Message: fmt.Sprintf("name %q is not a valid Agent Plugins name; exported as %q", hj.Name, name),
			Fix:     fmt.Sprintf("rename the harness to %q", name),
		})
	}
	manifest := agentplugin.Manifest{
		Schema:      agentplugin.PluginSchemaID,
		Name:        name,
		Version:     hj.Version,
		Description: hj.Description,
		Keywords:    hj.Keywords,
	}
	if hj.Author != nil {
		manifest.Author = &agentplugin.Author{Name: hj.Author.Name, Email: hj.Author.Email, URL: hj.Author.URL}
	}
	if len(extensions) > 0 {
		manifest.Extensions = extensions
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling plugin.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(out, agentplugin.ManifestFile), append(data, '\n'), 0o644); err != nil {
		return nil, fmt.Errorf("writing plugin.json: %w", err)
	}

	result.Warnings = append(result.Warnings, uncarriedWarnings(p, content, carried, hooksCarried, vendors)...)
	result.Warnings = append(result.Warnings, workspaceWarnings(p)...)
	for _, ns := range p.ImportedExtensions {
		if _, generated := extensions[ns]; !generated {
			// No fix: ynh generates every extension it emits, so none is carried over.
			result.Warnings = append(result.Warnings, warn.Warning{Message: fmt.Sprintf("extensions.%s from the imported package is not carried: ynh generates every extension it emits", ns)})
		}
	}

	// The conformance check: our own package must load under the rules we
	// hold everyone else to.
	for _, issue := range agentplugin.Validate(out) {
		if issue.Fatal {
			return nil, fmt.Errorf("exported package does not conform: %s", issue)
		}
		// No fix: a conformance issue in ynh's own output is a ynh bug, not an edit the user makes.
		result.Warnings = append(result.Warnings, warn.Warning{Message: "conformance: " + issue.String()})
	}

	return []ExportResult{result}, nil
}

// restrictContent narrows resolved content to the artifact types in dirs.
// A picked path names its type in its first segment, and CopyPicked refuses
// a type it has no directory for; here the portable core and each vendor's
// share are copied in separate passes with different type sets, so a pick
// outside the current set is simply not this pass's to copy. An entry whose
// picks all fall outside is dropped rather than left empty, because an
// entry with no picks means "copy everything".
func restrictContent(content []resolver.ResolvedContent, dirs map[string]string) []resolver.ResolvedContent {
	var out []resolver.ResolvedContent
	for _, rc := range content {
		if len(rc.Paths) == 0 {
			out = append(out, rc)
			continue
		}
		kept := rc
		kept.Paths = nil
		for _, p := range rc.Paths {
			if _, ok := dirs[harness.PickArtifactType(rc.BasePath, p)]; ok {
				kept.Paths = append(kept.Paths, p)
			}
		}
		if len(kept.Paths) > 0 {
			out = append(out, kept)
		}
	}
	return out
}

// singleFile returns the one file an adapter generated, whatever relative
// path it chose for its own layout; the caller decides where it goes in the
// package. Every hook and MCP generator writes exactly one file.
func singleFile(files map[string][]byte) []byte {
	var data []byte
	for _, d := range files {
		if data != nil && string(d) != string(data) {
			return data // distinct files: keep the first in map order; no adapter does this
		}
		data = d
	}
	return data
}

// envRef matches a ${VAR} reference. Clients expand only ${PLUGIN_ROOT} and
// ${PLUGIN_DATA} (§9.2); anything else reaches the server as literal text.
var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// writePortableMCP converts the harness servers to the portable mcp.json,
// keeping only the entries the format can express. It validates its own
// output through the same reader a client would use, so a server that would
// be skipped on load is left out here, with the reason as a warning.
func writePortableMCP(out string, servers map[string]plugin.MCPServer, adapters []vendor.Adapter) ([]warn.Warning, error) {
	cfg := agentplugin.MCPConfig{Schema: agentplugin.MCPSchemaID, Servers: map[string]agentplugin.Server{}}
	var warnings []warn.Warning
	names := make([]string, 0, len(servers))
	for n := range servers {
		names = append(names, n)
	}
	sort.Strings(names)

	cursorSelected := false
	for _, a := range adapters {
		if a.Name() == "cursor" {
			cursorSelected = true
		}
	}

	for _, n := range names {
		s := servers[n]
		ps := agentplugin.Server{
			Type:    s.Transport(),
			Command: s.Command,
			Args:    s.Args,
			Env:     s.Env,
			Cwd:     s.Cwd,
			URL:     s.URL,
			Headers: s.Headers,
		}
		// A bare relative working directory is the plugin-relative form
		// spelt without its ./, which is the one normalisation that is
		// unambiguous. Anything else is left for validation to judge.
		if ps.Cwd != "" && !strings.HasPrefix(ps.Cwd, "./") && !strings.HasPrefix(ps.Cwd, "${") && !filepath.IsAbs(ps.Cwd) && !strings.HasPrefix(ps.Cwd, "..") {
			ps.Cwd = "./" + ps.Cwd
		}
		cfg.Servers[n] = ps

		for _, field := range []struct {
			label string
			m     map[string]string
		}{{"env", s.Env}, {"headers", s.Headers}} {
			keys := make([]string, 0, len(field.m))
			for k := range field.m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				for _, m := range envRef.FindAllStringSubmatch(field.m[k], -1) {
					if v := m[1]; v != agentplugin.EnvRoot && v != agentplugin.EnvData {
						warnings = append(warnings, warn.Warning{
							Message: fmt.Sprintf("mcp server %q: %s.%s references ${%s}; Agent Plugins clients expand only ${PLUGIN_ROOT} and ${PLUGIN_DATA}, so the server will receive it literally", n, field.label, k, v),
							Fix:     fmt.Sprintf("set %s.%s of mcp server %q to a literal value, or to one that uses ${PLUGIN_ROOT} or ${PLUGIN_DATA}", field.label, k, n),
						})
					}
				}
			}
		}
		if cursorSelected && usesPlaceholders(ps) {
			// No fix: Cursor does not expand them, so no edit makes them work there.
			warnings = append(warnings, warn.Warning{Message: fmt.Sprintf("mcp server %q uses ${PLUGIN_ROOT} or ${PLUGIN_DATA}, which Cursor does not expand in an Agent Plugin's mcp.json", n)})
		}
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshalling mcp.json: %w", err)
	}
	parsed, diags, err := agentplugin.ParseMCP(out, data)
	if err != nil {
		return nil, fmt.Errorf("portable mcp.json: %w", err)
	}
	for _, d := range diags {
		// No fix: the diagnostic's own reason says what the format cannot express.
		warnings = append(warnings, warn.Warning{Message: "mcp server not portable, left out of mcp.json: " + strings.TrimPrefix(d.String(), agentplugin.MCPFile+" server ")})
	}
	if len(parsed.Servers) == 0 {
		return append(warnings, warn.Warning{Message: "no MCP server could be expressed portably; mcp.json not written"}), nil
	}
	if len(parsed.Servers) != len(cfg.Servers) {
		if data, err = json.MarshalIndent(parsed, "", "  "); err != nil {
			return nil, fmt.Errorf("marshalling mcp.json: %w", err)
		}
	}
	if err := os.WriteFile(filepath.Join(out, agentplugin.MCPFile), append(data, '\n'), 0o644); err != nil {
		return nil, fmt.Errorf("writing mcp.json: %w", err)
	}
	return warnings, nil
}

func usesPlaceholders(s agentplugin.Server) bool {
	has := func(v string) bool {
		return strings.Contains(v, agentplugin.PlaceholderRoot) || strings.Contains(v, agentplugin.PlaceholderData)
	}
	if has(s.Cwd) {
		return true
	}
	for _, a := range s.Args {
		if has(a) {
			return true
		}
	}
	for _, v := range s.Env {
		if has(v) {
			return true
		}
	}
	return false
}

// uncarriedWarnings names what the harness has that no selected vendor can
// receive from this package: agents, rules, commands, delegates and hooks are
// client-specific in Agent Plugins, so they travel only inside a namespace a
// selected client has published, or in a compatibility layer.
func uncarriedWarnings(p *harness.Harness, content []resolver.ResolvedContent, carried map[string]bool, hooksCarried bool, vendors []string) []warn.Warning {
	var warnings []warn.Warning
	for _, t := range []string{"agents", "rules", "commands"} {
		if carried[t] {
			continue
		}
		n := 0
		for _, rc := range content {
			n += countDir(harness.ArtifactDir(rc.BasePath, t))
		}
		if n > 0 {
			// No fix on the three below: no selected vendor can carry them in an Agent Plugin.
			warnings = append(warnings, warn.Warning{Message: fmt.Sprintf("%d %s not portable: no selected vendor (%s) carries them in an Agent Plugin", n, t, strings.Join(vendors, ", "))})
		}
	}
	if len(p.DelegatesTo) > 0 && !carried["delegates"] {
		warnings = append(warnings, warn.Warning{Message: fmt.Sprintf("%d delegates not portable: no selected vendor (%s) carries them in an Agent Plugin", len(p.DelegatesTo), strings.Join(vendors, ", "))})
	}
	if len(p.Hooks) > 0 && !hooksCarried {
		warnings = append(warnings, warn.Warning{Message: fmt.Sprintf("hooks not portable: no selected vendor (%s) loads them from an Agent Plugin", strings.Join(vendors, ", "))})
	}
	return warnings
}
