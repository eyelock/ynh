package assembler

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

// ExtraServer is an MCP server ynh adds to the harness's own, already built
// by the caller: its entry depends on the caller's helpers and live endpoints.
type ExtraServer struct {
	// Name is the server's name in the composed config.
	Name string
	// Entry is the server. Nil adds nothing.
	Entry *plugin.MCPServer
	// Collision is the error returned when the harness already declares a
	// server of this name.
	Collision string
}

// BuildOptions is everything Build needs. Every step a caller may switch off
// is an option, so a command that wants fewer steps leaves its field empty.
type BuildOptions struct {
	// Dir is the staging folder to assemble into, made by the caller, which
	// also locks and seals it. Build removes it on any error.
	Dir string
	// Adapter is the vendor the tree is assembled for.
	Adapter vendor.Adapter
	// Harness is the root harness, and Resolved its resolved includes.
	Harness  *harness.Harness
	Resolved []resolver.ResolveResult
	// Content is the content to assemble: the includes' and the harness's own.
	Content []resolver.ResolvedContent
	// Config is the allow-list delegates are checked against.
	Config *config.Config

	// HookRoot is the harness whose hooks are written; nil means Harness.
	HookRoot *harness.Harness
	// A2AFiles writes the a2a CLI skills into Dir; nil writes none.
	A2AFiles func(dir string) error
	// ExtraServers are added to the composed MCP servers, in order.
	ExtraServers []ExtraServer
	// CodexEnvExtra is appended to Codex's env_passthrough names.
	CodexEnvExtra []string
	// RuntimeInstructions is the per-run text appended before the seal; empty
	// applies none.
	RuntimeInstructions string
	// WorkspaceGrant returns the folders granted to OpenCode; nil grants none.
	WorkspaceGrant func() ([]string, error)

	// SkipIncludeWarnings leaves out the warnings about includes that load
	// nothing (EmptyIncludeWarnings). They are the same for every vendor, so
	// a caller building several vendors' trees sets it after the first.
	SkipIncludeWarnings bool

	// SkipMCP composes no MCP servers and writes no MCP file, for a tree that
	// is baked into an image: the servers hold expanded values, so the run in
	// the container composes them with ComposeMCP.
	SkipMCP bool

	// The fields below switch off the steps that only a launch needs, for a
	// caller that assembles a tree to look at and never launches it
	// (ynd preview). Each zero value keeps the step.

	// SkipDelegateLaunch assembles the delegates without handing the vendor CLI
	// a launch file for them.
	SkipDelegateLaunch bool
	// SkipDataDir leaves the plugin data directory uncreated.
	SkipDataDir bool
	// SkipCodexEnvPassthrough writes no env_passthrough names for Codex.
	SkipCodexEnvPassthrough bool
	// SkipSessionPlugin writes no session plugin manifest.
	SkipSessionPlugin bool
	// SkipPrepareLaunch leaves out the files a vendor writes at launch.
	SkipPrepareLaunch bool
}

// BuildResult is what Build learned that its caller needs.
type BuildResult struct {
	// DeclaredMCP is the MCP servers the harness declares, sorted, before ynh
	// adds its own.
	DeclaredMCP []string
	// MCPSources is where each composed MCP server came from.
	MCPSources []harness.MCPProvenance
	// ComposedMCP is the composed MCP servers (the root's and every included
	// harness's, nulls applied), before ynh adds its own; their per-server
	// tools filters are read from it.
	ComposedMCP map[string]plugin.MCPServer
	// DelegateMCP is the MCP servers the delegates were assembled with.
	DelegateMCP []DelegateMCP
	// SecretFiles are the generated MCP files, relative to Dir, that hold
	// expanded values.
	SecretFiles []string
	// EnvPassthrough is the variable names the run may see: the root's and
	// every included harness's, composed and sorted. It is the one list a
	// caller's worker environment and Codex's file are both built from.
	EnvPassthrough []string
	// InstructionsArgs are the vendor arguments the runtime instructions asked
	// for, and InstructionsApplied is true when they were applied.
	InstructionsArgs    []string
	InstructionsApplied bool
}

