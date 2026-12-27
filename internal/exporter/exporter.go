package exporter

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

// VendorExporter describes the vendor capabilities that the exporter needs.
// Consumers define their own narrow interface rather than depending on the
// full vendor.Adapter.
type VendorExporter interface {
	// ArtifactDirs maps artifact types to their directory names.
	ArtifactDirs() map[string]string
	// ExportArtifactDirs returns restricted artifact dirs for export, or nil to use ArtifactDirs().
	ExportArtifactDirs() map[string]string
	// SupportsExportDelegates reports whether this vendor supports delegates in exports.
	SupportsExportDelegates() bool
	// GenerateSystemPrompt produces vendor-native instruction files.
	GenerateSystemPrompt(content []byte) map[string][]byte
	// GeneratePluginManifest produces vendor-native plugin manifest files.
	GeneratePluginManifest(hj *plugin.HarnessJSON, outputDir string) (map[string][]byte, error)
	// GenerateHookConfig translates canonical hooks to vendor-native config.
	GenerateHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error)
	// GenerateMCPConfig translates MCP servers to vendor-native config.
	GenerateMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error)
	// AgentPluginLayout describes the vendor's place in a portable Agent Plugins package.
	AgentPluginLayout() vendor.AgentPluginLayout
}

// PluginHookGenerator is implemented by a vendor whose plugin package carries
// hooks at a different path from the one its project sessions read. Claude,
// Codex and Cursor all do: a session reads .claude/hooks/hooks.json,
// .codex/hooks.json or .cursor/hooks.json, while a plugin carries
// hooks/<vendor>.json, named by the vendor's manifest "hooks" field. An export
// is a plugin, so it uses this path when the vendor offers one, and
// GenerateHookConfig otherwise.
type PluginHookGenerator interface {
	GeneratePluginHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error)
}

// PluginMCPGenerator is implemented by a vendor whose plugin package carries
// MCP servers at a different path from the one its project sessions read.
// Claude: a session reads .claude/.mcp.json, a plugin mcp/claude.json, named
// by its manifest (#481). Cursor: a project reads .cursor/mcp.json, a plugin
// mcp.json (#470). Copilot: a run dir carries .copilot/.mcp.json, a plugin
// .github/mcp.json (#471). An export is a plugin, so it uses this path when
// the vendor offers one, and GenerateMCPConfig otherwise.
type PluginMCPGenerator interface {
	GeneratePluginMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error)
}

// ExportManifestGenerator is implemented by a vendor whose run-dir layout puts
// its manifest somewhere other than the plugin root. Copilot is the case: a
// run dir nests the plugin under .copilot/, an export does not. An export
// asks for its own layout explicitly rather than having the vendor guess it
// from the files present (#471).
type ExportManifestGenerator interface {
	GenerateExportPluginManifest(hj *plugin.HarnessJSON, outputDir string) (map[string][]byte, error)
}

// PluginManifest returns a vendor's manifest files for an exported plugin
// rooted at outputDir: the export layout when the vendor distinguishes one,
// GeneratePluginManifest otherwise. Marketplace builds use it too.
func PluginManifest(adapter VendorExporter, hj *plugin.HarnessJSON, outputDir string) (map[string][]byte, error) {
	if eg, ok := adapter.(ExportManifestGenerator); ok {
		return eg.GenerateExportPluginManifest(hj, outputDir)
	}
	return adapter.GeneratePluginManifest(hj, outputDir)
}

// ExportMode controls the output layout.
type ExportMode int

const (
	// ModePerVendor creates separate dirs: output/claude/, output/cursor/, output/codex/
	ModePerVendor ExportMode = iota
	// ModeMerged creates a single dir with every selected vendor's manifest,
	// Codex included (for marketplace builds)
	ModeMerged
	// ModeAgentPlugin creates one portable Agent Plugins package
	// (https://agent-plugins.org) with the selected vendors' namespaces.
	ModeAgentPlugin
)

