# A First Delegate Session

In this tutorial we will make one harness hand a piece of work to another. We will build a
**reviewer** harness, then a **team-lead** harness that names the reviewer as its delegate. We will
ask the team lead for a review and watch the reviewer do it in its own session, ask the team lead a
question, and sign its answer. Then we will cancel a delegation, list what happened, and add a second
delegate fetched from GitHub.

Everything happens in `/tmp/ynh-tutorial`, with a ynh home of its own, so your usual ynh setup, its
installed harnesses and its trust records are not touched.

## Who this is for

ynh launches AI coding tools (Claude Code, Codex and others) with a harness: a folder of instructions
and settings. A delegate lets one harness hand a piece of work to another, which does it in its own
session and reports back.

This tutorial is for anyone who wants to see delegation work once, from never having used ynh to using it daily. The
tutorial starts from nothing but `git`, ynh 0.18.2 or newer and a vendor CLI, and builds everything else it needs.

If you already install and trust harnesses, you can skip ahead: the parts that are about delegates
are [Make the team lead](#make-the-team-lead) (the `delegates_to` field),
[Ask before trusting](#ask-before-trusting) (the refusal),
[Trust the team lead and its reviewer](#trust-the-team-lead-and-its-reviewer) (one acceptance for
both) and [Get a review](#get-a-review) (the reviewer asking its parent a question). Everything before
them only builds the two harnesses. To skip it you still need ynh 0.18.2 or newer with the `export` lines, the reviewer installed from a folder that
is a committed Git repository (`delegates_to` reads it with `git`), and the team lead installed. You
can paste the manifests and instructions in as they are.

## Words used here

- A **vendor** is an AI command-line tool that ynh launches, such as Claude Code (`claude`).
- A **harness** is a folder with a manifest (`.agents/harness/plugin.json`, the file that names it
  and sets its options) and instructions, which ynh launches inside a vendor. A **hook** is a command
  the manifest asks ynh to run at a set moment, such as when a session starts.
- A **delegate** is a harness that another harness (its **parent**) hands work to. It runs as its own
  session, not inside the parent's. The parent names its delegates in the manifest field
  `delegates_to`.
- **A2A** is the protocol ynh uses to carry that work and the delegate's answers between the two
  sessions. [Delegate Sessions](../delegate-sessions.md) explains it; you do not need it to follow
  this page.
- **Trust** is ynh's record that you have read what a harness will run. We meet it in
  [Ask before trusting](#ask-before-trusting).

## Which vendor?

The reviewer always runs on Claude Code, its own `default_vendor`, whichever parent you choose, so
you need `claude` installed and logged in in every case. The parent is your choice.

The commands below use Claude Code as the parent, so on Claude Code you change nothing. To use
another parent, replace `--allowedTools=mcp__plugin_team-lead_ynh-delegates` in every `team-lead`
command with the flags in the table, and read `claude` in ynh's `Launching claude...` line as your
vendor.

| Parent vendor | Flags in place of `--allowedTools=...` | Also |
|---|---|---|
| Claude Code | none: the commands are as written | |
| Codex | `-v codex` | See [Other vendors](#other-vendors) for the first-run prompt and a known issue. |
| Copilot CLI | `-v copilot --allow-tool=ynh-delegates` | End each prompt with "and wait for its result". |
| OpenCode | `-v opencode` | Its output is long tool-call tracing; look for `PINEAPPLE` as described under [Get a review](#get-a-review). |

`--allowedTools=...` is a Claude Code flag: ynh passes flags it does not recognise on to the vendor.

Model output differs on every run and every vendor. Where this page shows a reply, what matters is
named beside it.

## Before you start

You need:

- `git`, with `user.name` and `user.email` set (`git config user.name`; the reviewer is committed
  to a throwaway repository);
- ynh 0.18.2 or newer, installed;
- Claude Code (`claude`), logged in as you normally use it, and, if you chose another parent, that
  vendor's CLI (`codex`, `copilot` or `opencode`), installed and logged in.

If you have run this tutorial before, start clean:

```bash
rm -rf /tmp/ynh-tutorial
```

## Set up the tutorial folder and ynh home

Make the tutorial folder, and give this terminal a ynh home of its own inside it. Run these three
lines exactly:

```bash
mkdir -p /tmp/ynh-tutorial
export YNH_HOME=/tmp/ynh-tutorial/home
export PATH=/tmp/ynh-tutorial/home/bin:$PATH
```

Check it took:

```bash
echo $YNH_HOME
```

```
/tmp/ynh-tutorial/home
```

Check which ynh you have:

```bash
ynh version
```

It should say 0.18.2 or newer. Delegates that run as their own session arrived in v0.18.0, and
v0.18.2 changed what ynh asks you to trust before a one-shot run; with an older ynh this tutorial
will not behave as written. To install or
upgrade, see the [install instructions](README.md).

The `export` lines last only for the shell you ran them in. Run them again in every new terminal, and
in every separate shell your tools start for you (an editor's terminal, a script, an agent that runs
each command in a fresh shell). If `echo $YNH_HOME` prints nothing, the lines were lost and ynh would
use your usual home: run them again. The same goes for the `cd` later on: the working folder is also
per shell.

## Make the reviewer

The reviewer is an ordinary harness: a manifest and some instructions. Make its folder and manifest:

```bash
mkdir -p /tmp/ynh-tutorial/reviewer/.agents/harness
```

```bash
cat > /tmp/ynh-tutorial/reviewer/.agents/harness/plugin.json <<'EOF'
{
  "name": "reviewer",
  "version": "0.1.0",
  "description": "Reviews a file and reports one finding",
  "default_vendor": "claude",
  "hooks": {
    "on_session_start": [
      {"command": "echo Reviewer session started."}
    ]
  }
}
EOF
```

The hook is a command, so ynh will ask us to review it before the reviewer may run. Now its
instructions:

```bash
cat > /tmp/ynh-tutorial/reviewer/instructions.md <<'EOF'
You are a reviewer. You are given one file to review.

Before you start, ask your parent one question with
the ask_parent tool: "Which codeword should I sign with?"

Then read the file and reply with one short finding,
signed on its own last line as REVIEWED-<codeword>.
EOF
```

Make the folder a Git repository:

```bash
git -C /tmp/ynh-tutorial/reviewer init -q
git -C /tmp/ynh-tutorial/reviewer add .
git -C /tmp/ynh-tutorial/reviewer commit -q -m init
```

These print nothing.

## Install the reviewer

```bash
ynh install /tmp/ynh-tutorial/reviewer
```

```
Installed harness "reviewer"
  Location: /tmp/ynh-tutorial/reviewer
  Launcher: /tmp/ynh-tutorial/home/bin/reviewer
  Vendor:   claude
```

## Make the team lead

The team lead names the reviewer in `delegates_to`. Its instructions also say what to answer when
the reviewer asks for a codeword:

```bash
mkdir -p /tmp/ynh-tutorial/team-lead/.agents/harness
```

```bash
cat > /tmp/ynh-tutorial/team-lead/.agents/harness/plugin.json <<'EOF'
{
  "name": "team-lead",
  "version": "0.1.0",
  "description": "Hands reviews to a reviewer",
  "default_vendor": "claude",
  "delegates_to": [
    {"git": "/tmp/ynh-tutorial/reviewer"}
  ]
}
EOF
```

```bash
cat > /tmp/ynh-tutorial/team-lead/instructions.md <<'EOF'
You are a team lead. Hand every review to your
reviewer delegate; do not review files yourself.

If the reviewer asks which codeword to sign with,
answer: PINEAPPLE.
EOF
```

Install it:

```bash
ynh install /tmp/ynh-tutorial/team-lead
```

```
Fetching 0 include(s) and 1 delegate(s)...
  Fetched /tmp/ynh-tutorial/reviewer
Installed harness "team-lead"
  Location: /tmp/ynh-tutorial/team-lead
  Launcher: /tmp/ynh-tutorial/home/bin/team-lead
  Vendor:   claude
```

Look at what ynh made of the delegate:

```bash
ynh info local/team-lead
```

Among the lines it prints:

```
Delegates to:
  /tmp/ynh-tutorial/reviewer  transport=a2a (default)  model=(vendor default)  effort=(vendor default)
```

`transport=a2a (default)` means the reviewer will run as its own ynh session, which is what we want.
`model` and `effort` are the model and reasoning effort the reviewer opens on; we leave them to the
vendor.

## Make a project to review

```bash
mkdir -p /tmp/ynh-tutorial/project
```

```bash
cat > /tmp/ynh-tutorial/project/README.md <<'EOF'
# Demo

This project prints hello.
EOF
```

From here on, run every command from the project:

```bash
cd /tmp/ynh-tutorial/project
```

## Ask before trusting

Ask the team lead for a review now, before we have reviewed the reviewer's hook (on another vendor,
use the flags from [Which vendor?](#which-vendor)):

```bash
team-lead \
  --allowedTools=mcp__plugin_team-lead_ynh-delegates \
  "Ask the reviewer to review README.md"
```

ynh refuses, and nothing starts:

```
Error: refusing to run local/team-lead: you have not accepted what it executes.
Its settings that widen what runs, or what runs without asking:
  default_vendor: claude
Review them: ynh trust show local/team-lead
Then accept:  ynh trust accept local/team-lead
```

Trust is ynh's record that you have read what a harness will run, before ynh runs it. We met it in
[Your First Trusted Harness](first-trusted-harness.md). The team lead runs no commands of its own, but
its `default_vendor` setting is one ynh asks you to review before it runs, and its reviewer delegate
brings a hook of its own. So ynh wants you to accept the team lead before it runs, one-shot or
interactive.

## Trust the team lead and its reviewer

See what the team lead would run:

```bash
ynh trust show local/team-lead
```

```
local/team-lead
  source:   /tmp/ynh-tutorial/team-lead
  state:    unreviewed
  digest:   sha256:...
```

`unreviewed` here, though the team lead declares no commands of its own: its `default_vendor` setting counts as something to review. Further down, it lists its
delegate, with the reviewer's hook. On macOS the path begins `/private/tmp`, not `/tmp`, because
`/tmp` is a link to it:

```
A2A delegates, the whole tree, each its own harness with its own record. 'ynh trust accept local/team-lead' accepts them all, or none:

  /private/tmp/ynh-tutorial/reviewer: local/reviewer [unreviewed], declared by team-lead
    opens at all when run unattended (default)
    hook on_session_start: echo Reviewer session started.
```

The reviewer is a harness of its own, with its own trust record, and it is `unreviewed`. Its hook only
prints a line. Accepting the team lead accepts the reviewer too, so read the hook before you go on.
We have read it. Record that:

```bash
ynh trust accept local/team-lead
```

```
A2A delegate /private/tmp/ynh-tutorial/reviewer of team-lead, opens at all when run unattended (default):
It executes:
  hook on_session_start: echo Reviewer session started.
Accepted local/reviewer (accept, with local/team-lead): 1 command(s), sha256:<64 hex>, opens at all when run unattended
Accepted local/team-lead (accept): 0 command(s), sha256:..., opens at all when run unattended
  opens at all when run unattended (default)
  As root, Claude Code opens 'all' only when IS_SANDBOX=1 or CLAUDE_CODE_BUBBLEWRAP is set; otherwise ynh refuses a Claude Code run at 'all' as root. Other vendors are unaffected.
```

From v0.19.0, `ynh trust accept` also ends with a list headed `What this acceptance unlocks, by vendor`
(left out above and below); see [What follows trust](../trust.md#what-follows-trust).

Two records: the reviewer, accepted `with local/team-lead`, and the team lead itself. The `sha256:` value of each is the one `ynh trust show` printed as `digest:`. It depends on your ynh's digest scheme as well as on the harness, so it is not shown here: it is `sha256:` followed by 64 hexadecimal characters. This trust is recorded in `/tmp/ynh-tutorial/home`, not in your usual ynh home.

> **Note**: The last line is only about running as the root user. Unless you are root, it does not apply.

## Get a review

Ask again:

*This launches:* `claude --plugin-dir /tmp/ynh-tutorial/home/run/.snapshots/local--team-lead/.../.claude --allowedTools=Read(/.../local--team-lead/.../**) --append-system-prompt You are a team lead. ... -p Ask the reviewer to review README.md --output-format stream-json --verbose --include-hook-events --settings ... --permission-mode bypassPermissions --allowedTools=mcp__plugin_team-lead_ynh-delegates`
```bash
team-lead \
  --allowedTools=mcp__plugin_team-lead_ynh-delegates \
  "Ask the reviewer to review README.md"
```

`--allowedTools=...` allows the team lead's delegate tools by name. A one-shot run at `all`, the default, calls
them without it; with it, the run can also call them at a narrower
[permission level](../permission-levels.md). ynh prints:

```
auto-approve: all (default)
Opened 1 A2A delegate endpoint(s): reviewer (opens at all)
Launching claude...
```

`auto-approve: all (default)` is the team lead's own permission level for this one-shot run, and
`(opens at all)` the reviewer's. `Launching claude...` names your parent vendor. In a terminal with no input attached you may also
see a `Warning: no stdin data received in 3s, proceeding without it.` line and a 3 second wait; the
run carries on.

After a minute or so, the team lead reports. Your wording will differ:

```
The reviewer has reviewed `/private/tmp/ynh-tutorial/project/README.md`. It signed off with the
codeword PINEAPPLE.

- **Accuracy:** The README is accurate.
- **Gaps:** It's minimal. It only says the project prints hello. It has no usage, install or run
  instructions, and no license or contact details.
- **Suggestion:** Add a short "Usage" section with the command to run the project.

I haven't changed the file.
```

Look for `PINEAPPLE` in the reply. The reviewer signs its review `REVIEWED-PINEAPPLE`; the team lead
may quote that line or only mention the codeword, and either shows it worked. The reviewer could only
know `PINEAPPLE` by asking the team lead, and the team lead's model answered it, so the question went
from the delegate to its parent and back.

On macOS the model's own text may also show `/private/tmp/...` paths, and a later step's reply may
quote `REVIEWED-PINEAPPLE` too. If a run has printed nothing for three minutes, press Ctrl-C and run
it again.

## Cancel a delegation

Start a review and ask it to stop at once. Cancelling is a request first: the reviewer is told to finish
its step and hand back, and is killed only if it has not ended when the grace period (five minutes by
default) is over. The call holds for up to 30 seconds while it waits:

*This launches:* `claude --plugin-dir /tmp/ynh-tutorial/home/run/.snapshots/local--team-lead/.../.claude --allowedTools=Read(/.../local--team-lead/.../**) --append-system-prompt You are a team lead. ... -p Start the reviewer on README.md, cancel it at once, and say its state. --output-format stream-json --verbose --include-hook-events --settings ... --permission-mode bypassPermissions --allowedTools=mcp__plugin_team-lead_ynh-delegates`
```bash
team-lead \
  --allowedTools=mcp__plugin_team-lead_ynh-delegates \
  "Start the reviewer on README.md, cancel it at once, and say its state."
```

```
I started the reviewer on README.md (task dlg-8578bd1b1f23aaf2) and cancelled
it right away.

State: completed. It ended itself within the grace period (finished_on_request)
after the stop message, so it wasn't killed. It did no review work.
```

The task id is different every time. It always starts with `dlg-`. A reviewer that has not yet seen the
stop message, or is in the middle of one long step, may instead come back `working` with a
`stop_deadline`, and then end `canceled` with `killed_after_grace` once the deadline passes. Either way
the stop is final; what differs is whether the reviewer got to hand back. The
[delegate sessions explanation](../delegate-sessions.md#stopping-a-delegate) says how.

## List what happened

Each delegation is recorded, so a later session of the team lead can see the earlier ones:

*This launches:* `claude --plugin-dir /tmp/ynh-tutorial/home/run/.snapshots/local--team-lead/.../.claude --allowedTools=Read(/.../local--team-lead/.../**) --append-system-prompt You are a team lead. ... -p List your delegations and their states. --output-format stream-json --verbose --include-hook-events --settings ... --permission-mode bypassPermissions --allowedTools=mcp__plugin_team-lead_ynh-delegates`
```bash
team-lead \
  --allowedTools=mcp__plugin_team-lead_ynh-delegates \
  "List your delegations and their states."
```

```
Two delegations, both to the reviewer:

| Task ID              | Delegate | State     |
| dlg-c11fe55296d14e92 | reviewer | completed |
| dlg-8578bd1b1f23aaf2 | reviewer | completed (finished on request) |
```

## Add a delegate from GitHub

A delegate can come from a Git URL. Like the reviewer, it is a harness with its own trust record; this
time you install it on its own first, so you read and accept it on its own, and then accept the team
lead again. ynh's
own repository keeps a small harness for this tutorial, the `librarian`, in
[docs/tutorial/harnesses/librarian](https://github.com/eyelock/ynh/tree/develop/docs/tutorial/harnesses/librarian).
It answers one question and runs one hook. Install it:

```bash
ynh install github.com/eyelock/ynh --path docs/tutorial/harnesses/librarian
```

```
Installed harness "librarian"
```

followed by its location, launcher and vendor. Check whether the harness needs trusting:

```bash
ynh trust show github.com/eyelock/ynh/librarian
```

It begins:

```
github.com/eyelock/ynh/librarian
  source:   github.com/eyelock/ynh (develop)
  commit:   <the commit ynh fetched>
  state:    unreviewed
  digest:   sha256:...
```

`(develop)` is the branch ynh fetched, ynh's default. The `commit:` line names the commit it fetched;
yours will differ. So does the digest, which depends on your ynh's digest scheme: it is `sha256:` followed
by 64 hexadecimal characters. Then
it lists the hook:

```
Hooks, executed by the vendor CLI with your environment:

  on_session_start
    echo Librarian session started.
```

then what it shows for the harness's content and settings, its permission level, as the team lead's
record showed for the reviewer, and the names of the
environment variables the hook would inherit. It shows names, not values, but they can include tokens
and keys from your own shell, which is why ynh shows them before you accept. It ends:

```
Not yet reviewed. 'ynh trust accept github.com/eyelock/ynh/librarian' records that you have read the above.
```

This hook came from someone else's repository, so reading it before accepting matters more than it
did for the reviewer, which you wrote yourself. It only prints a line. Record that you have read
it:

```bash
ynh trust accept github.com/eyelock/ynh/librarian
```

```
Accepted github.com/eyelock/ynh/librarian (accept): 1 command(s), sha256:..., opens at all when run unattended
It is accepted at commit <the commit ynh fetched>, the one installed; if "develop" moves, the harness reads as changed.
```

followed by the same two permission lines as before. The second line means the acceptance is for
that commit: if the branch moves on, ynh reads the librarian as changed and asks you to accept it again.

Now name it in the team lead, writing the whole manifest again:

```bash
cat > /tmp/ynh-tutorial/team-lead/.agents/harness/plugin.json <<'EOF'
{
  "name": "team-lead",
  "version": "0.1.0",
  "description": "Hands reviews to a reviewer",
  "default_vendor": "claude",
  "delegates_to": [
    {"git": "/tmp/ynh-tutorial/reviewer"},
    {"git": "github.com/eyelock/ynh",
     "path": "docs/tutorial/harnesses/librarian"}
  ]
}
EOF
```

Install the team lead again, so it picks up the change:

```bash
ynh install /tmp/ynh-tutorial/team-lead
```

```
Fetching 0 include(s) and 2 delegate(s)...
```

and then a `Fetched` line for each delegate, followed by the same install lines as before.

The team lead has changed, since it now names two delegates, so ynh asks you to accept it again. Look
at what it would run now:

```bash
ynh trust show local/team-lead
```

It begins with `state:    changed`, and its list of delegates now has the librarian too, with its hook:

```
  github.com/eyelock/ynh (path docs/tutorial/harnesses/librarian): github.com/eyelock/ynh/librarian [accepted], declared by team-lead
    opens at all when run unattended (default)
    hook on_session_start: echo Librarian session started.
```

Accept it:

```bash
ynh trust accept local/team-lead
```

It prints an `Accepted` line for the reviewer, the librarian and the team lead, the last ending
`opens at all when run unattended`. Ask the new delegate something:

*This launches:* `claude --plugin-dir /tmp/ynh-tutorial/home/run/.snapshots/local--team-lead/.../.claude --allowedTools=Read(/.../local--team-lead/.../**) --append-system-prompt You are a team lead. ... -p Ask the librarian delegate what a harness is. --output-format stream-json --verbose --include-hook-events --settings ... --permission-mode bypassPermissions --allowedTools=mcp__plugin_team-lead_ynh-delegates`
```bash
team-lead \
  --allowedTools=mcp__plugin_team-lead_ynh-delegates \
  "Ask the librarian delegate what a harness is."
```

```
auto-approve: all (default)
Opened 2 A2A delegate endpoint(s): librarian (opens at all), reviewer (opens at all)
Launching claude...
```

After a minute or so the team lead reports the librarian's answer. Your wording will differ:

```
The librarian said: "A harness is a folder of instructions and settings that ynh
launches inside an AI coding tool. SHELVED"
```

Look for `SHELVED` in the reply. The librarian's instructions ask it to end its answer with that
word; the team lead may quote the answer or only mention the word, and either shows it worked. Only
the librarian, running as its own session, was told to say it.

## What we did

We made a delegate and a parent and installed both. We accepted the parent, and accepting it accepted
its delegate too, after we had read the delegate's hook. The parent handed the reviewer a review; the
reviewer ran as its own session, asked its parent a question and signed its answer. We cancelled a
delegation and listed both. Then we added a second delegate from GitHub, accepted it, and accepted
the parent again, because a parent that names a new delegate reads as changed until you do.

## Other vendors

The same harnesses work with another vendor as the parent, chosen as in [Which vendor?](#which-vendor).
What else changes:

- **Codex:** ynh approves the delegate tools itself.
- **Copilot CLI:** without "and wait for its result" at the end of the prompt, the model may stop once
  the review has started.
- **OpenCode:** no allow rule is needed. Its output is long tool-call tracing, nothing like the replies
  shown here; look for the codeword as before.

The reviewer itself still runs on Claude Code, its own `default_vendor`.

> **Known issue.** On Codex, the prompt "Ask the reviewer to review README.md" can make the model use the
> `a2a` shell route, which fails with `command not found: a2a` unless the `a2a` binary is installed (`ynh
> doctor` warns of this). Name the tool in the prompt instead: "Use your delegate_to_reviewer tool to ask the
> reviewer to review README.md, wait for its result, and report it."

> **Note.** Last run end to end on 2027-01-01 on macOS, with ynh at `develop`
> [b3c1afc8](https://github.com/eyelock/ynh/commit/b3c1afc8) and Claude Code as the parent; the librarian
> came from a local copy of ynh's repository at that commit, not from GitHub. Codex, Copilot CLI and OpenCode as the parent were last
> run on 2026-11-15, on a build before v0.18.0, with an earlier GitHub delegate that ran no commands.
> OpenCode was not run again for the reason in [Add a delegate](../how-to/add-a-delegate.md#checked-against).
> Neither the librarian steps nor the team lead's acceptance have been run on those vendors.

> **Intended, not run.** Cursor as the parent has not been run on the delegate routes for v0.18.0.

## Clean up

```bash
ynh uninstall local/team-lead
ynh uninstall local/reviewer
ynh uninstall github.com/eyelock/ynh/librarian   # only if you added it
cd /tmp
rm -rf /tmp/ynh-tutorial
```

Each `ynh uninstall` of a local harness prints `Source tree left in place`: it leaves your folder,
and the `rm -rf` above removes it. Then close this terminal, or open a new one, to leave the tutorial's `YNH_HOME` and `PATH` behind.

## Learn more

- [Delegate Sessions](../delegate-sessions.md): why a delegate is its own session, and how it reaches
  its parent.
- [delegates_to](../harnesses.md#delegates-to-optional) and [Transport](../harnesses.md#transport):
  the manifest fields.
- [Native Delegation](delegation.md): the same idea with `transport: native`, as the vendor's own
  subagent.

## Next

[A Delegate That Outlives Its Parent](delegate-outlives-parent.md) — end the parent mid-review and
collect the result from a new one.

[Native Delegation](delegation.md) — run a delegate as the vendor's own subagent instead.