// Build assembles a harness into o.Dir for o.Adapter: content, the delegates,
// hooks, MCP, the plugin manifests, the vendor's launch files. It stops short
// of locking the staging folder and sealing it. On any error it removes
// o.Dir.
func Build(o BuildOptions) (res BuildResult, err error) {
	defer func() {
		if err != nil {
			_ = os.RemoveAll(o.Dir)
		}
	}()
	p, adapter, runDir := o.Harness, o.Adapter, o.Dir

	if err = AssembleTo(runDir, adapter, o.Content); err != nil {
		return res, fmt.Errorf("assembling config: %w", err)
	}

	// Check delegates against remote source allow-list
	for _, del := range p.DelegatesTo {
		if err = o.Config.CheckSource(del.Git, p.Dir); err != nil {
			return res, fmt.Errorf("delegate %q: %w", del.Git, err)
		}
	}

	// Assemble native delegate harnesses as agent files
	delegateMCP, err := AssembleDelegates(runDir, adapter, p.DelegatesTo, p.Dir, DelegateOptions{Config: o.Config, Launch: !o.SkipDelegateLaunch, RootName: p.Name, RootTransport: p.Transport, RootModelTiers: p.ModelTiers(), SkipIncludeWarnings: o.SkipIncludeWarnings})
	if err != nil {
		return res, fmt.Errorf("assembling delegates: %w", err)
	}

	// A parent with A2A delegates reaches them with the a2a CLI: its skill
	// and ynh's companion skill go in the vendor's skill folder.
	if o.A2AFiles != nil {
		if err = o.A2AFiles(runDir); err != nil {
			return res, fmt.Errorf("assembling delegates: %w", err)
		}
	}

	// Vendor-native hook config files, and the scripts those hooks run.
	hookRoot := o.HookRoot
	if hookRoot == nil {
		hookRoot = p
	}
	hookWarnings, err := WriteComposedSessionHooks(runDir, adapter, hookRoot, o.Resolved, DelegateServerNames(delegateMCP)...)
	if err != nil {
		return res, err
	}
	warn.Print(os.Stderr, hookWarnings...)
	if !o.SkipIncludeWarnings {
		warn.Print(os.Stderr, EmptyIncludeWarnings(o.Resolved)...)
	}

	res.DelegateMCP = delegateMCP
	if !o.SkipMCP {
		if err = writeMCP(o, &res); err != nil {
			return res, err
		}
	}

	// After hooks and MCP, so the manifest's path pointers are accurate.
	if err = writeManifest(o); err != nil {
		return res, err
	}

	// The per-run instructions are appended into the tree (Copilot, Cursor,
	// OpenCode), so they go in before the seal: written into a shared, reused
	// snapshot they would pile up across runs. They are part of the hash.
	if o.RuntimeInstructions != "" {
		extraArgs, rErr := adapter.ApplyRuntimeInstructions(runDir, o.RuntimeInstructions)
		if rErr != nil {
			return res, fmt.Errorf("applying runtime instructions: %w", rErr)
		}
		res.InstructionsArgs = extraArgs
		res.InstructionsApplied = true
	}

	// OpenCode's workspace grant is a rule appended to each agent file, so it
	// is written into the tree before the seal, like the per-run instructions.
	if o.WorkspaceGrant != nil && adapter.Name() == "opencode" {
		granted, gErr := o.WorkspaceGrant()
		if gErr != nil {
			return res, gErr
		}
		if len(granted) > 0 {
			if err = vendor.GrantOpenCodeWorkspace(runDir, granted); err != nil {
				return res, err
			}
		}
	}

	// Files a vendor writes at launch go in before the seal too, so a launch
	// only reads the run dir.
	if prep, ok := adapter.(vendor.LaunchPreparer); ok && !o.SkipPrepareLaunch {
		if err = prep.PrepareLaunch(runDir); err != nil {
			return res, fmt.Errorf("preparing launch: %w", err)
		}
	}
	return res, nil
}

// removeFile is os.Remove, replaced by tests.
var removeFile = os.Remove

// ComposeMCP composes the MCP servers into a tree built with SkipMCP, and
// writes its plugin manifest again so it names them. It is the run-time half of
// an image build: o.Dir is the baked tree, which is kept on any error. A tree
// with no server to add or remove is not written to, so it can be read-only.
func ComposeMCP(o BuildOptions) (res BuildResult, err error) {
	// A file an earlier run of this container wrote goes first, so a server
	// this run does not select is not left behind.
	probe, err := o.Adapter.GenerateMCPConfig(map[string]plugin.MCPServer{"probe": {Command: "probe"}})
	if err != nil {
		return res, fmt.Errorf("generating MCP config: %w", err)
	}
	stale := false
	for rel := range probe {
		// Look before removing: on a read-only filesystem Linux fails the
		// removal of a file that is not there with EROFS, not ErrNotExist.
		path := filepath.Join(o.Dir, rel)
		if _, sErr := os.Lstat(path); errors.Is(sErr, fs.ErrNotExist) {
			continue
		}
		if rErr := removeFile(path); rErr != nil {
			return res, fmt.Errorf("removing MCP config: %w", rErr)
		}
		stale = true
	}
	if err = writeMCP(o, &res); err != nil {
		return res, err
	}
	if stale || len(res.SecretFiles) > 0 {
		err = writeManifest(o)
	}
	return res, err
}