// ExportOptions configures an export operation.
type ExportOptions struct {
	// SourceDir is the harness source directory — always a local path.
	// For remote sources, the CLI resolves (clone + --path scoping) before calling Export.
	SourceDir string
	// OutputDir is where to write exported plugin(s).
	OutputDir string
	// Vendors lists target vendors (empty = all registered).
	Vendors []string
	// Mode controls per-vendor vs merged output.
	Mode ExportMode
	// Config provides remote source checking for includes and delegates.
	Config *config.Config
	// Selection chooses the profile of the harness and the profiles and focus
	// of the harnesses it includes. The zero value selects nothing.
	Selection harness.Selection
	// BeforeWrite, when set, runs once the source has loaded and its includes
	// have resolved, before anything is written. The CLI runs --clean here, so
	// a refused export does not empty the output directory first.
	BeforeWrite func() error

	// delegates are the delegates resolved for export, set by Export.
	delegates []ExportDelegate
}

// ExportResult describes the output for one vendor.
type ExportResult struct {
	Vendor    string
	OutputDir string
	Skills    int
	Agents    int
	Warnings  []warn.Warning
}

// Export produces vendor-native plugin directories from a harness source.
func Export(opts ExportOptions) ([]ExportResult, error) {
	// Load harness
	p, err := harness.LoadDir(opts.SourceDir)
	if err != nil {
		return nil, fmt.Errorf("loading harness: %w", err)
	}

	// Apply profile if specified
	if opts.Selection.Profile != "" {
		p, err = harness.ResolveProfile(p, opts.Selection.Profile)
		if err != nil {
			return nil, err
		}
	}

	// The manifest the loader read, or derived when the source is an Agent
	// Plugins package that has no .agents/harness/plugin.json to read.
	hj := p.Manifest

	// Check remote sources for all delegates
	if opts.Config != nil {
		for _, del := range p.DelegatesTo {
			if err := opts.Config.CheckSource(del.Git, p.Dir); err != nil {
				return nil, fmt.Errorf("delegate %q: %w", del.Git, err)
			}
		}
	}

	// Resolve all remote includes
	resolved, _, err := resolver.ResolveSelected(p, opts.Config, opts.Selection)
	if err != nil {
		return nil, fmt.Errorf("resolving includes: %w", err)
	}

	// The servers the export carries are the root's and those of its included
	// harnesses, composed. Work on a copy so the caller's harness is left as
	// it was loaded.
	servers, err := harness.ComposeMCPServersForExport(p, resolver.IncludedHarnesses(resolved))
	if err != nil {
		return nil, err
	}
	// The hooks it carries are the root's and those of the included
	// harnesses that consented to them, with their scripts.
	hs, err := assembler.ComposeHooks(p.Hooks, resolved)
	if err != nil {
		return nil, err
	}
	exported := *p
	exported.MCPServers = servers
	exported.Hooks = hs.Hooks
	p = &exported

	// Extract ResolvedContent for assembly
	var content []resolver.ResolvedContent
	for _, r := range resolved {
		content = append(content, r.Content)
	}

	// Add SourceDir as local content (harness's own embedded artifacts)
	content = append(content, resolver.ResolvedContent{
		BasePath: opts.SourceDir,
	})

	// Compose the instructions of the harness and its includes
	instructions := assembler.ComposeInstructions(content)

	// Determine target vendors
	vendors := opts.Vendors
	if len(vendors) == 0 {
		vendors = vendor.Available()
	}

	// Each delegate is resolved as a harness, so that a delegate that cannot
	// be exported is an error before anything is written. A vendor that
	// carries no delegates in an export leaves them out, with a warning.
	//
	// Only native delegates are carried: an a2a delegate (the default) is its
	// own ynh session and needs ynh at runtime, so it is left out of every
	// vendor's export, with one warning.
	var a2aLeftOut []harness.Delegate
	for _, v := range vendors {
		if a, aerr := vendor.Get(v); aerr == nil && a.SupportsExportDelegates() {
			if opts.delegates, a2aLeftOut, err = ResolveExportDelegatesBy(p.DelegatesTo, p.Dir, p.Name, p.Transport, true, opts.Config); err != nil {
				return nil, err
			}
			for i := range opts.delegates {
				opts.delegates[i].rootTiers = p.ModelTiers()
			}
			break
		}
	}

	if opts.BeforeWrite != nil {
		if err := opts.BeforeWrite(); err != nil {
			return nil, err
		}
	}

	var results []ExportResult
	switch opts.Mode {
	case ModeMerged:
		results, err = exportMerged(opts, hj, p, hs, content, instructions, vendors)
	case ModeAgentPlugin:
		results, err = exportAgentPlugin(opts, hj, p, hs, content, instructions, vendors)
	default:
		results, err = exportPerVendor(opts, hj, p, hs, content, instructions, vendors)
	}
	if err != nil {
		return nil, err
	}
	// Said once, whatever the number of vendors exported.
	if len(results) > 0 {
		results[0].Warnings = append(slices.Clone(hs.Inactive), results[0].Warnings...)
		if w, ok := a2aLeftOutWarning(a2aLeftOut); ok {
			results[0].Warnings = append(results[0].Warnings, w)
		}
	}
	return results, nil
}

