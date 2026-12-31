package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/eyelock/ynh/internal/vendor"
)

// Per-command help.
//
// Before this existed, `--help` was unimplemented on all 31 commands. On 27 it
// was an error; on four the flag was ignored and **the command ran** — so
// `ynh prune --help` deleted run directories and `ynh run <name> --help`
// started a vendor session. A documentation lookup that performs an action is
// a defect of a different order from a missing help page, and it is the reason
// this is handled centrally rather than command by command.
//
// The interception happens once, in main, before dispatch. Adding it to each
// command would leave 31 opportunities to forget, and the next command added
// would start life with the same bug. Here, reaching a command's action with
// --help present is not something an author can get wrong, because control
// never arrives.

// commandHelp is the per-command help text, keyed by the canonical command
// name. Aliases resolve through canonicalCommand first.
//
// Every command in main's dispatch switch must have an entry — asserted by
// TestEveryDispatchedCommandHasHelp, which is what stops this drifting the way
// printUsage did when `migrate` and `quarantine` were added without it.
var commandHelp = map[string]string{
	"mcp-exec": `ynh mcp-exec --env-file <path> -- <command> [args...]

Internal. Start an MCP server with its secrets filled in from an env file.

ynh writes server definitions that call this; it is not meant to be typed. It
reads the env file, replaces ${VAR} in the command's arguments and in its own
environment values with the file's variables only (an unknown reference is an
error), then becomes the command, so stdin and stdout are the server's.`,

	"permission-check": `ynh permission-check --expect <mode> --event <user_prompt|pre_tool>

Internal. The hook of the opened-mode check: ynh run adds it (as UserPromptSubmit
and PreToolUse hooks) to a one-shot Claude Code session, and it stops the
session when Claude opens in a different permission mode than the level ynh
resolved (the same message as ynh agent run).`,

	"delegate-run": `ynh delegate-run <start|status|cancel|supervise> ...

Internal. Run a delegates_to delegate as its own detached ynh session, and keep
its delegation record under $YNH_HOME/delegations.

  start --parent <id> --entry <n> --task <text> [--model <m>] [--folder <dir>]
      Resolve entry n of the parent's delegates_to to its installed, trusted
      harness and start it, then print its handle and record path as JSON.
  status --record <path>   Print the record.
  cancel --record <path>   Stop the delegate's process group and record it
                           cancelled.
  supervise <record-path>  What a started session runs as; never typed.

The delegate server calls this; it is not meant to be typed.`,

	"delegate-mcp": `ynh delegate-mcp --parent <id> --folder <dir> [--max-wait <seconds>]

Internal. The MCP server a vendor starts over stdio for a parent with A2A
delegates: one delegate_to_<name> tool per delegate, and delegate_list,
delegate_status, delegate_result, delegate_cancel and delegate_reply. It reaches
each delegate through the endpoint named in its environment (YNH_DELEGATES,
YNH_DELEGATE_<NAME>_CARD and _AUTH).

  --parent <id>        The parent's id; only its delegations are visible.
  --folder <dir>       The parent's working folder.
  --max-wait <seconds> The longest a call may be held (30, or YNH_DELEGATE_MAX_WAIT).

ynh run writes the entry that calls this; it is not meant to be typed.`,

	"parent-mcp": `ynh parent-mcp --record <path> [--max-wait <seconds>]

Internal. The MCP server a vendor starts over stdio for a delegate session: one
tool, ask_parent, which puts a question to the parent that started the delegate
and waits for the answer, or, with needs_human, records it for a person and
returns at once (docs/delegate-sessions.md, "Questions from a delegate"). The
question goes on the delegation record at --record.

  --record <path>      The delegation record of this session.
  --max-wait <seconds> The longest one call may be held (45, or YNH_PARENT_ASK_MAX_WAIT).

ynh run writes the entry that calls this, for a delegate's session; it is not
meant to be typed.`,

	"inbox-hook": `ynh inbox-hook --harness <run name> --vendor <vendor> --event <before_prompt|on_stop|deliver>

Internal. The hook ynh adds to an interactive session that can take delegated
tasks: it prints a line telling the model a task is waiting in the harness's
inbox, in the form the vendor passes to the model, and nothing otherwise.

On OpenCode the generated plugin runs --event deliver while the session is open
and adds what it prints to the session; the before_prompt and on_stop hooks only
record when a turn starts and ends.`,

	"stop-hook": `ynh stop-hook --vendor <vendor> --event <after_tool|before_prompt>

Internal. The hook ynh adds to a delegate's session: it prints the stop message
when the parent has asked the delegate to stop (in the form the vendor passes to
the model), and nothing otherwise.`,

	"inbox-mcp": `ynh inbox-mcp --harness <run name> [--session <session id>]

Internal. The MCP server a vendor starts over stdio for an interactive session:
inbox_list, inbox_take, inbox_ask, inbox_done and inbox_decline, for a task
another session delegated to this harness and that this session takes
(docs/delegate-sessions.md, "Delegating to a live session").

  --harness <run name>  The harness's run name: the key of its mailbox.
  --session <id>        This session's id (its presence record); YNH_SESSION_ID when not given.

ynh run writes the entry that calls this, for an interactive session; it is not
meant to be typed.`,

	"mcp-headers": `ynh mcp-headers --env-file <path> -- "Name: value" ...

Internal. Print the headers of a remote MCP server as a JSON object, with
${VAR} in each value replaced from an env file. It is the headersHelper ynh
writes for a delegate's remote server, so a token is never on a command line.`,

	"init": `ynh init

Show the resolved ynh home path and setup instructions.

Creates ~/.ynh and its subdirectories if they do not exist.`,

	"install": `ynh install <source> [flags]

Install a harness from a Git URL, a registry id, or a local path.

A Git URL is https://host/owner/repo, git@host:owner/repo.git, ssh://host/owner/repo
or the host/owner/repo shorthand. http://, git:// and any other scheme are refused.

Flags:
  --path <subdir>    Install from a subdirectory of the repository
  --ref <ref>        Pin to a tag, branch or commit
  --trust            Accept what the harness executes as part of the install; only
                     at a full 40-character commit SHA, with every remote include
                     that brings commands and every native delegate from another
                     repository pinned to one too. Recorded as
                     'install --trust'. Without it, the harness runs only after
                     'ynh trust accept'
  --allow-shadow     Install even when the harness's name matches a command on PATH
                     (its launcher would replace that command; refused by default)

Examples:
  ynh install github.com/myorg/david
  ynh install ./my-local-harness
  ynh install github.com/org/monorepo --path harnesses/david
  ynh install github.com/org/repo --ref v1.2.0
  ynh install david@my-registry`,

	"uninstall": `ynh uninstall <name>...

Remove one or more installed harnesses and their launchers.

Every name is checked before anything is removed: if any name is not
installed, nothing is uninstalled and the command exits non-zero.

The source tree is left in place; only ynh's record and launcher are removed.

Examples:
  ynh uninstall local/david
  ynh uninstall local/david github.com/org/repo/planner`,

	"update": `ynh update <name> [--trust]

Refresh the cached Git repositories a harness resolves from.

An update can move what the harness executes, which leaves an accepted harness
refused until it is accepted again. --trust accepts it again in one step, only
when the harness and every include that brings commands are pinned to a full
commit SHA, and records the acceptance as 'update --trust'.`,

	"run": `ynh run [<harness-id|path>] [flags] [prompt]

Launch a harness session with the vendor CLI.

The harness is an installed id (local/<name>, github.com/<org>/<repo>/<name>),
a local harness directory (./<path>, ../<path>, /abs/path, ~/<path>), the
manifest named by --harness-file, or, with none of these, the harness in the
current directory. A directory is run in place without installing it. A tree
whose only manifest is a legacy .harness.json is refused with the
'ynd migrate' fix.

Flags:
  -v, --vendor <vendor>    Override vendor (` + strings.Join(vendor.Available(), ", ") + `), or
                           "<backend>/<vendor>[/<model>]" to redirect at a local
                           model backend (see: ynh backend)
  --focus <name>           Load a named focus (sets prompt and profile; implies
                           non-interactive)
  --profile <name>         Apply a named profile overlay
  --interactive            Stay in session after a focus or prompt
  --isolated-mcp           Run with only the harness's MCP servers (a harness can
                           declare mcp_isolation; this flag can only turn it on)
  --instructions "<text>"  Inject per-invocation context after harness instructions
  --harness-file <path>    Load a harness from one manifest file, of any name
                           except a legacy .harness.json
  --trust                  For a run from a folder only: accept the commands it
                           brings from other repositories, if each source is
                           pinned to a full commit SHA. An installed harness
                           refuses it (accept it with 'ynh trust accept' or
                           'ynh install --trust')
  --session-name <name>    Claude: bind --resume to this name's session (a fresh
                           launch starts a new one). Other vendors: a label
  --resume                 Continue the previous session in this directory
  --resume=<id>            Continue one specific session by id
                           A trailing prompt is sent to the resumed session,
                           a --focus prompt is not; some vendors refuse it
  --memory small|medium|large
                           How much memory the session should load: set as
                           AGENT_MEMORY_SIZE for its hooks. Without it the
                           --context level applies, then default_memory,
                           then default_context; with none, the caller's
                           AGENT_MEMORY_SIZE is left as it is
  --context small|medium|large
                           Where the session compacts: 300k, 500k or 700k
                           tokens. Without it the harness's default_context
                           applies; unset, ynh passes nothing. Copilot CLI,
                           Cursor, and OpenCode with no --model refuse it;
                           any other value goes to the vendor
  --on-live refuse|allow   When a session of the harness is already live (ynh ps):
                           refuse stops this run, allow starts it quietly. Without
                           it the harness's on_live applies; unset, ynh warns
                           and starts it
  --no-workspace           Grant none of the harness's requested workspace folders
                           for this run (see docs/workspace.md)
  --auto-approve none|edits|all
                           Narrow the permission level of a one-shot run; on an
                           interactive session, cap the delegates it starts. May
                           only narrow (see docs/permission-levels.md)
  --label key:value        A label for the run (repeatable; key: removes one).
                           Merged over config.json, the harness manifest and
                           YNH_LABELS; see docs/telemetry.md
  --telemetry-relay        Start ynr relay for the session and send the vendor's
                           own telemetry to the spool (claude, copilot,
                           codex, opencode). Also
                           YNH_TELEMETRY_RELAY, or "telemetry_relay": true in
                           config.json
  --telemetry-relay-endpoint <url>
                           Send the vendor's own telemetry to a standing relay
                           at this loopback http endpoint and start none. Also
                           YNH_TELEMETRY_RELAY_ENDPOINT, or
                           "telemetry_relay_endpoint" in config.json
  --install                Install symlinks for the vendor in this project
  --clean                  Remove symlinks for the vendor in this project

All other flags are passed through to the vendor CLI, in order. ynh does not
know which vendor flags take a value: a bare word right after a passed-through
flag is that flag's value ("--model haiku"), except the last bare word, which
is the prompt. Write the value with "=" ("--model=haiku"), or put the prompt
after --, when that would read your words the wrong way. Before --, a word
right after a flag is always its value. After --, the first word is the
prompt unless it starts with "-"; a word starting with "-" there is a vendor
flag, never the prompt. Every later word is forwarded to the vendor, so
'say ok' -- -m gpt-5 prompts "say ok" and forwards -m gpt-5. A prompt that
itself starts with "-" cannot be given this way. The safest form for a value
is "--model=gpt-5".

Only --model is read by ynh: its value may be a model tier word (fast,
balanced or deep), which ynh swaps for the vendor's model of that tier, or
refuses with a reason when the vendor has none. Any other value, and any other
flag that names a model (such as -m for Codex), is passed unchanged.

Examples:
  ynh run local/david
  ynh run local/david "review this PR"
  ynh run local/david --model haiku -- "say ok"    # claude -p "say ok" --model haiku
  ynh run local/david --model=fast -- "say ok"     # claude -p "say ok" --model=haiku
  ynh run local/david --focus code-review
  ynh run local/david -v codex -- "refactor auth"
  ynh run ./my-harness -v claude`,

	"ls": `ynh ls [flags]

List installed harnesses.

Flags:
  --format text|json   Output format (default text)
  --check-updates      Check each harness's source for newer content
  --label key:value    Only harnesses whose own manifest labels include this
                       (repeatable; every one must match)
  --source repo        Only harnesses installed from this repository
                       (repeatable; any one may match)
  --includes repo      Only harnesses that include or delegate to this
                       repository (repeatable; any one may match)
  --columns a,b,...    Columns to show: id, kind, vendor, source, artifacts,
                       includes, delegates, labels (text only)

A repo is owner/repo, host/owner/repo or a URL (all the same repository), a
subpath narrows it, and a local path matches by prefix. Different filters must
all match.

On a terminal, a row wider than the terminal is cut to fit: INCLUDES and
DELEGATES TO first (ending "… (+N)"), then SOURCE, then LABELS. Piped output is
never cut. An empty INCLUDES or DELEGATES TO shows "-".`,

	"info": `ynh info <harness-id|path> [flags]

Takes an installed harness id, or a path to a harness folder ("." for the
current one), as ynh run, ynh check and ynh delegate add do.

Show a harness's resolved configuration: vendor, includes, delegates, hooks,
MCP servers, profiles, focuses and sensors.

Hooks and MCP servers are what a run carries, included harnesses' with
their source; an included harness's hooks run only where its include says
"hooks": true, and the rest are listed as not active. With no --profile or
--focus they are those of a run with no profile; a selection shows what a
run with it carries. Profiles and focuses are still listed as declared. A
bare run's launch_focus is not applied: pass it as --focus to see what a
bare run wakes with.

Flags:
  --format text|json   Output format (default text)
  --profile <name>     Apply a profile, as ynh run does. Repeatable: at most one
                       unqualified (the harness's own) and one namespace:name
                       per included harness
  --focus <name>       Apply a focus's profile; namespace:name selects an
                       included harness's focus. Not with --profile
  --check-updates      With --format json, check the source for newer content`,

	"installed": `ynh installed <name> [flags]

Show recorded install provenance for a harness — where it came from, at what
ref, and when.

Flags:
  --format text|json   Output format (default text)`,

	"schema": `ynh schema <name> [flags]
ynh schema --all --format json

Print an embedded JSON schema for a CLI command's response shape.

Flags:
  --all                Print every embedded schema as one manifest
  --format text|json   Output format`,

	"vendors": `ynh vendors [flags]

List supported vendor adapters and whether each vendor's CLI is on PATH.

Flags:
  --format text|json   Output format (default text)`,

	"sources": `ynh sources <add|list|remove> [args]

Manage local harness source directories.

  ynh sources add <path>      Add a local source directory
  ynh sources list            Show configured sources (supports --format json)
  ynh sources remove <name>   Remove a source

Run 'ynh sources <subcommand> --help' for a subcommand's arguments and flags.`,

	"telemetry": `ynh telemetry registry [flags]

Print ynh's telemetry registry: the names it emits in OpenTelemetry under the
ynh. prefix (attributes, spans and events), the OpenTelemetry names it uses
beside them, and the semantic-conventions version it follows. The registry is
an OpenTelemetry Weaver registry embedded in the binary; its tool name and
version are what service.name and service.version say on every record.
The JSON shape is the one every tool of the family prints, which ynr reads.

Flags:
  --format text|json   Output format (default text)`,

	"paths": `ynh paths [flags]

Show the resolved path roots ynh uses: home, cache, run and bin.

Flags:
  --format text|json   Output format (default text)`,

	"status": `ynh status [flags]

Show symlink installations across projects.

Flags:
  --format text|json   Output format (default text)`,

	"ps": `ynh ps [flags] [<session>]

List the sessions ynh has launched that are live or orphaned (a delegate whose
owner session is gone), and the delegates their A2A endpoints answer for: a
delegate known only from its endpoint (source endpoint) is idle, or live while
a task of it runs, and a delegate whose endpoint stopped answering is
unreachable. Each row has the harness, vendor, launch mode
(interactive, one-shot, delegate), wrapper and vendor pid, start time and
address. A session whose process is gone, or whose pid now belongs to another
process, is dead and is not listed without --all.

With <session> (its id or address, as ynh ps shows it) only that session is
listed, whatever its status; an unknown session is an error. --owner <session>
lists only the sessions that session started (its delegates), including
delegates known only from an A2A endpoint (source endpoint), which have no
record and which ynh stop --owner does not stop; none is an empty list, not
an error.

Flags:
  --all                Include ended and dead sessions (history)
  --owner <session>    Only the sessions <session> started (its delegates)
  --format text|json   Output format (default text)
  --json               Same as --format json`,

	"logs": `ynh logs <address> [--follow]

Print the output of a running delegate session: what its vendor wrote to
standard output and error since it started. <address> is the session's address
(ynh:<id>) or id, as ynh ps shows it.

With --follow the command keeps printing as the session writes, and ends when
the session does. A session that has finished, one that is not a delegate, or an
address ynh does not know is refused with a Fix line.

Flags:
  --follow, -f         Keep printing new output until the session ends`,

	"stop": `ynh stop [--grace <seconds>] <session> | ynh stop [--grace <seconds>] --owner <session>

Stop a live session in two steps. A delegate's session is told to finish its
current step, record where it got to and hand back; it is killed only if it has
not ended within the grace period (5 minutes, or YNH_STOP_GRACE), and the line
printed says which: "finished on request" or "killed after the grace period".
A session with no delegation record has no channel for a message: its vendor
process is asked to terminate and killed if it has not gone within a few
seconds. A session is named by its id or its address (ynh:<id>), as ynh ps
shows it. --owner stops every live session that session started (its delegates).

Flags:
  --grace <seconds>    How long a delegate has to finish before it is killed
  --owner <session>    Stop every live session owned by that session`,

	"reap": `ynh reap [flags]

Stop the orphaned sessions: delegates whose owner session is gone, which ynh ps
lists as orphaned.

Flags:
  --history   Also delete the records of ended and dead sessions
  --dry-run   Say what would be done and do nothing`,

	"search": `ynh search <term> [flags]

Search configured registries and sources for a harness.

Flags:
  --format text|json   Output format (default text)`,

	"registry": `ynh registry <add|list|remove|update> [args]

Manage harness registries.

  ynh registry add <url>      Add a registry
  ynh registry list           Show configured registries (supports --format json)
  ynh registry remove <url>   Remove a registry
  ynh registry update         Refresh all cached registries

Run 'ynh registry <subcommand> --help' for a subcommand's arguments and flags.`,

	"backend": `ynh backend <add|list|remove> [args]

Manage local model backends that a vendor CLI can be redirected at.

  ynh backend add <name> <vendor> --base-url <url> [--auth-token <token>] [--type <type>]
  ynh backend list                      Show configured backends (supports --format json)
  ynh backend remove <name> [<vendor>]  Remove a backend, or one vendor's connection within it

Run 'ynh backend <subcommand> --help' for a subcommand's arguments and flags.`,

	"delegate": `ynh delegate <add|remove|update> <harness> <url> [flags]

Manage a harness's Git delegates. <harness> is an installed harness id, or a
path to a harness folder ("." for the current one), the same forms ynh info
takes.

  ynh delegate add <harness> <url>      Add a delegate
  ynh delegate remove <harness> <url>   Remove a delegate
  ynh delegate update <harness> <url>   Change a delegate's path or ref

Run 'ynh delegate <subcommand> --help' for a subcommand's arguments and flags.`,

	"fork": `ynh fork <name> [flags]

Fork an installed harness into a local directory you can edit.

Flags:
  --to <path>          Destination directory
  --format text|json   Output format (default text)`,

	"include": `ynh include <add|remove|update> <harness> <url> [flags]

Manage a harness's Git includes.

  ynh include add <harness> <url|path> Add an include (Git URL or local path)
  ynh include remove <harness> <url>   Remove an include
  ynh include update <harness> <url>   Change an include's path, picks or ref

add and update take --trust, which accepts the harness again after the change in
one step, only when everything that runs is pinned to a full commit SHA, and
records it as 'include --trust'.

Run 'ynh include <subcommand> --help' for a subcommand's arguments and flags.`,

	"focus": `ynh focus <ls|add|remove|update> [args]

Inspect and edit a harness's named focuses.

  ynh focus ls <harness> [--format text|json]              List declared focuses
  ynh focus add <harness> <name> <prompt> [--profile <name>]
  ynh focus remove <harness> <name>
  ynh focus update <harness> <name> [--prompt <text>] [--profile <name>] [--clear-profile]

Run 'ynh focus <subcommand> --help' for a subcommand's arguments and flags.`,

	"profile": `ynh profile <ls|add|remove|hook|mcp|include> [args]

Inspect and edit a harness's named profiles.

  ynh profile ls <harness> [--format text|json]             List declared profiles
  ynh profile add <harness> <name>
  ynh profile remove <harness> <name>
  ynh profile hook <add|remove> <harness> <profile> ...
  ynh profile mcp <add|remove|update> <harness> <profile> <name> [flags]
  ynh profile include <add|remove|update> <harness> <profile> <url> [flags]

Run 'ynh profile <subcommand> --help', or 'ynh profile <hook|mcp|include> <subcommand> --help',
for a subcommand's arguments and flags.`,

	"hook": `ynh hook <add|remove|export> [args]

Manage a harness's top-level hooks.

  ynh hook add <harness> <event> <command> [--matcher <pattern>] [--timeout <seconds>]
  ynh hook remove <harness> <event> <index>
  ynh hook export <harness> --target <settings|local> [--dry-run]

Events: before_tool, after_tool, before_prompt, on_stop, on_session_start,
on_session_end.

  on_stop            fires at the end of EVERY turn, not once per session
  on_session_start   fires on start AND resume (on Claude Code also on /clear
                     and compaction), so the script must be idempotent
  on_session_end     best-effort, time-boxed, cannot block, may not fire at
                     all; use it for once-per-session work

Run 'ynh hook <subcommand> --help' for a subcommand's arguments and flags.`,

	"doctor": `ynh doctor [--format <text|json>]

Diagnose an ynh setup and report what is wrong.

Six checks, ordered by how often each bites:

  vendors      a harness defaults to a vendor whose CLI is not on PATH
  harnesses    something listed as installed will not load
  symlinks     a recorded installation whose links or project are gone
  launcher     the bin directory is not on PATH, so nothing is runnable
  quarantine   harnesses set aside by a failed migration
  hooks        Claude settings.json hook wiring

doctor is read-only. It never repairs, because a diagnostic that changes
things is one people hesitate to run. Every finding carries the command that
fixes it instead.

Exit status is 0 even when findings exist: a user running this because
something is already broken should not have the tool fail on them too. To
gate on the result, read summary.errors from --format json.`,

	"mcp": `ynh mcp <add|remove|update> <harness> <name> [flags]

Manage a harness's top-level MCP servers.

  ynh mcp add <harness> <name>      Declare a server
  ynh mcp remove <harness> <name>   Remove a server
  ynh mcp update <harness> <name>   Change a server's fields

Run 'ynh mcp <subcommand> --help' for a subcommand's arguments and flags.`,

	"sensors": `ynh sensors <ls|show|run> [args]

Inspect the sensors a harness declares.

  ynh sensors ls <harness-id|path>          List declared sensors (supports --format json)
  ynh sensors show <harness-id|path> <name> Resolve one sensor declaration
  ynh sensors run <harness-id|path> <name>  Run a sensor and emit a JSON result

A harness is an installed id or a path to a harness directory, as ynh check
takes it.`,

	"check": `ynh check <harness-id|path> [flags]

Run every declared sensor and gate on the result.

Takes an installed id ("local/demo") or a path to a harness directory
(".", "./my-harness", an absolute path). A path needs no prior install, which
matters while you are still authoring the harness.

Flags:
  --only a,b            Run only the named sensors
  --profile <name>      Apply the profile's sensor_overrides (flag only, not
                        YNH_PROFILE: a profile can soften the gate)
  --cwd <dir>           Run against a directory other than the current one
  --update-baseline     Accept current failures so only new ones gate
  --no-baseline         Ignore the baseline for this run
  --calibrate           Run each sensor against its reference fixture instead
                        (not with --profile, --sensor-overlay or baseline flags)
  --sensor-overlay <j>  Substitute sensor declarations from a JSON object
  --trust               For a folder: fetch each remote include and native
                        delegate missing from the cache (only at a full
                        40-character SHA) and accept what they bring; not for
                        an installed id
  --format text|json    Output format (default text)

Exit codes:
  0  every sensor behaved as declared
  1  a blocking sensor failed
  2  the gate could not run`,

	"trust": `ynh trust <ls|show|accept> [harness]

Show what a harness will execute, and record that you have read it.

A sensor's command is handed to /bin/sh -c with your whole environment. That is
the feature: a sensor runs the project's own tools. But a harness is installed
from a Git URL into ~/.ynh/harnesses/ and its sensors run against a tree
somewhere else, so the code that executes is nowhere near the directory you are
looking at.

Hooks and MCP servers execute too, through the vendor CLI with your
environment, and so do sensors the harness's includes contribute. All of them
are shown and covered by what you accept.

  ynh trust                      State of every installed harness
  ynh trust show <harness>       Every command it will run, with provenance
  ynh trust show <dir>           What a folder brings from other repositories
                                 that executes, with each one's state, to review
                                 before 'ynh trust accept <dir>'
  ynh trust show --image <ref>   An image's trust labels, read without starting
                                 it; --full runs the image's own ynh (no
                                 network, no mounts) to list what it executes
  ynh trust accept <harness>     Record that you have read them. A step for a
                                 person who has reviewed them: a remote include
                                 or native delegate entry with no full SHA ref
                                 is accepted at the commit it is at now, and that
                                 commit is recorded. A CI script installs with
                                 'ynh install --ref <sha> --trust'

Flags:
  --format text|json   Output format (default text)

States:

  unreviewed   Never accepted. Also the state of a harness installed before
               this command existed.
  accepted     The commands match what you accepted.
  changed      The commands differ from what you accepted.
  newer-scheme A newer ynh accepted it, and this one cannot compare the
               record: upgrade this ynh or fix PATH, do not accept again.

This blocks. 'ynh run', 'ynh agent run' (and --resume) and 'ynh check' refuse an
installed harness that is unreviewed, changed, newer-scheme or unavailable,
before any vendor starts: exit 1, with the error code untrusted under --format json. The refusal
of an unreviewed or changed harness lists what it executes and names 'ynh trust
show' and 'ynh trust accept'; a newer-scheme one does neither. A script the
digest cannot read in full blocks the run even once accepted. A run from a folder ('ynh run ./dir', 'ynh check ./dir') does not
check the folder's own commands, but refuses the commands it brings from other
repositories until you run 'ynh trust accept <dir>', or pass --trust to
'ynh run', 'ynh check' or 'ynh agent run --harness' to fetch and accept them in
the same step (each source pinned to a full SHA). Those are its remote
includes, under every profile, and what its native delegates bring, themselves
or through what they include. Review them first with 'ynh trust show <dir>'. A harness with nothing to review
(no-commands: no commands, folders, focuses or settings such as default_vendor) needs no acceptance to run interactively; a one-shot run, a
delegate session and 'ynh agent run' need it accepted, since acceptance covers
the level they open at. 'ynh trust accept' of an installed harness
whose ref floats (a branch or tag) records the exact commit that was installed,
and the harness reads as changed if it later moves; floating includes and native
delegate entries are accepted at the commit they are at now, and an install that
recorded no full commit SHA is refused (reinstall with --ref). 'ynh install --trust'
accepts in the same step, at full commit SHAs (the harness's own ref, its
remote includes' and its native delegates'). See docs/trust.md.

The record lives in $YNH_HOME/trust.json, deliberately outside the harness
directory: a harness carrying its own trust record would be authorising
itself.`,

	"baseline": `ynh baseline <harness-id|path> [flags]

Report what a harness's ratchet currently forgives.

Takes an installed id ("local/demo") or a path to a harness directory
(".", "./my-harness", an absolute path), as ynh check does. A path needs no
prior install.

Flags:
  --explain            Re-run the sensors to resolve fingerprints into findings
  --cwd <dir>          Read the baseline in another directory
  --format text|json   Output format (default text)`,

	"agent": `ynh agent run [flags]

Run an autonomous agent loop session.

Flags:
  --harness <id|path>         Harness to run under: an installed id or a
                              path to a harness directory (".", "./my-harness"),
                              as ynh check takes it
  --task <text|@file>         The task to work on
  --focus <name>              Load a named focus instead of a task
  --profile <name>            Apply a named profile overlay
  --vendor, -v <name>         Vendor: claude, codex, cursor or opencode. Default:
                              YNH_VENDOR, the harness's default_vendor, your
                              configured default_vendor, then claude.
                              --backend is the older spelling.
                              On --resume, the session's own backend is
                              used; naming a different one is refused.
  --model <name>              Model override: a backend model, or a model tier
                              word (fast, balanced, deep) resolved to the
                              backend's model, or refused with a reason when it
                              has none. Default: the harness's default_model
  --instructions <text>       Per-run context added to the worker's instructions
                              (claude, codex, opencode; not cursor).
  --effort low|medium|high    Reasoning effort, mapped to the backend's own
                              setting (claude, codex; refused on cursor and
                              opencode).
                              Default: the harness's default_effort, then its
                              agent.effort. Not restored on --resume.
  --worktree <path>          Run against a specific worktree
  --memory small|medium|large How much memory the worker should load: set as
                              AGENT_MEMORY_SIZE for it. Without it a named
                              context level applies, then default_memory,
                              then default_context; with none, ynh sets none.
  --context small|medium|large Where the worker compacts: 300k, 500k or 700k
                              tokens. Without it a --resume keeps the
                              session's level, else default_context applies;
                              unset, ynh passes nothing. Refused on cursor,
                              and on opencode with no known model.
  --max-turns <n>             Stop after n turns
  --max-wall <duration>       Stop after a wall-clock budget
  --max-tokens <n>            Stop after a token budget
  --max-plan-iterations <n>   Cap plan revision rounds
  --no-plan                   Skip the planning phase
  --interactive               Stay in session
  --sandbox none|srt          Wrap the worker in srt with ynh's network and
                              write allowlist (claude, codex, cursor; opencode
                              on Linux only, refused on macOS); none by default
  --trust                     For a run from a folder only (--harness <path>),
                              which is refused without it, includes or none,
                              on --resume too. Accepts the folder for this run,
                              and the commands it brings from other
                              repositories, if each source is pinned to a full
                              commit SHA. Refused for an installed harness
  --auto-approve none|edits|all
                              Narrow the worker's permission level for this
                              run. With --harness the default is the harness's
                              level (all unless it declares less); without it,
                              no level. A request may only narrow, and a narrower
                              project permission mode wins. Not restored on
                              --resume. See docs/permission-levels.md
  --convergence-sensor <name> Sensor that decides the run is done
  --sensor-overlay <json>     Substitute sensor declarations
  --emit-jsonl <path>         Write the trajectory as NDJSON
  --auto-commit               Commit the result (opt-in; off by default)
  --resume <dir>              Continue a run from its --emit-jsonl folder
  --telemetry-relay           Start ynr relay for the run and send the
                              vendor's own telemetry to the spool (claude,
                              codex, opencode). Also YNH_TELEMETRY_RELAY,
                              or "telemetry_relay": true in config.json
  --label key:value           A label for the run (repeatable; key: removes
                              one). Merged over config.json, the harness
                              manifest and YNH_LABELS; see docs/telemetry.md
  --format text|json          Output format (default text)`,

	"image": `ynh image <name> [flags]

Build a Docker image with a harness baked in.

Flags:
  --tag <tag>       The tag to give the built image
  --base <image>    The ynh base image to build on (default ghcr.io/eyelock/ynh:latest)
  --from <source>   Build from a Git URL or local path instead of an installed harness
  --path <subdir>   The harness's subdirectory within a --from source
  --ref <ref>       The commit, tag or branch of a remote --from source
  --entrypoint <run|agent>
                    What the image starts: "run" (default) or "agent"
  --dry-run         Print the Dockerfile and build nothing
  --format text|json
                    Output format (default text); json reports the built image and
                    cannot be used with --dry-run
  --trust           With --from, accept what the harness executes and bake the
                    acceptance (via: image). Needs --ref at a full 40-character
                    commit SHA for a remote source and its remote includes.
                    Without it, a --from harness with hooks, MCP servers,
                    sensors or workspace folders is refused at build time.`,

	"prune": `ynh prune

Clean orphaned symlink installations and stale run directories.

This deletes. Run "ynh status" first to see what is currently installed.`,

	"migrate": `ynh migrate [flags]

Migrate the ynh home directory to the current schema version.

Most commands migrate automatically on first use; this runs it explicitly.

Flags:
  --dry-run            Report what would change without changing it
  --skip-broken        Quarantine entries that fail to migrate and continue
  --format text|json   Output format (default text; --json is the older spelling)`,

	"quarantine": `ynh quarantine <list|restore|drop> [args]

Manage harnesses quarantined by a failed migration.

  ynh quarantine list             Show quarantined harnesses
  ynh quarantine restore <name>   Restore one from quarantine
  ynh quarantine drop <name>      Delete one permanently

Flags (list):
  --format text|json   Output format (default text; --json is the older spelling)`,

	"version": `ynh version [flags]

Print the ynh version.

Flags:
  --format text|json   Output format (default text)`,

	"help": `ynh help

Show the command list. For one command's detail, use "ynh <command> --help".`,
}