// writeMCP composes the MCP servers and writes the vendor's files for them.
func writeMCP(o BuildOptions, res *BuildResult) error {
	p, adapter, runDir := o.Harness, o.Adapter, o.Dir

	// Vendor-native MCP config files. The servers are the root's and those of
	// every included harness, composed. ynh is the client here in the Agent
	// Plugins sense: it resolves the plugin's placeholders and ./ paths
	// against where the package really is, and gives the package a data
	// directory that outlives this run.
	dataDir := harness.PluginDataDir(p)
	servers, mcpSources, err := harness.ComposeMCPServers(p, resolver.IncludedHarnesses(o.Resolved), dataDir, os.LookupEnv)
	if err != nil {
		return err
	}
	res.MCPSources = mcpSources
	res.EnvPassthrough = harness.ComposedEnvPassthrough(p, resolver.IncludedHarnesses(o.Resolved))
	res.DeclaredMCP = slices.Sorted(maps.Keys(servers))
	res.ComposedMCP = maps.Clone(servers)

	for _, x := range o.ExtraServers {
		if x.Entry == nil {
			continue
		}
		if _, taken := servers[x.Name]; taken {
			err = fmt.Errorf("%s", x.Collision)
			return err
		}
		if servers == nil {
			servers = map[string]plugin.MCPServer{}
		}
		servers[x.Name] = *x.Entry
	}
	if len(servers) > 0 {
		if !o.SkipDataDir {
			if err = os.MkdirAll(dataDir, 0o755); err != nil {
				return fmt.Errorf("creating plugin data dir: %w", err)
			}
		}
		mcpFiles, gErr := adapter.GenerateMCPConfig(servers)
		if gErr != nil {
			return fmt.Errorf("generating MCP config: %w", gErr)
		}
		// The servers are expanded, so these files hold secrets: 0600 in 0700.
		if err = vendor.WriteSecretFiles(runDir, mcpFiles); err != nil {
			return fmt.Errorf("writing MCP config: %w", err)
		}
		for rel := range mcpFiles {
			res.SecretFiles = append(res.SecretFiles, rel)
		}
		if adapter.Name() == "codex" && !o.SkipCodexEnvPassthrough {
			names := append(slices.Clone(res.EnvPassthrough), o.CodexEnvExtra...)
			if err = vendor.WriteCodexEnvPassthrough(runDir, names); err != nil {
				return fmt.Errorf("writing env_passthrough names: %w", err)
			}
		}
	}
	return nil
}

// writeManifest writes the vendor's plugin manifest, with a pointer to each
// hook and MCP file the tree holds.
func writeManifest(o BuildOptions) error {
	p, adapter, runDir := o.Harness, o.Adapter, o.Dir
	var err error

	// The real manifest, not a synthesized one: h.Version is populated and
	// correct here, and this path agrees with `ynd export`.
	pj := &plugin.HarnessJSON{
		Name:        p.Name,
		Version:     p.Version,
		Description: p.Description,
		Author:      p.Author,
		Keywords:    p.Keywords,
	}
	manifestFiles, err := adapter.GeneratePluginManifest(pj, runDir)
	if err != nil {
		return fmt.Errorf("writing plugin manifest: %w", err)
	}
	// The plugin the vendor loads is named from its own manifest. Without one
	// the vendor falls back to the directory name, and the harness's MCP tools
	// come out as plugin:.claude:<server>.
	if namer, ok := adapter.(vendor.SessionPluginNamer); ok && !o.SkipSessionPlugin {
		extra, nErr := namer.GenerateSessionPluginManifest(pj, runDir)
		if nErr != nil {
			return fmt.Errorf("writing plugin manifest: %w", nErr)
		}
		maps.Copy(manifestFiles, extra)
	}
	for relPath, content := range manifestFiles {
		absPath := filepath.Join(runDir, relPath)
		if err = os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			return fmt.Errorf("creating manifest dir: %w", err)
		}
		if err = os.WriteFile(absPath, content, 0o644); err != nil {
			return fmt.Errorf("writing manifest %s: %w", relPath, err)
		}
	}
	return nil
}