// a2aLeftOutWarning is the one warning for the delegates an export leaves out
// because their transport is a2a, which runs the delegate as its own ynh
// session and so needs ynh at runtime.
func a2aLeftOutWarning(left []harness.Delegate) (warn.Warning, bool) {
	if len(left) == 0 {
		return warn.Warning{}, false
	}
	labels := make([]string, 0, len(left))
	for _, d := range left {
		labels = append(labels, d.Label())
	}
	return warn.Warning{
		Message: fmt.Sprintf("%d delegate(s) left out of the export (%s): transport a2a runs a delegate as its own ynh session, which needs ynh at runtime",
			len(left), strings.Join(labels, ", ")),
		Fix: "set transport: native on an entry to carry it as a subagent",
	}, true
}

func exportPerVendor(opts ExportOptions, pj *plugin.HarnessJSON, p *harness.Harness, hs assembler.HookSet, content []resolver.ResolvedContent, instructions []byte, vendors []string) ([]ExportResult, error) {
	var results []ExportResult

	for _, v := range vendors {
		vendorDir := filepath.Join(opts.OutputDir, v)

		// Clean and recreate vendor subdir
		if err := os.RemoveAll(vendorDir); err != nil {
			return nil, fmt.Errorf("cleaning %s output: %w", v, err)
		}
		if err := os.MkdirAll(vendorDir, 0o755); err != nil {
			return nil, fmt.Errorf("creating %s output: %w", v, err)
		}

		result, err := exportForVendor(v, vendorDir, pj, p, hs, content, instructions, opts.delegates)
		if err != nil {
			return nil, fmt.Errorf("exporting for %s: %w", v, err)
		}
		results = append(results, result)
	}

	return results, nil
}

