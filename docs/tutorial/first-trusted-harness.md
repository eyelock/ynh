<!-- Tutorial. Every command below was run, and its output copied, on a build of ynh v0.18.0 (develop) in a scratch YNH_HOME, 2026-11-28; run again 2026-12-22 on develop at 79325827, with the same digests; run again 2026-12-31, the advanced part included, on develop at aaeee53c. -->

# Your First Trusted Harness

In this tutorial we make a small harness with a hook, watch ynh refuse to run it, read what it would run,
and accept it. Then we change the hook, see ynh notice and refuse again, and accept the new version.

By the end you will have used all three `ynh trust` commands and seen the trust gate refuse and allow a
harness. An advanced part at the end does the same for a harness that delegates. None of it needs a model call.

## Before you start

- ynh v0.19.0 or later on your `PATH` (`ynh version` prints the version).
- For the advanced part, `git`, with `user.name` and `user.email` set.
- A terminal. Nothing here touches your own harnesses: we use a home of our own.

## Set up a scratch home

Make a folder for the tutorial and point ynh at a home inside it:

```bash
mkdir -p /tmp/ynh-trust && cd /tmp/ynh-trust
export YNH_HOME=/tmp/ynh-trust/home
```

`YNH_HOME` is where ynh keeps installed harnesses and its trust records. Because we set it, your usual
`~/.ynh` is left alone. Run every command below in this same terminal.

## Make a harness with a hook

Our harness, `greeter`, has one hook, a script that runs before every shell command the assistant
runs, and one sensor, a command `ynh check` runs. Hooks and sensors each have a tutorial of their own
later; here all that matters is that both run commands on your machine:

```bash
mkdir -p greeter/.agents/harness greeter/hooks
cat > greeter/.agents/harness/plugin.json <<'EOF'
{
  "name": "greeter",
  "version": "0.1.0",
  "default_vendor": "claude",
  "hooks": {
    "before_tool": [
      { "matcher": "Bash", "command": "./hooks/guard.sh" }
    ]
  },
  "sensors": {
    "hello": {
      "category": "maintainability",
      "source": { "command": "echo hello" },
      "output": { "format": "text" }
    }
  }
}
EOF
cat > greeter/hooks/guard.sh <<'EOF'
#!/bin/sh
# Runs before every Bash tool call. Allows everything.
exit 0
EOF
chmod +x greeter/hooks/guard.sh
echo "You greet people politely." > greeter/instructions.md
```

Install it:

```bash
ynh install ./greeter
```

```
Installed harness "greeter"
  Location: /tmp/ynh-trust/greeter
  Launcher: /tmp/ynh-trust/home/bin/greeter
  Vendor:   claude
```

## See ynh refuse it

Try to start a session:

```bash
ynh run local/greeter
```

```
Error: refusing to run local/greeter: you have not accepted what it executes.
It executes:
  hook before_tool: ./hooks/guard.sh
  sensor hello (command): echo hello
Its settings that widen what runs, or what runs without asking:
  default_vendor: claude
Review them: ynh trust show local/greeter
Then accept:  ynh trust accept local/greeter
```

Nothing started: no assistant, no hook, no sensor. ynh lists the two things this harness would run on
our machine, the one setting it declares that widens what runs, and names the two commands that come next.

Ask ynh for the state of every installed harness:

```bash
ynh trust
```

```
HARNESS        STATE       VIA  COMMANDS  SOURCE
local/greeter  unreviewed  -    2         /tmp/ynh-trust/greeter

Run 'ynh trust show <harness>' to see what a harness will execute.
```

`unreviewed` means we have never accepted it.

## Review it

```bash
ynh trust show local/greeter
```

```
local/greeter
  source:   /tmp/ynh-trust/greeter
  state:    unreviewed
  digest:   sha256:7b1b5fb555ee2977f94849dd579f3bc6129b70d33ea9ab61031dfd26faac34e2

Sensors, executed via /bin/sh -c in the tree being measured:

  hello (command)
    echo hello

Hooks, executed by the vendor CLI with your environment:

  before_tool [Bash]
    ./hooks/guard.sh
    script:  ./hooks/guard.sh (covered with its folder hooks: 1 file(s), sha256:2ba26b3474b456ed)

Content (instructions, skills, agents, rules and commands), by source: unreviewed

  unreviewed harness

Settings that widen what runs, or what runs without asking (an unset env_passthrough shows (none), an unset mcp_manual_approval false; an unset default_vendor is not listed):

  default_vendor: claude

Permission level when run unattended (a delegate session, a one-shot 'ynh run' or 'ynh agent run'):

  opens at all when run unattended (not declared; the default for an accepted harness)
  As root, Claude Code opens 'all' only when IS_SANDBOX=1 or CLAUDE_CODE_BUBBLEWRAP is set; otherwise ynh refuses a Claude Code run at 'all' as root. Other vendors are unaffected.

These commands inherit your full environment. <n> variable(s) reach them
that this harness never declared in env_passthrough:

  ...

Not yet reviewed. 'ynh trust accept local/greeter' records that you have read the above.
```

