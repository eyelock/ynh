package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/resolver"
)

func cmdDelegate(args []string) error {
	return cmdDelegateTo(args, os.Stdout)
}

func cmdDelegateTo(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ynh delegate <add|remove|update>")
	}
	switch args[0] {
	case "add":
		return cmdDelegateAdd(args[1:], stdout)
	case "remove":
		return cmdDelegateRemove(args[1:], stdout)
	case "update":
		return cmdDelegateUpdate(args[1:], stdout)
	default:
		return fmt.Errorf("unknown delegate subcommand: %s\nUsage: ynh delegate <add|remove|update>", args[0])
	}
}

func cmdDelegateAdd(args []string, stdout io.Writer) error {
	var opts harness.DelegateAddOptions
	var positional []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--path":
			if i+1 >= len(args) {
				return fmt.Errorf("--path requires a value")
			}
			i++
			opts.Path = args[i]
		case "--ref":
			if i+1 >= len(args) {
				return fmt.Errorf("--ref requires a value")
			}
			i++
			opts.Ref = args[i]
		case "--profile":
			if i+1 >= len(args) {
				return fmt.Errorf("--profile requires a value")
			}
			i++
			opts.Profile = args[i]
		case "--focus":
			if i+1 >= len(args) {
				return fmt.Errorf("--focus requires a value")
			}
			i++
			opts.Focus = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag: %s", args[i])
			}
			positional = append(positional, args[i])
		}
	}

	if len(positional) != 2 {
		return fmt.Errorf("usage: ynh delegate add <harness> <url> [--ref <ref>] [--path <subdir>] [--profile <name> | --focus <name>]")
	}

	harnessRef, url := positional[0], positional[1]
	if err := checkDelegateURLScheme(url); err != nil {
		return err
	}

	sel := harness.Delegate{GitSource: harness.GitSource{Git: url, Ref: opts.Ref, Path: opts.Path}, Profile: opts.Profile, Focus: opts.Focus}
	if err := sel.CheckSelection(); err != nil {
		return err
	}

	dir, installed, err := harness.ResolveEditTarget(harnessRef)
	if err != nil {
		return err
	}

	// Delegates are remote: a delegate's identity and pinned SHA come from its
	// Git URL. Hand-written absolute git: entries still resolve locally
	// (ynh #855); this refuses only what the command is given.
	if strings.HasPrefix(url, "file://") || looksLikeLocalPath(url, dir) {
		return fmt.Errorf("delegate %q is a local path: delegates are remote, give a Git URL such as github.com/owner/repo", url)
	}

	if installed {
		gs := harness.GitSource{Git: url, Ref: opts.Ref, Path: opts.Path}
		if err := allowedSource(gs.Git, dir); err != nil {
			return err
		}
		basePath, _, fetchErr := resolver.ResolveGitSource(gs, dir)
		if fetchErr != nil {
			return fmt.Errorf("fetching delegate: %w", fetchErr)
		}
		autoPath, vErr := validateDelegateTarget(basePath, url, opts.Path)
		if vErr != nil {
			return vErr
		}
		if opts.Path == "" && autoPath != "" {
			opts.Path = autoPath
		}
		if opts.Profile != "" || opts.Focus != "" {
			sel.Path = opts.Path
			dh, lErr := harness.LoadDir(filepath.Join(basePath, opts.Path))
			if lErr != nil {
				return fmt.Errorf("loading delegate to check its %s: %w", selectionKind(opts), lErr)
			}
			if cErr := sel.CheckDeclared(dh); cErr != nil {
				return fmt.Errorf("delegate %s %w", sel.Label(), cErr)
			}
		}
	}

	if err := harness.AddDelegate(dir, url, opts); err != nil {
		return err
	}

	msg := fmt.Sprintf("Added delegate %q", url)
	if opts.Path != "" {
		msg += fmt.Sprintf(" (path: %q)", opts.Path)
	}
	if opts.Profile != "" {
		msg += fmt.Sprintf(" (profile: %q)", opts.Profile)
	}
	if opts.Focus != "" {
		msg += fmt.Sprintf(" (focus: %q)", opts.Focus)
	}
	_, _ = fmt.Fprintln(stdout, msg)
	return nil
}

func selectionKind(opts harness.DelegateAddOptions) string {
	if opts.Focus != "" {
		return "focus"
	}
	return "profile"
}

