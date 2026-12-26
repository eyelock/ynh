package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/pathutil"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
)

// forkResult is the JSON shape for a successful ynh fork operation.
type forkResult struct {
	Capabilities  string             `json:"capabilities"`
	YnhVersion    string             `json:"ynh_version"`
	Name          string             `json:"name"`
	Path          string             `json:"path"`
	InstalledFrom *listInstalledFrom `json:"installed_from,omitempty"`
}

func cmdFork(args []string) error {
	return cmdForkTo(args, os.Stdout, os.Stderr)
}

func cmdForkTo(args []string, stdout, stderr io.Writer) error {
	structured := detectJSONFormat(args)

	format := "text"
	var toPath string
	var name string
	var newName string
	i := 0
	for i < len(args) {
		switch args[i] {
		case "--format":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--format requires a value")
			}
			i++
			format = args[i]
		case "--to":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--to requires a value")
			}
			i++
			toPath = args[i]
		case "--name":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--name requires a value")
			}
			i++
			newName = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				return cliError(stderr, structured, errCodeInvalidInput,
					fmt.Sprintf("unknown flag: %s", args[i]))
			}
			if name != "" {
				return cliError(stderr, structured, errCodeInvalidInput,
					fmt.Sprintf("unexpected argument: %s", args[i]))
			}
			name = args[i]
		}
		i++
	}

	if name == "" {
		return cliError(stderr, structured, errCodeInvalidInput, "usage: ynh fork <harness-name> [--to <path>] [--name <new>]")
	}
	if newName != "" && !harness.IsValidName(newName) {
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("invalid --name value %q: must match %s", newName, harness.ValidNamePattern()))
	}

	switch format {
	case "text", "json":
		// both handled below
	default:
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("invalid --format value %q (want text or json)", format))
	}

	// Load source harness. Rejects bare names and the legacy "@" form — a
	// canonical id (e.g. "github.com/org/repo/name" or "local/name") is required.
	p, err := harness.LoadQualified(name)
	if err != nil {
		code := errCodeNotFound
		if !strings.Contains(err.Error(), "not found") {
			code = errCodeIOError
		}
		return cliError(stderr, structured, code, err.Error())
	}

	// installName is the name the fork registers under and writes into its
	// own plugin.json. Defaults to the source name; --name lets the user
	// fork while keeping the upstream installed (otherwise the clash check
	// would force them to uninstall first).
	installName := p.Name
	if newName != "" {
		installName = newName
	}

	// Resolve destination directory
	destDir := toPath
	if destDir == "" {
		cwd, cwdErr := os.Getwd()
		if cwdErr != nil {
			return cliError(stderr, structured, errCodeIOError,
				fmt.Sprintf("getting working directory: %v", cwdErr))
		}
		destDir = filepath.Join(cwd, installName)
	}
	absDestDir, absErr := filepath.Abs(destDir)
	if absErr != nil {
		return cliError(stderr, structured, errCodeIOError,
			fmt.Sprintf("resolving destination path: %v", absErr))
	}

	// Refuse to overwrite an existing directory
	if _, statErr := os.Stat(absDestDir); statErr == nil {
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("destination already exists: %s", absDestDir))
	}

	// Clash check: refuse to register if an install already claims this name
	// via a pointer (schema-1 name-keyed or schema-2 id-keyed) or a schema-1
	// flat tree at HarnessesDir/<installName>. Schema-2 id-keyed trees at
	// HarnessesDir/local--<installName> are intentionally NOT clashed: that
	// is the canonical shape of the install being forked from when forking
	// without --name. Installs under a different canonical id (different
	// namespace) are always fine.
	forkID := "local/" + installName
	if existing, err := harness.LoadPointer(installName); err == nil && existing != nil {
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("harness %q is already installed (registered at %s)", installName, existing.Source))
	}
	if existing, err := harness.LoadPointerByID(forkID); err == nil && existing != nil {
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("harness %q is already installed (registered at %s)", installName, existing.Source))
	}
	if _, err := os.Stat(harness.InstalledDir(installName)); err == nil {
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("harness %q is already installed (uninstall it first, or pass --name to fork under a different name)", installName))
	}

	// p.Dir is the resolved install directory — works for both flat and
	// namespaced layouts (.ynh/harnesses/<ns--repo>/<name>/).
	installDir := p.Dir

	// Refused before anything is written.
	if err := checkForkable(p); err != nil {
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("cannot fork %q: %v", p.Name, err))
	}

	// Copy harness files to destination
	if mkErr := os.MkdirAll(absDestDir, 0o755); mkErr != nil {
		return cliError(stderr, structured, errCodeIOError,
			fmt.Sprintf("creating destination directory: %v", mkErr))
	}
	if copyErr := assembler.CopyDir(installDir, absDestDir); copyErr != nil {
		_ = os.RemoveAll(absDestDir)
		return cliError(stderr, structured, errCodeIOError,
			fmt.Sprintf("copying harness: %v", copyErr))
	}

	// The copied tree may carry the source harness's installed.json
	// (e.g. a tree-form install of "registry" type). Strip it: the fork's
	// provenance lives on the pointer file from schema 3 onward, not in
	// the user's source tree. Tolerate absence.
	if err := os.Remove(plugin.InstalledPath(absDestDir)); err != nil && !os.IsNotExist(err) {
		_ = os.RemoveAll(absDestDir)
		return cliError(stderr, structured, errCodeIOError,
			fmt.Sprintf("stripping inherited installed.json: %v", err))
	}

	// Rewrite plugin.json's name field when --name was given. Required
	// for identity coherence: Load(installName) returns a Harness whose
	// p.Name must equal installName, otherwise downstream code (run dirs,
	// launcher exec, profile lookup) gets confused. Provenance survives —
	// the upstream identity is preserved in installed_from.forked_from.
	if newName != "" {
		hj, loadErr := plugin.LoadPluginJSON(absDestDir)
		if loadErr != nil {
			_ = os.RemoveAll(absDestDir)
			return cliError(stderr, structured, errCodeIOError,
				fmt.Sprintf("reading fork manifest: %v", loadErr))
		}
		hj.Name = installName
		if saveErr := plugin.SavePluginJSON(absDestDir, hj); saveErr != nil {
			_ = os.RemoveAll(absDestDir)
			return cliError(stderr, structured, errCodeIOError,
				fmt.Sprintf("renaming fork manifest: %v", saveErr))
		}
	}

	// Build forked_from from source provenance
	ff := buildForkedFrom(p)

	// Register the fork via a pointer file. The pointer carries the full
	// provenance record — source_type, source path, installed_at,
	// forked_from — so the user's source tree stays free of ynh metadata.
	// (Pre-schema-3 ynh fork wrote a .agents/harness/installed.json into the
	// source tree; the schema-3 migration absorbs any leftover ones.)
	ins := plugin.InstalledJSON{
		SourceType:  "local",
		Source:      absDestDir,
		InstalledAt: time.Now().UTC().Format(time.RFC3339),
		ForkedFrom:  ff,
	}
	ptr := &harness.Pointer{
		ID:            forkID,
		Name:          installName,
		InstalledJSON: ins,
	}
	if err := harness.SavePointerByID(ptr); err != nil {
		_ = os.RemoveAll(absDestDir)
		return cliError(stderr, structured, errCodeIOError,
			fmt.Sprintf("registering fork: %v", err))
	}

	// Generate launcher so the fork is fully runnable as `<installName>`,
	// matching ynh install. The launcher delegates to `ynh run <id>` using
	// the fork's canonical id ("local/<installName>") — schema 2 rejects
	// bare-name refs at the resolver, so the launcher must pass the id.
	// Skip for the reserved "ynh" name to avoid shadowing the binary.
	if installName != "ynh" {
		if err := generateLauncher(installName, forkID); err != nil {
			_ = harness.RemovePointerByID(forkID)
			_ = os.RemoveAll(absDestDir)
			return cliError(stderr, structured, errCodeIOError,
				fmt.Sprintf("generating launcher: %v", err))
		}
	}

	if format == "json" {
		result := forkResult{
			Capabilities: config.CapabilitiesVersion,
			YnhVersion:   config.Version,
			Name:         installName,
			Path:         absDestDir,
			InstalledFrom: &listInstalledFrom{
				SourceType:  "local",
				Source:      absDestDir,
				InstalledAt: ins.InstalledAt,
				ForkedFrom:  buildListForkedFrom(ff),
			},
		}
		data, jsonErr := json.MarshalIndent(result, "", "  ")
		if jsonErr != nil {
			return fmt.Errorf("encoding fork result: %w", jsonErr)
		}
		_, err = fmt.Fprintln(stdout, string(data))
		return err
	}

	// Text output
	if installName != p.Name {
		_, _ = fmt.Fprintf(stdout, "Forked harness %q as %q to %s\n", p.Name, installName, absDestDir)
	} else {
		_, _ = fmt.Fprintf(stdout, "Forked harness %q to %s\n", p.Name, absDestDir)
	}
	if p.InstalledFrom != nil {
		_, _ = fmt.Fprintf(stdout, "  Source:  %s (%s)\n", p.InstalledFrom.Source, p.InstalledFrom.SourceType)
	}
	if p.Version != "" {
		_, _ = fmt.Fprintf(stdout, "  Version: %s\n", p.Version)
	}
	return nil
}