func exportMerged(opts ExportOptions, pj *plugin.HarnessJSON, p *harness.Harness, hs assembler.HookSet, content []resolver.ResolvedContent, instructions []byte, vendors []string) ([]ExportResult, error) {
	outputDir := opts.OutputDir

	// Clean and recreate output dir
	if err := os.RemoveAll(outputDir); err != nil {
		return nil, fmt.Errorf("cleaning output: %w", err)
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating output: %w", err)
	}

	// Copy artifacts once (using standard artifact dirs), shared across all
	// vendors in this merged output — no per-vendor transform applies here,
	// since a rename for one vendor would corrupt the shared copy for others.
	artifactDirs := vendor.DefaultArtifactDirs()
	if err := copyContent(outputDir, content, artifactDirs, nil); err != nil {
		return nil, err
	}

	// Count artifacts
	skills := countDir(filepath.Join(outputDir, "skills"))
	agents := countDir(filepath.Join(outputDir, "agents"))

	result := ExportResult{
		Vendor:    "merged",
		OutputDir: outputDir,
	}

	// Hook and MCP config for each vendor, before the manifests: each
	// vendor's manifest names its hooks and MCP files only when they are
	// there (#482). The scripts those hooks run are copied once, since the
	// vendors share the root. A vendor that loads less than the shared tree
	// holds (Codex: skills only) gets the same note a per-vendor export
	// prints (#488).
	wroteHooks := false
	for _, v := range vendors {
		adapter, err := vendor.Get(v)
		if err != nil {
			continue
		}
		if len(p.Hooks) > 0 {
			// Copilot reads the hooks file the shared manifest names, which is
			// Claude's, and ignores its own root hooks.json there (CONFIRMED
			// live, Copilot CLI 1.0.105), so that file would be dead weight.
			if v == "copilot" && slices.Contains(vendors, "claude") {
				result.Warnings = append(result.Warnings, vendor.ExportHookWarnings(v, p.Hooks)...)
			} else {
				wrote, err := writeHookConfig(outputDir, adapter, p.Hooks, hookServerNames(p, opts.delegates), v == "claude" && slices.Contains(vendors, "copilot"))
				if err != nil {
					return nil, fmt.Errorf("writing hook config for %s: %w", v, err)
				}
				wroteHooks = wroteHooks || wrote
				result.Warnings = append(result.Warnings, vendor.ExportHookWarnings(v, p.Hooks)...)
			}
		}
		if len(p.MCPServers) > 0 {
			servers, warnings := vendor.AnchorMCPServers(v, p.MCPServers)
			if err := writeMCPConfig(outputDir, adapter, servers); err != nil {
				return nil, fmt.Errorf("writing MCP config for %s: %w", v, err)
			}
			result.Warnings = append(result.Warnings, warnings...)
		}
		result.Warnings = append(result.Warnings, skippedArtifactWarnings(v, adapter, p, content)...)
		if len(instructions) > 0 && !vendor.ExportCarriesInstructions(adapter) {
			result.Warnings = append(result.Warnings, noInstructionsWarning(v))
		}
	}
	result.Warnings = append(result.Warnings, workspaceWarnings(p)...)
	if wroteHooks {
		warnings, err := assembler.CopyHookScripts(p.Dir, outputDir, hs, "the plugin")
		if err != nil {
			return nil, err
		}
		result.Warnings = append(result.Warnings, warnings...)
	}
	if len(p.MCPServers) > 0 {
		warnings, err := assembler.CopyMCPScripts(p.Dir, outputDir, p.MCPServers, "the plugin")
		if err != nil {
			return nil, err
		}
		result.Warnings = append(result.Warnings, warnings...)
	}

	for _, v := range vendors {
		adapter, err := vendor.Get(v)
		if err != nil {
			continue
		}
		manifestFiles, err := PluginManifest(adapter, pj, outputDir)
		if err != nil {
			return nil, fmt.Errorf("generating %s manifest: %w", v, err)
		}
		if err := writeGeneratedFiles(outputDir, manifestFiles); err != nil {
			return nil, fmt.Errorf("writing %s manifest: %w", v, err)
		}
	}

	// Instructions
	if len(instructions) > 0 {
		if err := WriteMergedSystemPrompt(instructions, outputDir, vendors); err != nil {
			return nil, err
		}
	}

	// Delegates land in the shared agents/, read by every vendor whose
	// manifest does not restrict it to skills. Claude's subagent frontmatter
	// carries a delegate's MCP servers; the shared file is the one place to
	// put them, so they are written whenever Claude is among the vendors.
	if len(opts.delegates) > 0 {
		var carrier assembler.DelegateMCPCarrier
		for _, v := range vendors {
			if a, err := vendor.Get(v); err == nil {
				if c := delegateCarrier(a); c != nil {
					carrier = c
				}
				result.Warnings = append(result.Warnings, DelegateMCPWarnings(opts.delegates, a)...)
			}
		}
		result.Warnings = append(result.Warnings, delegateContextWarnings(opts.delegates)...)
		if err := WriteDelegates(outputDir, opts.delegates, carrier); err != nil {
			return nil, fmt.Errorf("exporting delegates: %w", err)
		}
		// Recount agents after delegate generation
		agents = countDir(filepath.Join(outputDir, "agents"))
	}

	result.Skills = skills
	result.Agents = agents
	return []ExportResult{result}, nil
}

