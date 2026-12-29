package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// Per-command help for ynd.
//
// `ynh` gained this in #260; `ynd` did not, so 11 of its 13 commands answered
// `--help` with the entire global usage page. `migrate` had real help and
// `create` printed a usage line as an error. A reader looking for one
// command's flags had to read the whole page and hope (#321).
//
// Unlike ynh, this was never a data-loss bug: every ynd command that writes or
// deletes returns errHelp from its argument parser, before any path is
// resolved. The interception still happens once, in main, before dispatch, for
// the reason #260 gives: doing it per command leaves thirteen opportunities to
// forget, and the next command added starts life with the gap.

// commandHelp is the per-command help text, keyed by the canonical command
// name. Aliases resolve through canonicalCommand first.
//
// Every command in main's dispatch switch must have an entry, asserted by
// TestEveryDispatchedCommandHasHelp.
var commandHelp = map[string]string{
	"conformance": `ynd conformance [<spec>...] [flags]

Run the test vectors of ynh's specifications against an implementation, and
report every tagged statement: pass, fail, open, untested, untestable or
elsewhere.

Specs: harness-manifest, structured-output, marketplace, telemetry
(default: all four).

Flags:
  --id <spec>/<ID>           Run one vector
  --implementation <file>    What each role runs (default: ynh)
  --vectors <dir>            Read vectors from a folder, not the built-in ones
  --format <text|json>       Output format (default: text)

Exit 0 when no statement fails, 1 when one does, 2 when it could not run.`,

	"create": `ynd create <type> <name> [flags]

Scaffold a new artifact.

Types:
  skill <name>       skills/<name>/SKILL.md
  agent <name>       agents/<name>.md with frontmatter
  harness <name>     a full harness directory structure
  rule <name>        rules/<name>.md
  command <name>     commands/<name>.md

Flags:
  --description <text>   Set the artifact's description
  -v, --vendor <vendor>  Target vendor layout (falls back to $YNH_VENDOR)

Scaffolded skills carry only name and description, which is deliberate:
the other spec fields cause Claude Code's plugin loader to demote a skill.`,

	"lint": `ynd lint [path...]

Lint markdown, shell blocks and config files.

Every positional is a root, not just the first. Reports trailing whitespace,
blank runs, missing final newlines, frontmatter problems, shell syntax, and
manifest structure.

Flags:
  --harness <source>     Harness to resolve against (falls back to $YNH_HARNESS)`,

	"validate": `ynd validate [path]

Validate harness structure and artifacts.

Checks required files, frontmatter fields, directory layout, and JSON Schema
conformance: plugin.json against plugin.schema.json, and any
.agents/harness/marketplace.json against marketplace.schema.json.

Given a marketplace.json file directly, validate tells the three files of that
name apart before it lints one: a registry index (in .agents/harness/, checked
against marketplace.schema.json), a vendor index (in .claude-plugin/,
.cursor-plugin/, .github/plugin/ or .agents/plugins/, checked for a name and
plugins that each have a name and a source; under .github/plugin/ a git-subdir,
npm, archive or command source is refused) and an old build config (anywhere
else, listing "harnesses"), which is refused: run ynd migrate. A file that is
none of the three is refused too.

A directory whose root plugin.json declares the Agent Plugins schema
(https://agent-plugins.org) is checked against that specification instead:
manifest, skills/ discovery and mcp.json, with the spec's own failure
boundaries.

Flags:
  --harness <source>     Harness to resolve against (falls back to $YNH_HARNESS)`,

	"fmt": `ynd fmt [path...]

Format markdown files in place.

Normalises whitespace and trailing newlines. Run it before committing
artifacts; lint reports what fmt fixes.

Flags:
  --harness <source>     Harness to resolve against (falls back to $YNH_HARNESS)`,

	"compress": `ynd compress [path] [flags]

Compress prompts using LLM-powered SudoLang techniques.

Writes a backup to ~/.ynd/backups before changing anything, mirroring the
absolute path. Override the location with $YND_BACKUP_DIR.

Flags:
  -y, --yes              Skip the confirmation prompt (also $YNH_YES, or CI)
  -v, --vendor <vendor>  Target vendor (falls back to $YNH_VENDOR)
  --pick                 Choose which files to compress
  --list-backups         Show backups for the given path
  --restore              Restore a file from its backup`,

	"inspect": `ynd inspect [flags]

Interactive codebase walkthrough that generates or updates skills and agents.

Writes to .<vendor>/ by default.

Flags:
  -o, --output-dir <dir> Write here instead of .<vendor>/
  -v, --vendor <vendor>  Target vendor (falls back to $YNH_VENDOR)
  -y, --yes              Skip confirmation prompts (also $YNH_YES, or CI)`,

	"export": `ynd export <source> [flags]

Export a harness as vendor-native plugin directories.

Flags:
  -o, --output <dir>     Destination directory
  -v, --vendor <vendor>  Target vendor (falls back to $YNH_VENDOR)
  --profile <name>       Apply a named profile (falls back to $YNH_PROFILE)
  --focus <name>         Apply a named focus
  --merged               Write one merged tree rather than per-vendor trees
  --format <name>        vendor (default): the vendor's own plugin layout;
                         agent-plugin: one portable Agent Plugins package
                         (https://agent-plugins.org). With agent-plugin, -v
                         selects which clients' namespaces and compatibility
                         files are added to the portable core
  --path <subdir>        Export only this subdirectory of the source
  --harness <source>     Harness to resolve against (falls back to $YNH_HARNESS)
  --clean                Remove the output directory first
  -y, --yes              Skip the confirmation prompt (also $YNH_YES, or CI)

--clean refuses outright to delete the filesystem root, $HOME, the current
directory, any ancestor of it, or a git working copy. That refusal ignores
-y: skipping a question is not a licence to delete a home directory.`,

	"compose": `ynd compose <source> [flags]

Show the resolved composition before vendor assembly.

Reports what the harness resolves to once includes, delegates and profiles
are applied, with each artifact attributed to its source.

Flags:
  --format <text|json>   Output format (default json, so errors are the JSON
                         envelope unless --format text is given)
  --profile <name>       Apply a named profile (falls back to $YNH_PROFILE)
  --harness <source>     Harness to resolve against (falls back to $YNH_HARNESS)`,

	"preview": `ynd preview <source> [flags]

Show assembled vendor output without installing it.

This is what the vendor actually receives. Use it to confirm a change reaches
the vendor in the shape you expect.

Flags:
  -o, --output <dir>     Write the preview here instead of a temp directory
  -v, --vendor <vendor>  Target vendor (falls back to $YNH_VENDOR)
  --profile <name>       Apply a named profile (falls back to $YNH_PROFILE)
  --focus <name>         Apply a named focus
  --harness <source>     Harness to resolve against (falls back to $YNH_HARNESS)`,

	"diff": `ynd diff <source> [vendor...] [flags]

Compare assembled output across vendors.

With no vendors named, compares every vendor the harness supports. Naming two
compares just those.

Flags:
  -v, --vendor <vendor>  Target vendor (falls back to $YNH_VENDOR)
  --profile <name>       Apply a named profile (falls back to $YNH_PROFILE)
  --focus <name>         Apply a named focus
  --harness <source>     Harness to resolve against (falls back to $YNH_HARNESS)`,

	"marketplace": `ynd marketplace build [<registry-index>] [flags]

Write vendor marketplace indexes from the registry index. With no argument,
ynd reads .agents/harness/marketplace.json in the current directory; a path to
a registry index works too. It writes each vendor's index in place at the
repository root (.claude-plugin/, .cursor-plugin/, .github/plugin/,
.agents/plugins/), from its plugins (its harnesses stay in the index for ynh
search and ynh install and reach no vendor index; an index with no plugins is
refused, so a hand-kept vendor index is never overwritten). It builds no
content: each entry's source is written in the form that vendor takes. A
plugin may share a harness's name, and its "excludeVendors" list leaves it out
of those vendors' indexes. A source a vendor cannot carry (Codex: anything not
local) is refused, naming the entry and the vendor, and nothing is written;
pass -v for the vendors that can.

A build config (a marketplace.json that lists "harnesses" with typed entries),
given or found at the repository root (also beside a registry index), is
refused and nothing is built: run ynd migrate to fold it into the registry
index.

Flags:
  -o, --output <dir>     The root the indexes are written under (default: the
                         repository root beside the index)
  -v, --vendor <vendor>  Target vendor (falls back to $YNH_VENDOR)
  --clean                No longer supported: it belonged to the build config
  --format <name>        No longer supported: it belonged to the build config
  -y, --yes              Accepted and ignored: nothing asks a question`,

	"migrate": `ynd migrate [--dry-run] [-y] <path>

Move a harness to the current manifest layout in place.

Renames the old .ynh-plugin/ directory to .agents/harness/. A tree
where both exist, or where .ynh-plugin is or holds a symlink, is listed as
left alone and nothing in it is moved or merged.

Converts .harness.json to .agents/harness/plugin.json: extracts install-time
provenance into .agents/harness/installed.json, writes plugin.json without
that field, and removes .harness.json. Converts a registry.json ynh wrote to
.agents/harness/marketplace.json. This is the only command that converts
either: every other command refuses a tree that still uses them.

Folds a marketplace.json build config at the root (typed entries, listing
"harnesses") into the registry index, creating the index when there is none,
and removes the build config. A name listed in both with a different source
refuses, and so does a harness outside the index's metadata.harnessRoot; either
way nothing is changed. A legacy registry.json at the same root is converted
first and keeps its entries. The registry index's harnesses reach no vendor
index (ynd marketplace build writes its plugins only), so a build config that
published harnesses there no longer does once migrated.

Safe to run more than once: it does nothing once the new layout exists.

Given a directory, migrates every harness beneath it.

Options:
  -n, --dry-run  List what would be migrated and change nothing.
  -y, --yes      Skip the confirmation. Also honoured via YNH_YES or CI.

This command deletes .harness.json, so it lists what it will touch and asks
first. The prompt refuses on EOF, so a piped or scripted run without -y
declines and exits non-zero rather than migrating unattended.`,

	"validate-output": `ynd validate-output --schema <name|path> [< file.json]

Validate JSON on stdin against a CLI schema by name, or any JSON Schema by path.

A name reads the schemas ynh embeds, so it checks a response against the
contract the binary actually carries rather than a copy on disk.

  ynh ls --format json | ynd validate-output --schema list

A path validates against your own schema, which is what makes this usable as a
sensor over your project's published contracts:

  myapp config --json | ynd validate-output --schema ./schema/config.json
  yq -o=json '.' config.yaml | ynd validate-output --schema ./schema/config.json

YAML is converted before it arrives, deliberately: ynh does not pick a YAML
dialect for you.

Names win over paths, so adding a published schema can never change what an
existing invocation validates against.

Flags:
  --schema <name|path>   Published name (see: ynh schema --all) or a file`,

	"version": `ynd version [flags]

Print the ynd version.

Flags:
  --format <text|json>   Output format (default text)

Use --format json for the machine-readable form; it is the canonical
wire-contract probe for consumers that gate on capabilities.`,

	"help": `ynd help

Show the global usage page.

For one command's detail, run 'ynd <command> --help'.`,
}