// commandAliases maps an alias to its canonical command name.
var commandAliases = map[string]string{
	"remove": "uninstall",
	"list":   "ls",
}

// canonicalCommand resolves an alias to the name commandHelp is keyed by.
func canonicalCommand(name string) string {
	if c, ok := commandAliases[name]; ok {
		return c
	}
	return name
}

// wantsHelp reports whether args request help for the command rather than
// asking it to do anything.
//
// Only args before a `--` count. `ynh run x -- --help` is a prompt that
// happens to read "--help", not a request for ynh's help — the separator is
// the user saying explicitly that what follows is not for ynh.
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
	// A write failure here is a closed stdout, not something the caller can
	// act on — but errcheck is strict and silently dropping it is the habit
	// this project does not want.
	if _, err := fmt.Fprintln(w, text); err != nil {
		return false
	}
	return true
}

// helpTopics lists the commands with help, for tests and diagnostics.
func helpTopics() []string {
	out := make([]string, 0, len(commandHelp))
	for k := range commandHelp {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// helpForUnknown formats the error for a command nobody recognises.
func helpForUnknown(name string) string {
	return fmt.Sprintf("unknown command: %s\n\nRun 'ynh help' for the command list, "+
		"or 'ynh <command> --help' for one command's detail.", strings.TrimSpace(name))
}