func exportForVendor(vendorName string, outputDir string, pj *plugin.HarnessJSON, p *harness.Harness, hs assembler.HookSet, content []resolver.ResolvedContent, instructions []byte, delegates []ExportDelegate) (ExportResult, error) {
	result := ExportResult{
		Vendor:    vendorName,
		OutputDir: outputDir,
	}

	adapter, err := vendor.Get(vendorName)
	if err != nil {
		return result, err
	}

	// Determine artifact dirs — some vendors restrict what they support
	artifactDirs := adapter.ExportArtifactDirs()
	if artifactDirs == nil {
		artifactDirs = adapter.ArtifactDirs()
	}
	var transform assembler.ArtifactTransform
	if t, ok := adapter.(assembler.ArtifactTransformer); ok {
		transform = t.TransformArtifact
	}
	if err := copyContent(outputDir, content, artifactDirs, transform); err != nil {
		return result, err
	}

	result.Warnings = skippedArtifactWarnings(vendorName, adapter, p, content)
	result.Warnings = append(result.Warnings, workspaceWarnings(p)...)

	// Instructions
	if len(instructions) > 0 {
		if vendor.ExportCarriesInstructions(adapter) {
			if err := WriteSystemPrompt(instructions, outputDir, adapter); err != nil {
				return result, err
			}
		} else {
			result.Warnings = append(result.Warnings, noInstructionsWarning(vendorName))
		}
	}

	// Delegates
	if len(delegates) > 0 && adapter.SupportsExportDelegates() {
		if err := WriteDelegates(outputDir, delegates, delegateCarrier(adapter)); err != nil {
			return result, fmt.Errorf("exporting delegates: %w", err)
		}
		result.Warnings = append(result.Warnings, DelegateMCPWarnings(delegates, adapter)...)
		result.Warnings = append(result.Warnings, delegateContextWarnings(delegates)...)
	}

	// Hook config, and the scripts its hooks run
	if len(p.Hooks) > 0 {
		wrote, err := writeHookConfig(outputDir, adapter, p.Hooks, hookServerNames(p, delegates), false)
		if err != nil {
			return result, fmt.Errorf("writing hook config: %w", err)
		}
		result.Warnings = append(result.Warnings, vendor.ExportHookWarnings(vendorName, p.Hooks)...)
		if wrote {
			warnings, err := assembler.CopyHookScripts(p.Dir, outputDir, hs, "the plugin")
			if err != nil {
				return result, err
			}
			result.Warnings = append(result.Warnings, warnings...)
		}
	}

	// MCP config
	if len(p.MCPServers) > 0 {
		servers, anchorWarnings := vendor.AnchorMCPServers(vendorName, p.MCPServers)
		if err := writeMCPConfig(outputDir, adapter, servers); err != nil {
			return result, fmt.Errorf("writing MCP config: %w", err)
		}
		result.Warnings = append(result.Warnings, anchorWarnings...)
		warnings, err := assembler.CopyMCPScripts(p.Dir, outputDir, p.MCPServers, "the plugin")
		if err != nil {
			return result, err
		}
		result.Warnings = append(result.Warnings, warnings...)
	}

	// Manifest — generated after content (MCP, skills) so path pointers are accurate
	manifestFiles, err := PluginManifest(adapter, pj, outputDir)
	if err != nil {
		return result, fmt.Errorf("generating manifest: %w", err)
	}
	if err := writeGeneratedFiles(outputDir, manifestFiles); err != nil {
		return result, fmt.Errorf("writing manifest: %w", err)
	}

	result.Skills = countDir(filepath.Join(outputDir, "skills"))
	result.Agents = countDir(filepath.Join(outputDir, "agents"))
	return result, nil
}

