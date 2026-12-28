package exporter

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/modeltier"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

// ExportDelegate is a delegate resolved for export: its harness, where it
// was loaded from, its resolved includes, and the MCP servers it carries,
// unexpanded.
type ExportDelegate struct {
	harness  *harness.Harness
	basePath string
	included []resolver.ResolveResult
	focus    *harness.DelegateFocus
	declared []string
	servers  map[string]plugin.MCPServer
	// model and effort are what the subagent runs with: its entry's own, else
	// the delegate harness's default, else none (the vendor's).
	model, effort string
	// context is the entry's own context level, which no subagent is given.
	context string
	// rootTiers is the exporting harness's own model_tiers and cfg the user's
	// config: the layers, with the adapter's row, that turn a model tier word
	// in model into the vendor's model when the file is written.
	rootTiers map[string]map[string]string
	cfg       *config.Config
}

// ResolveExportDelegates resolves each delegate as a harness: its includes
// are resolved against its own directory (checked against cfg), and its MCP
// servers are composed the way an export carries them, with ${VAR} left
// literal. Delegates are flattened as AssembleDelegates does. A server that points into the delegate's or an include's
// directory cannot be exported and is an error. harnessDir is the exporting
// harness's directory, which a relative delegate source resolves against.
func ResolveExportDelegates(delegates []harness.Delegate, harnessDir, rootName string, cfg *config.Config) ([]ExportDelegate, error) {
	out, _, err := ResolveExportDelegatesBy(delegates, harnessDir, rootName, "", false, cfg)
	return out, err
}

// ResolveExportDelegatesBy is ResolveExportDelegates for an export, which
// carries only the native delegates: with nativeOnly, an entry whose
// transport is a2a (its own, else rootTransport, else a2a) is left out, and
// so is everything only it reaches, since that delegate is its own ynh
// session. The left-out entries come back as skipped.
func ResolveExportDelegatesBy(delegates []harness.Delegate, harnessDir, rootName, rootTransport string, nativeOnly bool, cfg *config.Config) ([]ExportDelegate, []harness.Delegate, error) {
	flat, skipped, err := resolver.FlattenDelegatesBy(delegates, harnessDir, rootName, rootTransport, nativeOnly, func(gs harness.GitSource, dir string) (string, error) {
		base, _, err := resolver.ResolveGitSource(gs, dir)
		return base, err
	})
	if err != nil {
		return nil, nil, err
	}
	var out []ExportDelegate
	for _, fd := range flat {
		basePath, delHarness, focus := fd.BasePath, fd.Harness, fd.Focus

		included, _, err := resolver.ResolveSelected(delHarness, cfg, harness.Selection{})
		if err != nil {
			return nil, nil, fmt.Errorf("resolving includes of delegate %s: %w", delHarness.Name, err)
		}
		servers, err := harness.ComposeDelegateMCPServersForExport(delHarness, resolver.IncludedHarnesses(included))
		if err != nil {
			return nil, nil, err
		}
		out = append(out, ExportDelegate{harness: delHarness, basePath: basePath, included: included, focus: focus, declared: fd.Declared, servers: servers, context: fd.Entry.Context,
			model:  delegation.Resolve("", fd.Entry.Model, delHarness.DefaultModel).Value,
			effort: delegation.Resolve("", fd.Entry.Effort, delHarness.DefaultEffort).Value, cfg: cfg})
	}
	return out, skipped, nil
}

// WriteDelegates writes the delegates' agent files directly into
// outputDir/agents/. Unlike assembler.AssembleDelegates, this writes to the
// plugin root, not inside ConfigDir. A carrier gives each agent its MCP
// servers; with none, they are left out (see DelegateMCPWarnings).
func WriteDelegates(outputDir string, delegates []ExportDelegate, carrier assembler.DelegateMCPCarrier) error {
	if len(delegates) == 0 {
		return nil
	}

	agentsDir := filepath.Join(outputDir, "agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		return err
	}

	for _, del := range delegates {
		mcpLine := ""
		if len(del.servers) > 0 && carrier != nil {
			var err error
			if mcpLine, err = carrier.DelegateMCPFrontmatter(del.servers); err != nil {
				return fmt.Errorf("delegate %s: %w", del.harness.Name, err)
			}
		}

		if sc, ok := carrier.(assembler.DelegateSettingsCarrier); ok && sc != nil {
			model := del.model
			if named, isNamed := carrier.(interface{ Name() string }); isNamed && modeltier.Is(model) {
				var err error
				if model, err = vendor.ResolveModel(named.Name(), model, del.rootTiers, del.cfg); err != nil {
					return fmt.Errorf("delegate %s: %w", del.harness.Name, err)
				}
			}
			if lines := sc.DelegateSettingsFrontmatter(model, del.effort); len(lines) > 0 {
				mcpLine = strings.Join(append(lines, nonEmptyLine(mcpLine)...), "\n")
			}
		}
		agentContent := assembler.BuildDelegateAgent(del.harness, del.basePath, del.included, del.focus, del.declared, mcpLine)
		agentFile := filepath.Join(agentsDir, del.harness.Name+".md")
		if err := os.WriteFile(agentFile, []byte(agentContent), 0o644); err != nil {
			return fmt.Errorf("writing delegate agent %s: %w", del.harness.Name, err)
		}
	}

	return nil
}

func nonEmptyLine(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

// delegateCarrier returns the adapter's way of carrying a delegate's MCP
// servers, nil when its subagents cannot.
func delegateCarrier(a vendor.Adapter) assembler.DelegateMCPCarrier {
	c, _ := a.(assembler.DelegateMCPCarrier)
	return c
}

// delegateContextWarnings returns one warning per delegate whose entry names a
// context level, which no exported subagent is given.
func delegateContextWarnings(delegates []ExportDelegate) []warn.Warning {
	var out []warn.Warning
	for _, del := range delegates {
		if del.context != "" {
			out = append(out, assembler.DelegateContextWarning(del.harness.Name))
		}
	}
	return out
}

// DelegateMCPWarnings returns one warning per delegate that declares MCP
// servers the vendor's subagents cannot carry, or, for Claude, will not load
// from an installed plugin. A vendor without delegate
// support in exports has no subagent to warn about.
func DelegateMCPWarnings(delegates []ExportDelegate, a vendor.Adapter) []warn.Warning {
	if !a.SupportsExportDelegates() {
		return nil
	}
	var out []warn.Warning
	for _, del := range delegates {
		if len(del.servers) == 0 {
			continue
		}
		names := slices.Sorted(maps.Keys(del.servers))
		if delegateCarrier(a) != nil {
			// The field is written, but an installed plugin's agents do not
			// get it (code.claude.com/docs/en/sub-agents).
			// No fix: Claude Code ignores mcpServers in plugin agents.
			out = append(out, warn.Warning{Message: fmt.Sprintf("delegate %s declares MCP servers (%s); Claude Code ignores mcpServers in plugin agents, so they will not load when this plugin is installed",
				del.harness.Name, strings.Join(names, ", "))})
			continue
		}
		out = append(out, assembler.DelegateMCPWarning(del.harness.Name, names, a.DisplayName()))
	}
	return out
}
