package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/plugin"
)

// cmdMigrate runs the format migration chain against a directory tree.
// Idempotent — the chain no-ops when no migrator applies.
//
// The command itself knows nothing about specific migrations. Adding or
// removing a migrator in internal/migration/ changes what this command
// handles automatically. Storage relocation is intentionally excluded;
// ynh itself triggers that when installing or relocating harnesses.
func cmdMigrate(args []string) error {
	var target string
	dryRun := false
	yes := false
	explicitTarget := false

	for _, a := range args {
		switch a {
		case "-h", "--help":
			printMigrateUsage()
			return nil
		case "--dry-run", "-n":
			dryRun = true
		case "-y", "--yes":
			yes = true
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown flag: %s", a)
			}
			if target != "" {
				return fmt.Errorf("unexpected argument %q", a)
			}
			target = a
			explicitTarget = true
		}
	}

	if target == "" {
		target = "."
	}

	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("target %q: %w", target, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("target %q is not a directory", target)
	}

	abs, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("resolving %q: %w", target, err)
	}
	// Hard refusal, before anything is read. These ignore -y: skipping a
	// question is not a licence to rewrite a home directory.
	if reason := refuseToMigrate(abs, explicitTarget); reason != "" {
		return fmt.Errorf("refusing to migrate %s: %s", abs, reason)
	}

	// MigrateChain, not FormatChain: this command is the owner asking, so it
	// also moves .ynh-plugin/ to .agents/harness/ in source trees, which
	// loading a harness never does.
	chain := migration.MigrateChain()

	dirs, blocked := findMigratableDirs(target, chain)
	for _, b := range blocked {
		fmt.Printf("Left alone: %s\n  %s\n", b.dir, b.reason)
	}
	// A root build config is folded into the registry index (ynh #395, M3).
	// Planned now, so a conflicting name refuses before anything changes.
	fold, err := planBuildConfigFold(abs)
	if err != nil {
		return fmt.Errorf("refusing to fold the build config: %w", err)
	}
	if len(dirs) == 0 && fold == nil {
		fmt.Println("Nothing to migrate.")
		return nil
	}

	// Say what will change before changing it. This command deletes files, and
	// it previously reported what it had done only after doing it (#349).
	if len(dirs) > 0 {
		fmt.Printf("%d director(ies) would be migrated under %s:\n", len(dirs), abs)
	}
	for _, d := range dirs {
		fmt.Printf("  %s\n", d)
		for _, m := range chain {
			if m.Applies(d) {
				fmt.Printf("    %s\n", m.Description())
			}
		}
	}
	if fold != nil {
		fmt.Printf("The build config would be folded:\n  %s\n", fold.describe())
	}
	if dryRun {
		fmt.Println("\nDry run: nothing was changed.")
		return nil
	}
	if !yes && !skipConfirmEnv() {
		// promptAction returns choices[0] on EOF, so the refusing answer is
		// first: a piped stdin must not mean yes.
		if promptAction("\nMigrate these? [y/N] ", "n", "y") != "y" {
			return declined("Aborted. Nothing was migrated.")
		}
	}

	migrated := 0
	for _, dir := range dirs {
		applied, err := chain.Run(dir)
		if err != nil {
			return fmt.Errorf("migrating %s: %w", dir, err)
		}
		if len(applied) > 0 {
			fmt.Printf("Migrated %s\n", dir)
			for _, d := range applied {
				fmt.Printf("  %s\n", d)
			}
			migrated++
		}
	}

	if fold != nil {
		// After the chain, so the index sits where the chain left it.
		if err := fold.apply(); err != nil {
			return fmt.Errorf("folding %s: %w", fold.config, err)
		}
		fmt.Printf("Folded %s into the registry index (%d added, %d already listed)\n", fold.config, len(fold.result.Added), len(fold.result.Already))
	}

	// The fold is not a directory: it is reported above, and not counted here.
	switch {
	case migrated > 0:
		fmt.Printf("Migrated %d director(ies).\n", migrated)
	case fold == nil:
		fmt.Println("Nothing to migrate.")
	}
	return nil
}

// blockedDir is a directory whose .ynh-plugin/ ynd migrate will not move, and
// why.
type blockedDir struct {
	dir, reason string
}

// findMigratableDirs walks root and returns every directory where at least
// one migrator in chain applies, and every directory whose .ynh-plugin/ is
// left alone (see migration.ManifestDirBlocked). The walker never enters a
// manifest directory (migrator targets are the parent harness/registry dir).
func findMigratableDirs(root string, chain migration.Chain) ([]string, []blockedDir) {
	var dirs []string
	var blocked []blockedDir
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if d.Name() == plugin.AgentsDir || d.Name() == plugin.LegacyPluginDir || skipDuringMigrate[d.Name()] {
			return filepath.SkipDir
		}
		if reason := migration.ManifestDirBlocked(path); reason != "" {
			blocked = append(blocked, blockedDir{dir: path, reason: reason})
		}
		for _, m := range chain {
			if m.Applies(path) {
				dirs = append(dirs, path)
				return nil
			}
		}
		return nil
	})
	return dirs, blocked
}

func printMigrateUsage() {
	fmt.Println(`ynd migrate - run the format migration chain

Runs every registered format migrator against the target directory tree.
Migrators decide whether they apply based on the directory contents,
so the command works for any format transition handled by the chain.

This includes moving the old .ynh-plugin/ manifest directory to
.agents/harness/. A tree where both exist, or where .ynh-plugin is a
symlink or holds one, is listed as left alone and nothing in it is moved.

A marketplace.json build config at the root (one that lists "harnesses"
with typed entries) is folded into the registry index, which is created if
there is none, and removed. A name listed in both with a different source
refuses and changes nothing, and so does a harness outside the index's
metadata.harnessRoot. The build config is read by ynd marketplace
build for one release only.

Usage:
  ynd migrate [path]              Migrate all matching dirs under path (default: .)

Options:
  -h, --help                      Show this help
Flags:
  -n, --dry-run          List what would change and exit without changing it
  -y, --yes              Skip the confirmation prompt (also $YNH_YES, or CI)

Refuses outright, ignoring -y, for a filesystem root or your home directory,
and for a git working copy when no path is given. Skips .git, node_modules
and vendor.`)
}

// skipDuringMigrate are directories a format migration has no business
// entering. Nothing ynh wrote lives in them, and a registry.json inside
// node_modules belongs to somebody else (#348, #349).
var skipDuringMigrate = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
}

// refuseToMigrate reports why a target must not be swept, or "" when it may be.
//
// A pure predicate: it reads nothing it could damage and is kept separate from
// the code that migrates, per .claude/rules/destructive-operations.md.
//
// The git-working-copy refusal applies only when no target was given. Pointing
// this at a repository deliberately is legitimate; defaulting into one because
// of the directory you happened to be in is how this repo's own fixtures were
// deleted.
func refuseToMigrate(abs string, explicitTarget bool) string {
	if filepath.Dir(abs) == abs {
		return "it is a filesystem root"
	}
	if home, err := os.UserHomeDir(); err == nil && sameDir(abs, home) {
		return "it is your home directory"
	}
	if !explicitTarget {
		if fi, err := os.Stat(filepath.Join(abs, ".git")); err == nil && (fi.IsDir() || fi.Mode().IsRegular()) {
			return "it is a git working copy and no target was given; pass the path explicitly if you mean it"
		}
	}
	return ""
}