// workspaceWarnings says that the harness's workspace request is not exported.
// A plugin cannot grant its host a folder: only the operator running the
// harness can (docs/workspace.md), so there is nothing to carry. Said aloud
// rather than dropped silently.
// No fix: a plugin cannot grant a folder, so no edit carries the workspace.
func workspaceWarnings(p *harness.Harness) []warn.Warning {
	if len(p.Workspace) == 0 {
		return nil
	}
	return []warn.Warning{{Message: fmt.Sprintf("workspace is not carried into exports: %d requested folder(s) dropped, because a plugin cannot grant a folder", len(p.Workspace))}}
}

// noInstructionsWarning is the note for a vendor whose plugin cannot carry
// the harness's instructions, whatever the export mode.
func noInstructionsWarning(vendorName string) warn.Warning {
	return warn.Warning{
		Message: vendorName + ": plugins cannot carry instructions, so the harness's are not delivered to it",
		Fix:     "use `ynh run`, or put the instructions in the project's own instructions file",
	}
}

// skippedArtifactWarnings notes the artifact types the harness carries that
// vendorName's plugin does not load, when the vendor restricts its export to
// a subset (Codex: skills only), and its delegates, for any vendor without
// export-delegate support (Codex, OpenCode). A per-vendor export leaves
// them out of the vendor's directory; a merged package keeps them in the
// shared tree for the other vendors, but the vendor still does not read
// them, so both say the same thing.
func skippedArtifactWarnings(vendorName string, adapter VendorExporter, p *harness.Harness, content []resolver.ResolvedContent) []warn.Warning {
	exportDirs := adapter.ExportArtifactDirs()
	var warnings []warn.Warning
	if exportDirs != nil {
		warnings = skippedArtifactTypeWarnings(vendorName, adapter, exportDirs, content)
	}
	// A vendor with no export restriction (OpenCode) can still carry no
	// delegates, so the delegate warning does not depend on exportDirs.
	if len(p.DelegatesTo) > 0 && !adapter.SupportsExportDelegates() {
		// No fix: the vendor has no delegate support in exports.
		warnings = append(warnings, warn.Warning{Message: fmt.Sprintf("%s: skipping %d delegates (not supported)", vendorName, len(p.DelegatesTo))})
	}
	return warnings
}

// skippedArtifactTypeWarnings notes the artifact types the vendor's export
// restricts itself to leave out.
func skippedArtifactTypeWarnings(vendorName string, adapter VendorExporter, exportDirs map[string]string, content []resolver.ResolvedContent) []warn.Warning {
	skippedCounts := map[string]int{}
	for artifactType := range adapter.ArtifactDirs() {
		if _, ok := exportDirs[artifactType]; ok {
			continue
		}
		for _, rc := range content {
			skippedCounts[artifactType] += countDir(harness.ArtifactDir(rc.BasePath, artifactType))
		}
	}
	var warnings []warn.Warning
	var parts []string
	for _, artifactType := range []string{"agents", "rules", "commands"} {
		if n := skippedCounts[artifactType]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, artifactType))
		}
	}
	if len(parts) > 0 {
		// No fix: the vendor's export carries only the types it restricts itself to.
		warnings = append(warnings, warn.Warning{Message: fmt.Sprintf("%s: skipping %s (not supported)", vendorName, joinParts(parts))})
	}
	return warnings
}

// writeMCPConfig generates the vendor's plugin MCP config and writes it to the output directory.
//
// Note what this deliberately does not do: it does not expand ${VAR}
// references in MCP env values. Assembly for a local run resolves them
// (see plugin.ExpandMCPEnv), because the config is about to be used by this
// operator on this machine. An export is a distributable artifact, and
// resolving there would bake whoever ran the export's credentials into a
// bundle meant to be shared. References stay literal so the consumer resolves
// them from their own environment.
func writeMCPConfig(outputDir string, adapter VendorExporter, servers map[string]plugin.MCPServer) error {
	generate := adapter.GenerateMCPConfig
	if pg, ok := adapter.(PluginMCPGenerator); ok {
		generate = pg.GeneratePluginMCPConfig
	}
	mcpFiles, err := generate(servers)
	if err != nil {
		return fmt.Errorf("generating MCP config: %w", err)
	}
	for relPath, content := range mcpFiles {
		absPath := filepath.Join(outputDir, relPath)
		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			return fmt.Errorf("creating MCP config dir: %w", err)
		}
		if err := os.WriteFile(absPath, content, 0o644); err != nil {
			return fmt.Errorf("writing MCP config %s: %w", relPath, err)
		}
	}
	return nil
}

