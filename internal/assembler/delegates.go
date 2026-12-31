package assembler

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/eyelock/ynh/internal/modeltier"

	"github.com/eyelock/ynh/internal/agentplugin"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/mcpexec"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

// DelegateMCPCarrier is implemented by a vendor adapter whose subagent
// definitions can carry their own MCP servers. Claude Code's subagent
// frontmatter takes an inline "mcpServers" map, connected when the subagent
// starts and disconnected when it finishes
// (code.claude.com/docs/en/sub-agents).
//
// Claude Code ignores that field for a plugin's subagents, though, and a run
// loads the assembled directory as a plugin. So a run hands the subagents
// that declare servers to the CLI directly (DelegateLaunchFile), where the
// field is honoured. A run writes no agent file for such a subagent, so the
// model is offered it once. An export (Launch off) keeps the agent file and the
// field: it is what an exported agent carries, and what works once copied into
// .claude/agents/.
type DelegateMCPCarrier interface {
	// DelegateMCPFrontmatter returns the frontmatter line (without a
	// trailing newline) that gives a subagent the servers.
	DelegateMCPFrontmatter(servers map[string]plugin.MCPServer) (string, error)

	// DelegateLaunchFile returns the file, relative to the run directory,
	// that the launch reads to give the CLI the subagents directly, and its
	// content.
	DelegateLaunchFile(agents []vendor.DelegateLaunchAgent) (string, []byte, error)
}

// DelegateAgentEncoder is implemented by a vendor adapter whose subagents
// are not the Markdown agent file BuildDelegateAgent writes. Codex reads a
// project's custom agents as TOML files in .codex/agents/, each with a name,
// a description and developer_instructions
// (learn.chatgpt.com/docs/agent-configuration/subagents), and ignores a Markdown file there.
// The encoder replaces the Markdown agent, frontmatter and all, so a vendor
// that is also a DelegateMCPCarrier would lose the delegate's mcpServers line.
type DelegateAgentEncoder interface {
	// DelegateAgentFile returns the agent file's name within the agents
	// directory, and its content, for a delegate with the given name,
	// description and prompt.
	DelegateAgentFile(name, description, prompt string) (string, []byte, error)
}

// DelegateSettingsCarrier is implemented by a vendor adapter whose Markdown
// subagent files take a model and a reasoning effort in their frontmatter
// (Claude Code's "model" and "effort").
type DelegateSettingsCarrier interface {
	// DelegateSettingsFrontmatter returns the frontmatter lines (without a
	// trailing newline) that give a subagent the model and effort; an empty
	// value gives no line.
	DelegateSettingsFrontmatter(model, effort string) []string
}

// DelegateSettingsEncoder is DelegateAgentEncoder for a vendor whose agent
// file also carries a model and effort (Codex's custom agent TOML).
type DelegateSettingsEncoder interface {
	DelegateAgentFileWith(name, description, prompt, model, effort string) (string, []byte, error)
}

// DelegateSettingsWarning is the warning for a delegate whose model or effort
// a vendor's subagents cannot carry: the subagent runs on the session's own.
//
// No fix: ynh has no way to give that vendor's subagents a model or effort.
func DelegateSettingsWarning(delegate, vendorName string) warn.Warning {
	return warn.Warning{Message: fmt.Sprintf("delegate %s names a model or effort that %s subagents cannot be given; it runs on the session's own", delegate, vendorName)}
}

// DelegateContextWarning is the warning for a native delegate whose entry
// names a context level: a subagent runs inside the parent's session, so no
// vendor is given it.
func DelegateContextWarning(delegate string) warn.Warning {
	return warn.Warning{
		Message: fmt.Sprintf("delegate %s names a context level, which a native subagent is not given", delegate),
		Fix:     "set transport: a2a on this delegate, or remove context from its delegates_to entry",
	}
}

// DelegateMCP records one MCP server a delegate declares: the delegate, the
// server's name, and where the delegate got it (harness.MCPSourceRoot for its
// own, or the include that supplied it).
type DelegateMCP struct {
	Delegate string
	Server   string
	Source   string
}

// DelegateServerNames is the distinct names of the servers in declared, sorted.
func DelegateServerNames(declared []DelegateMCP) []string {
	names := make([]string, 0, len(declared))
	for _, d := range declared {
		names = append(names, d.Server)
	}
	return slices.Compact(slices.Sorted(slices.Values(names)))
}