// checkForkable refuses to fork a fetched harness that holds what ynh refuses
// to run from it. A fork counts as the user's own harness, so a symlink out of
// the folder or a source naming a directory on this machine would be followed
// there. A relative source that climbs out of the folder is refused too: in a
// fork it names whatever sits beside the fork.
func checkForkable(p *harness.Harness) error {
	if !resolver.IsFetched(p.Dir) {
		return nil
	}
	if err := pathutil.CheckLinks(p.Dir); err != nil {
		return err
	}
	if err := checkFetchedSources(p); err != nil {
		return err
	}
	for _, gs := range manifestSources(p) {
		if !strings.HasPrefix(gs.Git, ".") {
			continue
		}
		if clean := filepath.ToSlash(filepath.Clean(gs.Git)); clean == ".." || strings.HasPrefix(clean, "../") {
			return fmt.Errorf("source %q leads out of the harness folder, and in a fork would read whatever sits beside it", gs.Git)
		}
	}
	return nil
}

// buildForkedFrom derives the ForkedFromJSON record from a loaded source harness.
func buildForkedFrom(p *harness.Harness) *plugin.ForkedFromJSON {
	if p.InstalledFrom == nil {
		return &plugin.ForkedFromJSON{
			SourceType: "local",
			Source:     p.Dir,
			Version:    p.Version,
		}
	}
	return &plugin.ForkedFromJSON{
		SourceType:   p.InstalledFrom.SourceType,
		Source:       p.InstalledFrom.Source,
		Ref:          p.InstalledFrom.Ref,
		SHA:          p.InstalledFrom.SHA,
		Path:         p.InstalledFrom.Path,
		RegistryName: p.InstalledFrom.RegistryName,
		Version:      p.Version,
	}
}

// buildListForkedFrom converts a plugin.ForkedFromJSON to its list.go wire shape.
func buildListForkedFrom(ff *plugin.ForkedFromJSON) *listForkedFrom {
	if ff == nil {
		return nil
	}
	return &listForkedFrom{
		SourceType:   ff.SourceType,
		Source:       ff.Source,
		Ref:          ff.Ref,
		SHA:          ff.SHA,
		Path:         ff.Path,
		RegistryName: ff.RegistryName,
		Version:      ff.Version,
	}
}