// writeHookConfig generates the vendor's plugin hook config and writes it to
// the output directory. copilotReadsIt marks Claude's file as one Copilot also
// loads. It reports whether it wrote any file: a vendor that
// writes none needs none of the scripts they run.
func writeHookConfig(outputDir string, adapter VendorExporter, hooks map[string][]plugin.HookEntry, servers []string, copilotReadsIt bool) (bool, error) {
	generate := adapter.GenerateHookConfig
	if a, ok := adapter.(vendor.MCPAwareHooks); ok {
		generate = func(h map[string][]plugin.HookEntry) (map[string][]byte, error) {
			return a.GenerateHookConfigForServers(h, servers)
		}
	}
	if pg, ok := adapter.(PluginHookGenerator); ok {
		generate = pg.GeneratePluginHookConfig
	}
	// Copilot loads Claude's hook file in a merged package and runs its hooks
	// from the plugin folder unless each carries "cwd": "." (Claude tolerates it).
	if c, ok := adapter.(*vendor.Claude); ok && copilotReadsIt {
		generate = c.GeneratePluginHookConfigForCopilot
	}
	hookFiles, err := generate(hooks)
	if err != nil {
		return false, fmt.Errorf("generating hook config: %w", err)
	}
	for relPath, content := range hookFiles {
		absPath := filepath.Join(outputDir, relPath)
		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			return false, fmt.Errorf("creating hook config dir: %w", err)
		}
		if err := os.WriteFile(absPath, content, 0o644); err != nil {
			return false, fmt.Errorf("writing hook config %s: %w", relPath, err)
		}
	}
	return len(hookFiles) > 0, nil
}

// writeGeneratedFiles writes a map of relative paths to file contents into baseDir.
func writeGeneratedFiles(baseDir string, files map[string][]byte) error {
	for relPath, data := range files {
		absPath := filepath.Join(baseDir, relPath)
		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(absPath, data, 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", relPath, err)
		}
	}
	return nil
}

// copyContent copies resolved content into the target directory using the given artifact dirs mapping.
func copyContent(targetBaseDir string, content []resolver.ResolvedContent, artifactDirs map[string]string, transform assembler.ArtifactTransform) error {
	for _, rc := range content {
		if len(rc.Paths) == 0 {
			if err := assembler.CopyAllArtifacts(rc.BasePath, targetBaseDir, artifactDirs, transform); err != nil {
				return err
			}
		} else {
			for _, picked := range rc.Paths {
				if err := assembler.CopyPicked(rc.BasePath, picked, targetBaseDir, artifactDirs, transform); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// countDir counts immediate children of a directory. Returns 0 if dir doesn't exist.
func countDir(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	return len(entries)
}

// joinParts joins string parts with commas and "and" for the last element.
func joinParts(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " and " + parts[1]
	default:
		result := ""
		for i, p := range parts {
			if i == len(parts)-1 {
				result += "and " + p
			} else {
				result += p + ", "
			}
		}
		return result
	}
}

// hookServerNames is the names of every MCP server an export carries, the
// harness's own and its delegates', for a vendor whose hooks see an MCP tool
// under a name that joins server and tool.
func hookServerNames(p *harness.Harness, delegates []ExportDelegate) []string {
	names := slices.Sorted(maps.Keys(p.MCPServers))
	for _, d := range delegates {
		names = append(names, slices.Sorted(maps.Keys(d.servers))...)
	}
	return slices.Compact(slices.Sorted(slices.Values(names)))
}