// canonicalCommand maps an alias to the name commandHelp is keyed by.
func canonicalCommand(name string) string {
	switch name {
	case "--version", "-v":
		return "version"
	case "--help", "-h":
		return "help"
	}
	return name
}

// wantsHelp reports whether args ask for help.
//
// It stops at `--`: everything after that belongs to the thing being invoked,
// so `ynd fmt -- --help` formats a file called --help rather than printing a
// help page.
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "--help" || a == "-h" {
			return true
		}
	}
	return false
}

// printCommandHelp writes one command's help. It reports whether the command
// was known, so main can fall back to the full usage page rather than printing
// nothing for a typo.
func printCommandHelp(w io.Writer, name string) bool {
	text, ok := commandHelp[canonicalCommand(name)]
	if !ok {
		return false
	}
	if _, err := fmt.Fprintln(w, text); err != nil {
		return false
	}
	return true
}

// helpTopics returns the commands with help, sorted. Used by tests.
func helpTopics() []string {
	topics := make([]string, 0, len(commandHelp))
	for k := range commandHelp {
		topics = append(topics, k)
	}
	sort.Strings(topics)
	return topics
}

// firstLine returns a help text's first line, which must name its command.
func firstLine(text string) string {
	if i := strings.Index(text, "\n"); i >= 0 {
		return text[:i]
	}
	return text
}
