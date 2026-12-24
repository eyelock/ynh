// `ynh vendors`, and the per-vendor symlink install/clean actions `ynh run`
// exposes through --install and --clean.

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/eyelock/ynh/internal/agent"
	"github.com/eyelock/ynh/internal/backend"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/symlink"
	"github.com/eyelock/ynh/internal/vendor"
)

func cmdVendors(args []string) error {
	return cmdVendorsTo(args, os.Stdout, os.Stderr)
}

// vendorEntry is the JSON shape for a single vendor in `ynh vendors --format json`.
type vendorEntry struct {
	Name                  string `json:"name"`
	DisplayName           string `json:"display_name"`
	CLI                   string `json:"cli"`
	ConfigDir             string `json:"config_dir"`
	Available             bool   `json:"available"`
	SupportsInitialPrompt bool   `json:"supports_initial_prompt"`
	SupportsResume        bool   `json:"supports_resume"`
	// SupportsAgentRun is whether `ynh agent run` can drive it,
	// SupportsEffort whether it takes a reasoning effort, and SupportsContext
	// whether it takes a context level.
	SupportsAgentRun bool `json:"supports_agent_run"`
	SupportsEffort   bool `json:"supports_effort"`
	SupportsContext  bool `json:"supports_context"`
	// KeyEnv names the variables the vendor CLI reads a key or token from,
	// and KeyRequired whether one must be set (false when a stored sign-in
	// works too).
	KeyEnv      []string `json:"key_env"`
	KeyRequired bool     `json:"key_required"`
}

// vendorKeyEnv is each vendor CLI's key variables. OpenCode's depend on the
// provider the model names, so it lists none. Every vendor also takes a stored
// sign-in (or needs none), so no key is required.
var vendorKeyEnv = map[string][]string{
	"claude":   {"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"},
	"codex":    {"CODEX_API_KEY"},
	"copilot":  {"COPILOT_GITHUB_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"},
	"cursor":   {"CURSOR_API_KEY"},
	"opencode": {},
}

func cmdVendorsTo(args []string, stdout, stderr io.Writer) error {
	structured := detectJSONFormat(args)

	format := "text"
	i := 0
	for i < len(args) {
		switch args[i] {
		case "--format":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--format requires a value")
			}
			i++
			format = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				return cliError(stderr, structured, errCodeInvalidInput,
					fmt.Sprintf("unknown flag: %s", args[i]))
			}
			return cliError(stderr, structured, errCodeInvalidInput,
				fmt.Sprintf("unexpected argument: %s", args[i]))
		}
		i++
	}

	switch format {
	case "text":
		return printVendorsText(stdout)
	case "json":
		return printVendorsJSON(stdout)
	default:
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("invalid --format value %q (want text or json)", format))
	}
}

func printVendorsText(w io.Writer) error {
	entries, err := vendorEntries()
	if err != nil {
		return err
	}

	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tDISPLAY NAME\tCLI\tCONFIG DIR\tAVAILABLE")

	for _, e := range entries {
		available := "false"
		if e.Available {
			available = "true"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			e.Name, e.DisplayName, e.CLI, e.ConfigDir, available)
	}

	return tw.Flush()
}