// DelegateOptions are what AssembleDelegates needs besides the delegates.
type DelegateOptions struct {
	// SkipIncludeWarnings is BuildOptions.SkipIncludeWarnings, for the
	// delegates' includes.
	SkipIncludeWarnings bool
	// Config is the allow-list the delegate's own includes are checked
	// against. Nil checks nothing.
	Config *config.Config
	// Lookup reads environment variables for a delegate's ${VAR} references.
	// Nil means os.LookupEnv.
	Lookup func(string) (string, bool)
	// Warn receives the warnings. Nil means os.Stderr.
	Warn io.Writer
	// Launch is set by a run, which hands the vendor CLI the delegates that
	// declare servers and writes the env file of each. Preview and image
	// assembly leave it off: they write neither, so no secret reaches them.
	Launch bool
	// RootName is the name of the harness whose delegates these are. A
	// delegate that reaches it is skipped, as the root is no agent of its
	// own (see resolver.FlattenDelegates).
	RootName string
	// RootTransport is the harness's own transport default, which a
	// delegates_to entry without one of its own takes ("" means a2a).
	RootTransport string
	// RootModelTiers is the harness's own model_tiers: the harness layer for a
	// native delegate's model tier word, which runs on this session's vendor.
	RootModelTiers map[string]map[string]string
}

// DelegateMCPWarning is the warning for a delegate whose MCP servers a
// vendor's subagents cannot carry.
//
// No fix: the vendor's subagents cannot carry MCP servers, so no edit makes
// them available there.
func DelegateMCPWarning(delegate string, servers []string, vendorName string) warn.Warning {
	return warn.Warning{Message: fmt.Sprintf("delegate %s declares MCP servers (%s) that %s subagents cannot carry; they are not available to it",
		delegate, strings.Join(servers, ", "), vendorName)}
}

// DelegateServers is the MCP servers a delegate carries.
//
// The servers keep every ${VAR} literal: a secret is never part of the
// definition. Secrets holds the values those references name, for the env file
// of a launch, and Wrapped names the servers that reference any.
type DelegateServers struct {
	Servers map[string]plugin.MCPServer
	Sources []harness.MCPProvenance
	Secrets map[string]string
	Wrapped map[string]bool
}

// ComposeDelegateMCP returns the MCP servers a delegate carries: those of its
// resolved includes, then its own, each in its own harness's context.
// included is the delegate's resolved includes.
//
// ${PLUGIN_ROOT}, ${PLUGIN_DATA} and ./ paths are expanded; ${VAR} is not,
// but is checked as an expansion would: it must be in the declaring
// harness's env_passthrough and set, or this fails with the error an
// expansion gives.
func ComposeDelegateMCP(del *harness.Harness, included []resolver.ResolveResult, lookup func(string) (string, bool)) (*DelegateServers, error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}
	// ExpandMCPEnv validates every reference in env and headers and asks for
	// its value; handing back the reference itself leaves it in place.
	values := make(map[string]string)
	keep := func(name string) (string, bool) {
		v, ok := lookup(name)
		if !ok {
			return "", false
		}
		values[name] = v
		return "${" + name + "}", true
	}
	incs := resolver.IncludedHarnesses(included)
	servers, sources, err := harness.ComposeMCPServers(del, incs, harness.PluginDataDir(del), keep)
	if err != nil {
		return nil, fmt.Errorf("delegate %s: %w", del.Name, err)
	}

	declaring := map[string]*harness.Harness{harness.MCPSourceRoot: del}
	for _, inc := range incs {
		declaring[inc.Source] = inc.Harness
	}
	out := &DelegateServers{Servers: servers, Sources: sources, Secrets: map[string]string{}, Wrapped: map[string]bool{}}
	for _, src := range sources {
		s := servers[src.Server]
		h := declaring[src.Source]
		refs := mcpexec.Names(s)
		// An Agent Plugin has no allowlist, and a client expands only the
		// two placeholders: its references reach the server as written.
		if h == nil || h.Format == agentplugin.Format {
			continue
		}
		if len(plugin.EnvRefNames(s.URL)) > 0 {
			return nil, fmt.Errorf("delegate %s: mcp server %q: the url references a variable; a URL is visible to every process, so move the secret to a header", del.Name, src.Server)
		}
		if len(refs) == 0 {
			continue
		}
		for _, name := range refs {
			if name == plugin.MCPEnvRoot || name == plugin.MCPEnvData {
				continue
			}
			v, seen := values[name]
			if !seen {
				// Referenced in the command or args, which an expansion
				// leaves alone: held to the same two rules.
				if !slices.Contains(h.EnvPassthrough, name) {
					return nil, fmt.Errorf("delegate %s: mcp server %q: %s references ${%s}, which is not in %s", del.Name, src.Server, refField(s, name), name, plugin.EnvPassthroughField)
				}
				var ok bool
				if v, ok = lookup(name); !ok {
					return nil, fmt.Errorf("delegate %s: mcp server %q: %s references ${%s}, which is not set", del.Name, src.Server, refField(s, name), name)
				}
			}
			out.Secrets[name] = v
		}
		out.Wrapped[src.Server] = true
	}
	return out, nil
}