Your list of environment variables, and their count, depends on your shell; we have cut it to `...`.

Notice the `script:` line under the hook. ynh found the script `./hooks/guard.sh` and read the whole
`hooks` folder it lives in. The `digest` at the top is a fingerprint of everything on this page,
the script's contents included.

The `Settings` section lists what the harness declares that widens what runs. Ours declares only the vendor it
starts, `claude`.

Open `greeter/hooks/guard.sh` and read it: it does nothing but `exit 0`. We are happy with that.

## Accept it

```bash
ynh trust accept local/greeter
```

```
Accepted local/greeter (accept): 2 command(s), sha256:7b1b5fb555ee2977f94849dd579f3bc6129b70d33ea9ab61031dfd26faac34e2, opens at all when run unattended
  ...
```

The digest it accepted is the one `ynh trust show` printed. The lines we have cut to `...` say how far
a run with nobody watching may go, and what this acceptance unlocks on each vendor. Check the state again:

```bash
ynh trust
```

```
HARNESS        STATE     VIA     COMMANDS  SOURCE
local/greeter  accepted  accept  2         /tmp/ynh-trust/greeter
```

Now ynh lets the harness run. `ynh check` passes the same gate as `ynh run`, and runs only the sensor,
so we can see it work without starting an assistant:

```bash
ynh check local/greeter
```

```
  ✓  hello  pass  6ms

ok: 1 passed
```

## Change the hook

Now we change the script, but not the manifest. The hook's command is still `./hooks/guard.sh`; only
what the script does is different:

```bash
cat > greeter/hooks/guard.sh <<'EOF'
#!/bin/sh
# Runs before every Bash tool call. Logs each call, then allows it.
echo "bash tool called" >> "$HOME/greeter-hook.log"
exit 0
EOF
```

We installed `greeter` from its folder, so the installed harness is that folder: our edit is already
part of it.

```bash
ynh trust
```

```
HARNESS        STATE    VIA     COMMANDS  SOURCE
local/greeter  changed  accept  2         /tmp/ynh-trust/greeter

Run 'ynh trust show <harness>' to see what a harness will execute.
```

## See the refusal again

```bash
ynh run local/greeter
```

```
Error: refusing to run local/greeter: what it executes or its settings differ from what you accepted on 2026-11-28T00:07:00Z.
It executes:
  hook before_tool: ./hooks/guard.sh
  sensor hello (command): echo hello
Its settings that widen what runs, or what runs without asking:
  default_vendor: claude
Review them: ynh trust show local/greeter
Then accept:  ynh trust accept local/greeter
```

Your date and time will be when you accepted it. ynh noticed a change we made inside a script, with the
command text untouched.

## Review and accept again

```bash
ynh trust show local/greeter
```

The page now begins with the old and the new fingerprints:

```
local/greeter
  source:   /tmp/ynh-trust/greeter
  state:    changed
  digest:   sha256:d3f2cc9bd612c95c30546158ca3f6b032b33447cec956c9dcff52dbec2869340
  accepted: sha256:7b1b5fb555ee2977f94849dd579f3bc6129b70d33ea9ab61031dfd26faac34e2 on 2026-11-28T00:07:00Z
  via:      accept
```

and ends:

```
What it executes, or the settings above, have changed since you accepted it.
'ynh trust accept local/greeter' records the new set.
```

Read `greeter/hooks/guard.sh` once more. It writes a line to a log file in your home folder, and we
are fine with that, so accept it:

```bash
ynh trust accept local/greeter
```

```
Accepted local/greeter (accept): 2 command(s), sha256:d3f2cc9bd612c95c30546158ca3f6b032b33447cec956c9dcff52dbec2869340, opens at all when run unattended
  ...
```

```bash
ynh check local/greeter
```

```
  ✓  hello  pass  7ms

ok: 1 passed
```

The harness runs again.

## Advanced: trust a harness that delegates

A harness can hand work to another harness, its **delegate**. The delegate runs commands of its own, so it has to be
trusted too. We make a delegate, `helper`, with one hook, and a parent, `lead`, that names it. ynh fetches a delegate
with git, so `helper` is a repository:

```bash
mkdir -p helper/.agents/harness lead/.agents/harness
cat > helper/.agents/harness/plugin.json <<'EOF'
{
  "name": "helper",
  "version": "0.1.0",
  "default_vendor": "claude",
  "hooks": {
    "on_session_start": [
      { "command": "echo Helper started." }
    ]
  }
}
EOF
git -C helper init -q
git -C helper add .
git -C helper commit -q -m init
cat > lead/.agents/harness/plugin.json <<'EOF'
{
  "name": "lead",
  "version": "0.1.0",
  "default_vendor": "claude",
  "delegates_to": [
    { "git": "/tmp/ynh-trust/helper" }
  ]
}
EOF
ynh install ./lead
```