// vendorEntries lists the registered vendor adapters, plus one extra row per
// (backend, vendor) pair declared in ~/.ynh/config.json's "backends" map.
// Backend rows use the same "<backend>/<vendor>" spec accepted by -v (see
// backend.ParseSpec) as their name — discoverable without guessing at
// installed models, which config deliberately doesn't store (the model is
// supplied live in the -v string, not pinned in config).
func vendorEntries() ([]vendorEntry, error) {
	entries := make([]vendorEntry, 0, len(vendor.Available()))
	for _, name := range vendor.Available() {
		adapter, err := vendor.Get(name)
		if err != nil {
			return nil, fmt.Errorf("loading vendor %s: %w", name, err)
		}
		_, lookErr := exec.LookPath(adapter.CLIName())
		supportsIP := false
		if ip, ok := adapter.(initialPrompter); ok {
			supportsIP = ip.SupportsInitialPrompt()
		}
		entries = append(entries, vendorEntry{
			Name:                  adapter.Name(),
			DisplayName:           adapter.DisplayName(),
			CLI:                   adapter.CLIName(),
			ConfigDir:             adapter.ConfigDir(),
			Available:             lookErr == nil,
			SupportsInitialPrompt: supportsIP,
			SupportsResume:        adapter.SupportsResume(),
			SupportsAgentRun:      agent.SupportsBackend(adapter.Name()),
			SupportsEffort:        agent.SupportsEffort(adapter.Name()),
			SupportsContext:       delegation.SupportsContext(adapter.Name()),
			KeyEnv:                vendorKeyEnv[adapter.Name()],
		})
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}

	var backendNames []string
	for name := range cfg.Backends {
		backendNames = append(backendNames, name)
	}
	sort.Strings(backendNames)

	for _, backendName := range backendNames {
		var vendorNames []string
		for name := range cfg.Backends[backendName].Vendors {
			vendorNames = append(vendorNames, name)
		}
		sort.Strings(vendorNames)

		// Query the backend for installed models, if it declares a type ynh
		// knows how to ask (currently just "ollama"). This is best-effort:
		// an unreachable server or unrecognized type just falls back to a
		// bare "<backend>/<vendor>" row instead of failing the listing.
		models, _ := backend.ListModels(cfg, backendName)

		for _, vn := range vendorNames {
			adapter, err := vendor.Get(vn)
			if err != nil {
				// Config names a vendor ynh doesn't know; skip it rather
				// than failing the whole listing over one bad entry.
				continue
			}
			_, lookErr := exec.LookPath(adapter.CLIName())
			supportsIP := false
			if ip, ok := adapter.(initialPrompter); ok {
				supportsIP = ip.SupportsInitialPrompt()
			}

			if len(models) == 0 {
				entries = append(entries, vendorEntry{
					Name:                  backendName + "/" + vn,
					DisplayName:           fmt.Sprintf("%s (%s)", adapter.DisplayName(), backendName),
					CLI:                   adapter.CLIName(),
					ConfigDir:             adapter.ConfigDir(),
					Available:             lookErr == nil,
					SupportsInitialPrompt: supportsIP,
					SupportsResume:        adapter.SupportsResume(),
					SupportsEffort:        agent.SupportsEffort(vn),
					SupportsContext:       delegation.SupportsContext(vn),
					KeyEnv:                []string{},
				})
				continue
			}

			for _, model := range models {
				entries = append(entries, vendorEntry{
					Name:                  backendName + "/" + vn + "/" + model,
					DisplayName:           fmt.Sprintf("%s (%s · %s)", adapter.DisplayName(), backendName, model),
					CLI:                   adapter.CLIName(),
					ConfigDir:             adapter.ConfigDir(),
					Available:             lookErr == nil,
					SupportsInitialPrompt: supportsIP,
					SupportsResume:        adapter.SupportsResume(),
					SupportsEffort:        agent.SupportsEffort(vn),
					SupportsContext:       delegation.SupportsContext(vn),
					KeyEnv:                []string{},
				})
			}
		}
	}

	return entries, nil
}

func printVendorsJSON(w io.Writer) error {
	entries, err := vendorEntries()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding vendors: %w", err)
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}

func cmdInstallVendor(adapter vendor.Adapter, stagingDir string, harnessName string) error {
	projectDir, err := os.Getwd()
	if err != nil {
		return err
	}

	entries, err := adapter.Install(stagingDir, projectDir)
	if err != nil {
		return err
	}

	if len(entries) > 0 {
		log, err := symlink.LoadLog()
		if err != nil {
			return err
		}
		log.Record(harnessName, adapter.Name(), projectDir, entries)
		if err := log.Save(); err != nil {
			return err
		}
		fmt.Printf("Installed %d symlinks for %s (%s) in %s:\n\n", len(entries), harnessName, adapter.Name(), projectDir)
		for _, entry := range entries {
			rel, _ := filepath.Rel(projectDir, entry.Link)
			fmt.Printf("  %s -> %s\n", rel, entry.Target)
		}
	}
	return nil
}

func cmdCleanVendor(adapter vendor.Adapter, harnessName string) error {
	projectDir, err := os.Getwd()
	if err != nil {
		return err
	}

	log, err := symlink.LoadLog()
	if err != nil {
		return err
	}

	installation := log.FindInstallation(harnessName, adapter.Name(), projectDir)
	if installation == nil {
		fmt.Printf("No %s installation found for harness %q in %s\n", adapter.Name(), harnessName, projectDir)
		return nil
	}

	if err := adapter.Clean(installation.Symlinks); err != nil {
		return err
	}

	log.RemoveInstallation(harnessName, adapter.Name(), projectDir)
	if err := log.Save(); err != nil {
		return err
	}

	fmt.Printf("Cleaned %s symlinks for harness %q in %s\n", adapter.Name(), harnessName, projectDir)
	return nil
}