func cmdDelegateRemove(args []string, stdout io.Writer) error {
	var opts harness.DelegateRemoveOptions
	var positional []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--path":
			if i+1 >= len(args) {
				return fmt.Errorf("--path requires a value")
			}
			i++
			opts.Path = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag: %s", args[i])
			}
			positional = append(positional, args[i])
		}
	}

	if len(positional) != 2 {
		return fmt.Errorf("usage: ynh delegate remove <harness> <url> [--path <subdir>]")
	}

	harnessRef, url := positional[0], positional[1]

	dir, _, err := harness.ResolveEditTarget(harnessRef)
	if err != nil {
		return err
	}

	if err := harness.RemoveDelegate(dir, url, opts); err != nil {
		return err
	}

	msg := fmt.Sprintf("Removed delegate %q", url)
	if opts.Path != "" {
		msg += fmt.Sprintf(" (path: %q)", opts.Path)
	}
	_, _ = fmt.Fprintln(stdout, msg)
	return nil
}

func cmdDelegateUpdate(args []string, stdout io.Writer) error {
	var opts harness.DelegateUpdateOptions
	var positional []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--from-path":
			if i+1 >= len(args) {
				return fmt.Errorf("--from-path requires a value")
			}
			i++
			opts.FromPath = args[i]
		case "--path":
			if i+1 >= len(args) {
				return fmt.Errorf("--path requires a value")
			}
			i++
			v := args[i]
			opts.NewPath = &v
		case "--ref":
			if i+1 >= len(args) {
				return fmt.Errorf("--ref requires a value")
			}
			i++
			v := args[i]
			opts.Ref = &v
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag: %s", args[i])
			}
			positional = append(positional, args[i])
		}
	}

	if len(positional) != 2 {
		return fmt.Errorf("usage: ynh delegate update <harness> <url> [--from-path <subdir>] [--path <subdir>] [--ref <ref>]")
	}

	if opts.NewPath == nil && opts.Ref == nil {
		return fmt.Errorf("ynh delegate update: at least one of --path or --ref must be specified")
	}

	harnessRef, url := positional[0], positional[1]
	if err := checkDelegateURLScheme(url); err != nil {
		return err
	}

	dir, installed, err := harness.ResolveEditTarget(harnessRef)
	if err != nil {
		return err
	}

	if installed {
		finalDel, findErr := harness.FindDelegateUpdateTarget(dir, url, opts)
		if findErr != nil {
			return findErr
		}
		gs := harness.GitSource{Git: url, Ref: finalDel.Ref}
		if err := allowedSource(gs.Git, dir); err != nil {
			return err
		}
		if _, _, fetchErr := resolver.ResolveGitSource(gs, dir); fetchErr != nil {
			return fmt.Errorf("fetching delegate: %w", fetchErr)
		}
	}

	if err := harness.UpdateDelegate(dir, url, opts); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(stdout, "Updated delegate %q\n", url)
	return nil
}

// checkDelegateURLScheme refuses a delegate URL whose scheme is not https://
// or ssh://, before anything is fetched or stored. http:// and git:// are
// unauthenticated, unencrypted transports for code that runs with the parent's
// tools, and NormalizeGitURL would mangle them into an unusable git@http::
// form (ynh #1175). file:// and local paths are refused separately, with their
// own message. A scheme-less value (git@host:path, host/owner/repo shorthand)
// is left to the existing checks.
func checkDelegateURLScheme(url string) error {
	i := strings.Index(url, "://")
	if i < 0 {
		return nil
	}
	switch scheme := strings.ToLower(url[:i]); scheme {
	case "https", "ssh", "file":
		return nil
	default:
		return fmt.Errorf("delegate %q uses %s://, which is not accepted: use https://, an SSH form (git@host:owner/repo.git or ssh://host/owner/repo.git) or the host/owner/repo shorthand", url, scheme)
	}
}

// validateDelegateTarget verifies the resolved basePath points to exactly one
// harness. Returns an immediate-subdir name to record as the auto-resolved path
// when basePath is a repo containing a single harness in a subdir; returns ""
// when basePath itself is the harness root.
//
// givenPath is the user-supplied --path (may be empty). When non-empty,
// basePath already includes it, so we only check basePath itself and never
// auto-resolve.
func validateDelegateTarget(basePath, gitURL, givenPath string) (string, error) {
	if harness.IsHarnessDir(basePath) {
		return "", nil
	}
	if givenPath != "" {
		return "", fmt.Errorf("delegate target has no harness manifest at %s/%s", gitURL, givenPath)
	}
	entries, err := os.ReadDir(basePath)
	if err != nil {
		return "", fmt.Errorf("scanning delegate target: %w", err)
	}
	var found []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if harness.IsHarnessDir(filepath.Join(basePath, e.Name())) {
			found = append(found, e.Name())
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("delegate target has no harness manifest at %s", gitURL)
	case 1:
		return found[0], nil
	default:
		sort.Strings(found)
		return "", fmt.Errorf(
			"delegate target ambiguous — %s contains multiple harnesses (%s); specify one with --path <subdir>",
			gitURL, strings.Join(found, ", "))
	}
}