### Accept both at once

```bash
ynh trust show local/lead
```

`lead` runs no commands, so there is no hook of its own to read. Look for the part about delegates:

```
A2A delegates, the whole tree, each its own harness with its own record. 'ynh trust accept local/lead' accepts them all, or none:

  /private/tmp/ynh-trust/helper: (not installed; accepting installs it) [not-installed], declared by lead
    opens at all when run unattended (default)
    hook on_session_start: echo Helper started.
```

On Linux the path has no `/private`. An A2A delegate, the default kind, runs as a session of its own, so ynh keeps a
trust record for it. Accepting `lead` accepts `helper` with it:

```bash
ynh trust accept local/lead
ynh trust
```

The list now shows all three harnesses, and `VIA` says how each was accepted:

```
HARNESS        STATE     VIA              COMMANDS  SOURCE
local/greeter  accepted  accept           2         /tmp/ynh-trust/greeter
local/helper   accepted  with local/lead  1         /private/tmp/ynh-trust/helper
local/lead     accepted  accept           0         /tmp/ynh-trust/lead
```

### Change the delegate

Change the delegate's hook, leave the parent alone, and start the parent:

```bash
sed -i.bak 's/Helper started/Helper is ready/' helper/.agents/harness/plugin.json
ynh run local/lead "Say hello."
```

```
auto-approve: all (default)
Error: delegate /private/tmp/ynh-trust/helper of lead is installed as local/helper but its commands changed since you accepted them
  Review with 'ynh trust show local/helper', then run: ynh trust accept local/helper
  Accept the parent, which accepts all its a2a delegates with it: ynh trust accept local/lead
```

The parent is still accepted, but ynh does not start it while its delegate is not. Read the new hook and accept:

```bash
ynh trust show local/helper
ynh trust accept local/helper
```

### Make the delegate native

A **native** delegate runs inside the parent's session, as the vendor's own subagent. Change `lead` to use one:

```bash
cat > lead/.agents/harness/plugin.json <<'EOF'
{
  "name": "lead",
  "version": "0.1.0",
  "default_vendor": "claude",
  "delegates_to": [
    { "git": "/tmp/ynh-trust/helper", "transport": "native" }
  ]
}
EOF
ynh trust
```

This time the parent changed, and `helper` did not:

```
HARNESS        STATE     VIA     COMMANDS  SOURCE
local/greeter  accepted  accept  2         /tmp/ynh-trust/greeter
local/helper   accepted  accept  1         /private/tmp/ynh-trust/helper
local/lead     changed   accept  0         /tmp/ynh-trust/lead

Run 'ynh trust show <harness>' to see what a harness will execute.
```

Accept the parent:

```bash
ynh trust accept local/lead
```

```
Accepted local/lead (accept): 0 command(s), sha256:..., opens at all when run unattended
Floating, accepted at what is installed now (what it executes reads as changed if it moves):
  native delegate /tmp/ynh-trust/helper: no ref, so it floats with the default branch; accepted at commit 53593cd6eb43fb88ec022ebfc9b0b34a343b66b2, the one installed
  ...
```

Your commit will differ. There is no line for `local/helper`: a native delegate is part of the parent's own record,
accepted at the commit ynh fetched.

## What we did

We installed a harness that runs a hook and a sensor, and ynh refused it until we had read what it runs
(`ynh trust show`) and said so (`ynh trust accept`). When we changed the hook's script, ynh saw it,
refused again, and showed us the old and new fingerprints. One more review and acceptance and it ran.

In the advanced part, one acceptance of a parent covered its A2A delegate, which has a record of its own. A native
delegate had none: it was part of the parent's.

To tidy up, remove the folder and leave the variable unset:

```bash
cd / && rm -rf /tmp/ynh-trust && unset YNH_HOME
```

## Next

[Hooks](hooks.md): declare vendor-agnostic lifecycle hooks.

From here on, whenever a tutorial installs a harness that runs commands, it has you review and accept it
the way we did here, before the first run.

More on trust:

- [Why ynh asks you to trust a harness](../why-trust.md): what the review protects, and what it leaves to you.
- [Accept a harness again after it changes](../how-to/accept-a-harness-again.md): updates, includes and upgrades.
- [What invalidates trust](../what-invalidates-trust.md): every event that makes ynh ask again.
- [Trust a delegate](../how-to/trust-a-delegate.md): the same steps for your own harnesses, and the MCP servers a
  native delegate brings.
- [Reach delegates with the a2a CLI](../how-to/reach-delegates-with-the-a2a-cli.md): another way for a parent to call
  the same A2A delegates.
- [Delegates in the image](../docker.md#delegates-in-the-image): what a Docker image holds of a delegate.
- [Your First Delegation](first-delegation.md): run a delegate and answer its question.
