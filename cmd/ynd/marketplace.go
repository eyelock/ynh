package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/marketplace"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/vendor"
)

func cmdMarketplace(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ynd marketplace build [registry-index] [flags]")
	}

	switch args[0] {
	case "build":
		return cmdMarketplaceBuild(args[1:], os.Stderr)
	case "-h", "--help", "help":
		return errHelp
	default:
		return fmt.Errorf("unknown marketplace subcommand: %s\nusage: ynd marketplace build [registry-index] [flags]", args[0])
	}
}

// cmdMarketplaceBuild writes each vendor's marketplace index from the registry
// index, listing the files it wrote on stderr.
func cmdMarketplaceBuild(args []string, stderr io.Writer) error {
	var (
		outputDir  string
		vendors    string
		clean      bool
		indexFile  string
		formatFlag bool
	)

	i := 0
	for i < len(args) {
		switch args[i] {
		case "-o", "--output":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			i++
			outputDir = args[i]
		case "-v", "--vendor":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			i++
			vendors = args[i]
		case "--clean":
			clean = true
		case "-y", "--yes":
			// Accepted and ignored: nothing here asks a question.
		case "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires a value")
			}
			i++
			formatFlag = true
		case "-h", "--help":
			return errHelp
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag: %s", args[i])
			}
			if indexFile != "" {
				return fmt.Errorf("unexpected argument: %s", args[i])
			}
			indexFile = args[i]
		}
		i++
	}

	// The registry index is the build input (ynh #395): with no argument the
	// manifest directory's index is read, and an explicit path to a registry
	// index works too.
	if indexFile == "" && plugin.IsRegistryDir(".") {
		indexFile = plugin.MarketplacePath(".")
	}
	if indexFile != "" && plugin.InManifestDir(indexFile) {
		if clean || formatFlag {
			return fmt.Errorf("--clean and --format are not supported: a registry index is written in place, beside its repository root's vendor directories")
		}
		// A build config left at that root is refused too, rather than ignored.
		rootConfig := filepath.Join(plugin.HarnessRoot(indexFile), "marketplace.json")
		if classifyMarketplace(rootConfig) == shapeBuildConfig {
			return fmt.Errorf("%s: %s", rootConfig, marketplace.BuildConfigRefusal)
		}
		return buildFromRegistryIndex(indexFile, outputDir, vendors, stderr)
	}

	// Anything else is refused and nothing is built. A build config, given or
	// found at the root, is named for what it is (ynh #1067).
	given := indexFile != ""
	if !given {
		indexFile = "marketplace.json"
	}
	if classifyMarketplace(indexFile) == shapeBuildConfig {
		return fmt.Errorf("%s: %s", indexFile, marketplace.BuildConfigRefusal)
	}
	if given {
		if _, err := os.Stat(indexFile); err != nil {
			return fmt.Errorf("reading registry index: %w", err)
		}
		return fmt.Errorf("%s is not a registry index: ynd marketplace build reads .agents/harness/marketplace.json", indexFile)
	}
	return fmt.Errorf("no registry index: ynd marketplace build reads .agents/harness/marketplace.json, and the current directory has none")
}

// buildFromRegistryIndex writes each vendor's marketplace index from the
// registry index at path, in place under the repository root (the folder that
// holds the manifest directory) unless -o names another.
func buildFromRegistryIndex(path, outputDir, vendors string, stderr io.Writer) error {
	idx, err := marketplace.LoadRegistryIndex(path)
	if err != nil {
		return err
	}
	if outputDir == "" {
		outputDir = plugin.HarnessRoot(path)
	}
	if vendors == "" {
		vendors = resolveVendorEnv()
	}
	var vendorList []string
	if vendors != "" {
		for _, v := range strings.Split(vendors, ",") {
			v = strings.TrimSpace(v)
			if _, err := vendor.Get(v); err != nil {
				return err
			}
			vendorList = append(vendorList, v)
		}
	}
	written, err := marketplace.BuildFromRegistryIndex(idx, marketplace.RegistryBuildOptions{OutputDir: outputDir, Vendors: vendorList})
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stderr, "Wrote %d vendor index(es) from %s under %s:\n", len(written), path, outputDir)
	for _, w := range written {
		_, _ = fmt.Fprintf(stderr, "  %s\n", w)
	}
	return nil
}