// refField names the field of s that references ${name} without an
// expansion having seen it: the command when it does, else the args.
func refField(s plugin.MCPServer, name string) string {
	if slices.Contains(plugin.EnvRefNames(s.Command), name) {
		return "command"
	}
	return "args"
}

// writeEnvFile writes the secrets of one delegate to
// <workDir>/delegates/<delegate>/.env.ynh, mode 0600 in directories of mode
// 0700, and returns its path relative to workDir. It is the only place the
// file is written, and workDir is a run directory.
//
// The path is relative because workDir may be a staging folder that a run
// seals by renaming (runsnap.Seal), so an absolute path written now names a
// folder that is gone by launch (ynh #1186). The vendor resolves it against
// the run directory the CLI is launched from.
func writeEnvFile(workDir, delegate string, secrets map[string]string) (string, error) {
	if delegate == "" || delegate == "." || delegate == ".." || strings.ContainsAny(delegate, `/\`) {
		return "", fmt.Errorf("delegate name %q cannot name a directory", delegate)
	}
	abs, err := filepath.Abs(workDir)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(abs, "delegates", delegate)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	data, err := mcpexec.Encode(secrets)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, mcpexec.EnvFileName)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	// WriteFile keeps the mode of a file that already exists.
	if err := os.Chmod(path, 0o600); err != nil {
		return "", err
	}
	return filepath.Join("delegates", delegate, mcpexec.EnvFileName), nil
}

// AssembleDelegates generates agent files for the native delegate harnesses
// in the assembled config directory. Each native delegate becomes a
// vendor-native agent that the parent harness can invoke; an a2a delegate is
// its own ynh session and gets none. harnessDir is the parent harness's
// directory, which a relative delegate source resolves against.
//
// A delegate is resolved as a harness: its includes are resolved against its
// own directory, their skills are listed, and their MCP servers and its own
// are composed. A vendor whose subagents can carry MCP servers gets them in
// the agent file; for any other vendor one warning per delegate names the
// servers it cannot have. The agent file is Markdown with frontmatter, unless
// the vendor encodes its own (DelegateAgentEncoder).
//
// Delegates are flattened (resolver.FlattenDelegates): a delegate's own
// delegates_to are followed, and every harness reached natively becomes one
// top-level agent, once, however many harnesses declare it. The root is never
// its own delegate. Each agent's prompt lists the delegates it declares itself.
//
// The returned list names every server each native delegate declares, for
// preview.
func AssembleDelegates(workDir string, adapter LayoutProvider, delegates []harness.Delegate, harnessDir string, opts DelegateOptions) ([]DelegateMCP, error) {
	if !anyNativeEntry(delegates, opts.RootTransport) {
		return nil, nil
	}

	agentsDir, ok := adapter.ArtifactDirs()["agents"]
	if !ok {
		return nil, nil
	}

	configDir := filepath.Join(workDir, adapter.ConfigDir())
	agentsPath := filepath.Join(configDir, agentsDir)
	if err := os.MkdirAll(agentsPath, 0o755); err != nil {
		return nil, err
	}

	warnW := opts.Warn
	if warnW == nil {
		warnW = os.Stderr
	}
	carrier, _ := adapter.(DelegateMCPCarrier)
	encoder, _ := adapter.(DelegateAgentEncoder)
	transformer, _ := adapter.(ArtifactTransformer)
	vendorName := configDir
	if n, ok := adapter.(interface{ DisplayName() string }); ok {
		vendorName = n.DisplayName()
	}

	settings0, _ := adapter.(DelegateSettingsCarrier)
	settingsEncoder0, _ := adapter.(DelegateSettingsEncoder)
	var declared []DelegateMCP
	var launch []vendor.DelegateLaunchAgent
	// Only a native delegate is a subagent of this session. An a2a delegate
	// (the default) is its own ynh session, so it gets no agent file and no
	// launch entry, and its own delegates are its session's business.
	flat, _, err := resolver.FlattenDelegatesBy(delegates, harnessDir, opts.RootName, opts.RootTransport, true, func(gs harness.GitSource, dir string) (string, error) {
		base, _, err := resolver.ResolveSourceForRun(gs, dir)
		return base, err
	})
	if err != nil {
		return nil, err
	}
	if len(flat) == 0 {
		return nil, nil
	}
	for _, fd := range flat {
		for _, n := range fd.Notes {
			_, _ = fmt.Fprintf(warnW, "  note: %s\n", n)
		}
		basePath, delHarness, focus := fd.BasePath, fd.Harness, fd.Focus
		// The subagent's model and effort: the entry's own, else the delegate
		// harness's default (a native call has no per-call layer: the parent's
		// vendor spawns the subagent), else the vendor's.
		model := delegation.Resolve("", fd.Entry.Model, delHarness.DefaultModel).Value
		// A model tier word becomes this vendor's model (the user's config,
		// then the parent's model_tiers, then the adapter's row); the word
		// itself never reaches a subagent file. Where the vendor writes no
		// model there is nothing to resolve.
		if modeltier.Is(model) && (settings0 != nil || settingsEncoder0 != nil) {
			if model, err = resolveNativeModel(adapter, model, opts); err != nil {
				return nil, fmt.Errorf("delegate %s: %w", delHarness.Name, err)
			}
		}
		effort := delegation.Resolve("", fd.Entry.Effort, delHarness.DefaultEffort).Value
		if fd.Entry.Context != "" {
			warn.Print(warnW, DelegateContextWarning(delHarness.Name))
		}
		settings, _ := adapter.(DelegateSettingsCarrier)
		settingsEncoder, _ := adapter.(DelegateSettingsEncoder)
		if (model != "" || effort != "") && settings == nil && settingsEncoder == nil {
			warn.Print(warnW, DelegateSettingsWarning(delHarness.Name, vendorName))
			model, effort = "", ""
		}
		included, _, err := resolver.ResolveSelectedFromCache(delHarness, opts.Config, harness.Selection{})
		if err != nil {
			return nil, fmt.Errorf("resolving includes of delegate %s: %w", delHarness.Name, err)
		}
		if !opts.SkipIncludeWarnings {
			warn.Print(warnW, EmptyIncludeWarnings(included)...)
		}
		composed, err := ComposeDelegateMCP(delHarness, included, opts.Lookup)
		if err != nil {
			return nil, err
		}
		servers := composed.Servers

		mcpLine := ""
		offeredByLaunch := false
		if len(servers) > 0 {
			names := slices.Sorted(maps.Keys(servers))
			for _, s := range composed.Sources {
				declared = append(declared, DelegateMCP{Delegate: delHarness.Name, Server: s.Server, Source: s.Source})
			}
			if carrier != nil {
				if mcpLine, err = carrier.DelegateMCPFrontmatter(servers); err != nil {
					return nil, fmt.Errorf("delegate %s: %w", delHarness.Name, err)
				}
				if opts.Launch {
					agent := vendor.DelegateLaunchAgent{
						Name:        delHarness.Name,
						Description: delegateDescription(delHarness),
						Prompt:      delegateBody(delHarness, basePath, included, focus, fd.Declared),
						Servers:     servers,
						Wrapped:     composed.Wrapped,
						Model:       model,
						Effort:      effort,
					}
					if len(composed.Secrets) > 0 {
						if agent.EnvFile, err = writeEnvFile(workDir, delHarness.Name, composed.Secrets); err != nil {
							return nil, fmt.Errorf("delegate %s: writing env file: %w", delHarness.Name, err)
						}
					}
					launch = append(launch, agent)
					offeredByLaunch = true
				}
			} else {
				warn.Print(warnW, DelegateMCPWarning(delHarness.Name, names, vendorName))
			}
		}

		// A delegate handed to the CLI directly is offered once, by that
		// launch entry. A copy in the run directory would load as a plugin
		// agent (<plugin>:<name>) as well, without the MCP servers, which
		// Claude Code ignores there (ynh #1022).
		if offeredByLaunch {
			continue
		}

		if settings != nil {
			mcpLine = strings.Join(append(settings.DelegateSettingsFrontmatter(model, effort), nonEmpty(mcpLine)...), "\n")
		}
		fileName, agentContent := delHarness.Name+".md", []byte(BuildDelegateAgent(delHarness, basePath, included, focus, fd.Declared, mcpLine))
		if settingsEncoder != nil {
			if fileName, agentContent, err = settingsEncoder.DelegateAgentFileWith(delHarness.Name, delegateDescription(delHarness), delegateBody(delHarness, basePath, included, focus, fd.Declared), model, effort); err != nil {
				return nil, fmt.Errorf("delegate %s: %w", delHarness.Name, err)
			}
		} else if encoder != nil {
			if fileName, agentContent, err = encoder.DelegateAgentFile(delHarness.Name, delegateDescription(delHarness), delegateBody(delHarness, basePath, included, focus, fd.Declared)); err != nil {
				return nil, fmt.Errorf("delegate %s: %w", delHarness.Name, err)
			}
		}
		// A vendor that rewrites a harness's own agents so its CLI loads them
		// (OpenCode: a mode that lets the task tool run one) rewrites a
		// delegate's the same way, as it is staged by the same rule.
		if encoder == nil && transformer != nil {
			if fileName, agentContent, err = transformer.TransformArtifact("agents", fileName, agentContent); err != nil {
				return nil, fmt.Errorf("delegate %s: %w", delHarness.Name, err)
			}
		}
		agentFile := filepath.Join(agentsPath, fileName)
		if err := os.WriteFile(agentFile, agentContent, 0o644); err != nil {
			return nil, fmt.Errorf("writing delegate agent %s: %w", delHarness.Name, err)
		}
	}

	if carrier != nil && len(launch) > 0 {
		rel, data, err := carrier.DelegateLaunchFile(launch)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(workDir, rel), data, 0o600); err != nil {
			return nil, fmt.Errorf("writing delegate launch file: %w", err)
		}
	}

	return declared, nil
}

// nonEmpty is s as a list of one line, or none when s is empty.
func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

// anyNativeEntry reports whether one of the root's delegates_to entries runs
// as a native subagent. An a2a entry's own delegates are never reached from
// here, so with none native there is nothing to assemble.
func anyNativeEntry(entries []harness.Delegate, rootTransport string) bool {
	h := &harness.Harness{Transport: rootTransport}
	for _, e := range entries {
		if h.TransportOf(e) == harness.TransportNative {
			return true
		}
	}
	return false
}

func delegateDescription(p *harness.Harness) string {
	if p.Description != "" {
		return p.Description
	}
	return fmt.Sprintf("Delegate harness %q.", p.Name)
}

// BuildDelegateAgent generates a markdown agent file for a delegate harness.
// It includes the delegate's instructions, rules, and available skills,
// those of its resolved includes among them, and the standing instructions
// of the focus its delegates_to entry names (nil for none), and the names of
// the delegates it declares itself (declared). mcpLine, when not
// empty, is the frontmatter line that carries the delegate's MCP servers.
func BuildDelegateAgent(p *harness.Harness, basePath string, included []resolver.ResolveResult, focus *harness.DelegateFocus, declared []string, mcpLine string) string {
	var b strings.Builder

	b.WriteString("---\n")
	fmt.Fprintf(&b, "name: %s\n", strconv.Quote(p.Name))
	if p.Description != "" {
		fmt.Fprintf(&b, "description: %s\n", strconv.Quote(p.Description))
	} else {
		fmt.Fprintf(&b, "description: %s\n", strconv.Quote(fmt.Sprintf("Delegate harness %q.", p.Name)))
	}
	if mcpLine != "" {
		b.WriteString(mcpLine)
		b.WriteString("\n")
	}
	b.WriteString("---\n\n")
	b.WriteString(delegateBody(p, basePath, included, focus, declared))
	return b.String()
}

// delegateBody is the agent's prompt: who it is, its instructions and rules,
// the standing instructions of a focus its entry names, and the skills it
// has, those of its resolved includes among them, and the delegates it
// declares, with the way back to the main session.
func delegateBody(p *harness.Harness, basePath string, included []resolver.ResolveResult, focus *harness.DelegateFocus, declared []string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "You are the **%s** harness, invoked as a delegate.\n\n", p.Name)

	// Include harness instructions (instructions.md / CLAUDE.md)
	instructions := readInstructionsFrom(basePath)
	if instructions != "" {
		b.WriteString("## Instructions\n\n")
		b.WriteString(instructions)
		b.WriteString("\n\n")
	}

	// Inline rules as context
	rules := readRulesFrom(basePath)
	if len(rules) > 0 {
		b.WriteString("## Rules\n\n")
		for name, content := range rules {
			fmt.Fprintf(&b, "### %s\n\n%s\n\n", name, content)
		}
	}

	// A focus the delegates_to entry names: its prompt stands for every task
	// the calling session gives the delegate. The task itself still comes
	// from the caller.
	if focus != nil && strings.TrimSpace(focus.Prompt) != "" {
		fmt.Fprintf(&b, "## Focus: %s\n\n", focus.Name)
		b.WriteString(strings.TrimSpace(focus.Prompt))
		b.WriteString("\n\n")
	}

	// List available skills: the includes', then the delegate's own.
	var skills []string
	for _, r := range included {
		for _, s := range listSkillsFrom(r.Content.BasePath) {
			if pickedSkill(r.Content.Paths, s) && !slices.Contains(skills, s) {
				skills = append(skills, s)
			}
		}
		// A top-level skill folder the include picks by name.
		for _, p := range r.Content.Paths {
			if harness.TopLevelSkill(r.Content.BasePath, p) {
				if s, _ := harness.PickedSkillName(r.Content.BasePath, p); !slices.Contains(skills, s) {
					skills = append(skills, s)
				}
			}
		}
	}
	for _, s := range listSkillsFrom(basePath) {
		if !slices.Contains(skills, s) {
			skills = append(skills, s)
		}
	}
	if len(skills) > 0 {
		b.WriteString("## Available Skills\n\n")
		for _, skill := range skills {
			fmt.Fprintf(&b, "- %s\n", skill)
		}
		b.WriteString("\n")
	}

	// The delegates this one declares are agents of the main session too, as
	// every reachable delegate is a top-level agent. It may hand work to
	// them, but what it learns is reported back to the session that called it.
	if len(declared) > 0 {
		b.WriteString("## Delegates\n\n")
		b.WriteString("These delegates are available to you:\n\n")
		for _, name := range declared {
			fmt.Fprintf(&b, "- %s\n", name)
		}
		b.WriteString("\nHand back to the main session: report your result to the session that invoked you, and leave anything beyond your task to it.\n\n")
	}

	return b.String()
}

// pickedSkill reports whether an include's pick list leaves the named skill
// in: an empty list takes the whole include.
func pickedSkill(picks []string, skill string) bool {
	if len(picks) == 0 {
		return true
	}
	return slices.ContainsFunc(picks, func(p string) bool {
		return filepath.ToSlash(filepath.Clean(p)) == "skills/"+skill
	})
}

// readInstructionsFrom reads the harness's instructions file.
// Checks instructions.md first, then AGENTS.md, then CLAUDE.md as fallback.
func readInstructionsFrom(basePath string) string {
	for _, name := range []string{"instructions.md", "AGENTS.md", "CLAUDE.md"} {
		data, err := os.ReadFile(filepath.Join(basePath, name))
		if err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

// readRulesFrom reads all rule markdown files from basePath/rules/.
func readRulesFrom(basePath string) map[string]string {
	rulesDir := harness.ArtifactDir(basePath, "rules")
	entries, err := os.ReadDir(rulesDir)
	if err != nil {
		return nil
	}

	rules := make(map[string]string)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(rulesDir, entry.Name()))
		if err != nil {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".md")
		rules[name] = strings.TrimSpace(string(data))
	}
	return rules
}

// listSkillsFrom discovers skill directories under basePath/skills/.
func listSkillsFrom(basePath string) []string {
	skillsDir := harness.ArtifactDir(basePath, "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil
	}

	var skills []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillMD := filepath.Join(skillsDir, entry.Name(), "SKILL.md")
		if _, err := os.Stat(skillMD); err == nil {
			skills = append(skills, entry.Name())
		}
	}
	return skills
}

// resolveNativeModel is the vendor model for a native delegate's model tier
// word on the session's vendor.
func resolveNativeModel(adapter LayoutProvider, model string, opts DelegateOptions) (string, error) {
	named, ok := adapter.(interface{ Name() string })
	if !ok {
		return model, nil
	}
	return vendor.ResolveModel(named.Name(), model, opts.RootModelTiers, opts.Config)
}
