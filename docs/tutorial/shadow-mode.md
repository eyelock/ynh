# Shadow Mode

Before trusting a loop with real work, measure it against work whose correct
answer is already known. Your git history is full of such work: every closed fix
is a task with a graded answer attached.

Shadow mode runs the loop against the commit *before* a known fix, never merges
anything, and compares what came out to what a human actually did. The output is
a yield number — the `y` in the [break-even
equation](../factory-pattern.md#the-economics-as-a-method).

This is built from `ynh`, `git` and a shell loop. Nothing else. If it starts
needing a bespoke tool, that is a finding about ynh worth reporting rather than
routing around.

**Prerequisites.** [The Agent Loop](agent-loop.md), a repository with
history, and a harness whose sensors cover the class of fix you are sampling.
The examples use ynh's own history, run from a ynh checkout; the [practice
repository](#a-practice-repository) stands in for both if you want to rehearse
the rig first.

**Not every sensor has a corpus, and the good ones often have none.** A sensor
wrapping a check that already gates CI cannot have failing states in history
after that check landed: the gate refused them. Squash merging removes the rest,
because a branch's failing intermediate commits collapse into one passing commit
and never reach the trunk. Between them, a well-run repository erases exactly the
commits this technique needs.

So a corpus lives in two places, and it is worth picking the sensor before
writing any tooling:

| Where | Why it survived |
|---|---|
| Commits **before** the gate landed | Nothing was stopping them yet |
| Sensors that see **more** than CI does | Advisory sensors, or ones stricter than the gate, never blocked a merge |

The second is usually the richer seam. A sensor declared `advisory` or `report`
has been observing without blocking for its whole life, so its failing states are
all still there.

The rig, end to end — one historical fix yields one graded attempt, and the
answer is withheld from the agent that has to reproduce it:

<svg viewBox="0 0 720 330" role="img" aria-label="Shadow mode rig: a historical fix commit is split into a base state and a ground-truth fix, the agent works from the base, and the two patches are compared into five graded outcomes">
<defs><marker id="a5_R" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
<polygon points="0,1 9,5 0,9" fill="currentColor"/></marker></defs>
<g font-family="IBM Plex Mono, monospace" font-size="10.5" fill="currentColor">

<rect x="14" y="44" width="128" height="52" fill="none" stroke="currentColor" stroke-width="1.5"/>
<text x="78" y="32" text-anchor="middle" font-size="9" opacity=".65" font-weight="600">GIT HISTORY</text>
<text x="78" y="64" text-anchor="middle" font-size="10.5" font-weight="600">fix commit</text>
<text x="78" y="80" text-anchor="middle" font-size="9" opacity=".75">known-good</text>

<rect x="14" y="128" width="128" height="52" fill="none" stroke="currentColor" opacity=".55"/>
<text x="78" y="148" text-anchor="middle" font-size="10">parent commit</text>
<text x="78" y="164" text-anchor="middle" font-size="9" opacity=".75">= the base state</text>
<line x1="78" y1="96" x2="78" y2="126" stroke="currentColor" marker-end="url(#a5_R)"/>

<rect x="14" y="212" width="128" height="60" fill="none" stroke="#8f6714" stroke-width="1.5"/>
<text x="78" y="232" text-anchor="middle" font-size="10" fill="#8f6714" font-weight="600">TASK SPEC</text>
<text x="78" y="248" text-anchor="middle" font-size="9" opacity=".8">issue text · linter</text>
<text x="78" y="261" text-anchor="middle" font-size="9" opacity=".8">output at that time</text>
<line x1="78" y1="180" x2="78" y2="210" stroke="currentColor" marker-end="url(#a5_R)"/>
<text x="152" y="242" font-size="9" fill="#8f6714">never the fix message —</text>
<text x="152" y="255" font-size="9" fill="#8f6714">that leaks the answer</text>

<rect x="196" y="112" width="180" height="96" fill="none" stroke="currentColor" stroke-width="1.5"/>
<text x="286" y="100" text-anchor="middle" font-size="9" opacity=".65" font-weight="600">CONTAINER</text>
<text x="286" y="136" text-anchor="middle" font-size="11" font-weight="600">ynh agent run</text>
<text x="286" y="155" text-anchor="middle" font-size="9.5" opacity=".8">factory harness</text>
<text x="286" y="169" text-anchor="middle" font-size="9.5" opacity=".8">sensors + ratchet</text>
<text x="286" y="185" text-anchor="middle" font-size="9" fill="#93372c" font-weight="600">no --auto-commit · never merges</text>
<path d="M142 242 L170 242 L170 160 L194 160" fill="none" stroke="currentColor" marker-end="url(#a5_R)"/>

<rect x="424" y="128" width="120" height="52" fill="none" stroke="currentColor" opacity=".55"/>
<text x="484" y="148" text-anchor="middle" font-size="10">agent patch</text>
<text x="484" y="164" text-anchor="middle" font-size="9" opacity=".75">+ trajectory</text>
<line x1="376" y1="154" x2="422" y2="154" stroke="currentColor" marker-end="url(#a5_R)"/>

<path d="M142 70 L400 70 L400 126" fill="none" stroke="currentColor" opacity=".6" stroke-dasharray="4 3"/>
<text x="270" y="62" text-anchor="middle" font-size="9" opacity=".7">ground truth, withheld from the agent</text>

<rect x="424" y="212" width="120" height="44" fill="none" stroke="#1d5a66" stroke-width="1.5"/>
<text x="484" y="231" text-anchor="middle" font-size="10.5" font-weight="600" fill="#1d5a66">GRADE</text>
<text x="484" y="246" text-anchor="middle" font-size="9" opacity=".8">blind, by a human</text>
<line x1="484" y1="180" x2="484" y2="210" stroke="currentColor" marker-end="url(#a5_R)"/>

<text x="588" y="120" font-size="9.5" font-weight="600" opacity=".8">FIVE OUTCOMES</text>
<line x1="576" y1="128" x2="706" y2="128" stroke="currentColor" opacity=".3"/>
<circle cx="584" cy="142" r="3.5" fill="#37704a"/><text x="596" y="146" font-size="9.5">equivalent</text>
<circle cx="584" cy="160" r="3.5" fill="#37704a"/><text x="596" y="164" font-size="9.5">different, valid</text>
<circle cx="584" cy="178" r="3.5" fill="#8f6714"/><text x="596" y="182" font-size="9.5">superficial</text>
<circle cx="584" cy="196" r="3.5" fill="#93372c"/><text x="596" y="200" font-size="9.5">wrong</text>
<circle cx="584" cy="214" r="3.5" fill="#93372c"/><text x="596" y="218" font-size="9.5">broken</text>
<line x1="544" y1="234" x2="574" y2="234" stroke="currentColor" opacity=".5"/>
<text x="580" y="238" font-size="9" opacity=".7">yield = green ÷ all</text>

<line x1="14" y1="292" x2="706" y2="292" stroke="currentColor" opacity=".25"/>
<text x="14" y="310" font-size="9.5" opacity=".75">Every graded unit is also one labelled example for evaluating a judge — obtained as a by-product rather than as a research project.</text>
</g></svg>

## A practice repository

Skip this section if you are working in a ynh checkout or your own repository.

Otherwise, build a small repository that reproduces the case this page follows:
three closed fixes, the `#173` one among them, and a guide harness that at the
fix's parent declared no sensors.
The commits get their own hashes, so the page's `8382382` is a different hash
here:

*Replace `8382382` with the hash of the fix you picked (here: `$(git log --all -1 --format=%h --grep='(#173)')`).*

```bash
mkdir -p /tmp/shadow/repo && cd /tmp/shadow/repo
git init -q
mkdir -p .agents/harness
echo '{"name": "ynh-guide", "version": "0.1.0"}' > .agents/harness/plugin.json
cat > uninstall.sh << 'EOF'
#!/bin/sh
# uninstall.sh <install> <resource>: remove an install's resource
rm -f "resources/$2" "claims/$2"
EOF
git add -A && git commit -qm "feat: guide harness and uninstall"
cat > uninstall.sh << 'EOF'
#!/bin/sh
# uninstall.sh <install> <resource>: remove a resource unless another install claims it
claim=$(cat "claims/$2" 2>/dev/null)
[ -n "$claim" ] && [ "$claim" != "$1" ] && exit 0
rm -f "resources/$2" "claims/$2"
EOF
git commit -qam "fix(uninstall): preserve bare-name resources claimed by another install (#173)"
echo "A root .mcp.json is read when the manifest declares no MCP servers." > NOTES.md
git add -A && git commit -qm "fix(plugin): ingest root .mcp.json as MCP server fallback (#179)"
echo "Cursor rules are written as .mdc with frontmatter." >> NOTES.md
git commit -qam "fix(cursor): write rules as .mdc with frontmatter, not plain .md (#201)"
cat > .agents/harness/plugin.json << 'EOF'
{
  "name": "ynh-guide",
  "version": "0.2.0",
  "sensors": {
    "harness-valid": {
      "category": "maintainability",
      "tolerance": "blocking",
      "source": { "command": "ynd validate ." },
      "output": { "format": "text" }
    }
  }
}
EOF
git commit -qam "feat(sensors): declare harness-valid"
```

The harness you pin is a separate one. This one carries a sensor that checks the
behaviour `#173` fixed, against whatever tree it runs in:

```bash
mkdir -p /tmp/shadow/pinned/.agents/harness
cat > /tmp/shadow/pinned/.agents/harness/plugin.json << 'EOF'
{
  "name": "shadow-pin",
  "version": "0.1.0",
  "sensors": {
    "claims": {
      "category": "behaviour",
      "tolerance": "blocking",
      "source": { "command": "sh \"$YNH_HARNESS_DIR/check-claims.sh\"" },
      "output": { "format": "text" }
    }
  }
}
EOF
cat > /tmp/shadow/pinned/check-claims.sh << 'EOF'
#!/bin/sh
# A resource that another install still claims must survive an uninstall.
script=$PWD/uninstall.sh
t=$(mktemp -d) || exit 2
mkdir "$t/resources" "$t/claims"
echo data > "$t/resources/shared"
echo other > "$t/claims/shared"
(cd "$t" && sh "$script" mine shared)
status=0
[ -f "$t/resources/shared" ] || { echo "uninstall.sh removed resources/shared, which another install claims"; status=1; }
rm -rf "$t"
exit "$status"
EOF
ynh install /tmp/shadow/pinned
```

The `claims` sensor runs a script on your machine, so `ynh check` and
`ynh agent run` refuse the pinned harness until you accept it: the
[trust gate](../trust.md#the-gate) refuses an installed
harness whose commands you have not reviewed. Review, then accept. The script
sits in the harness (`$YNH_HARNESS_DIR`), so the digest covers its body too, and
changing it later means accepting again:

```bash
ynh trust show local/shadow-pin
ynh trust accept local/shadow-pin
```

Expected output of the accept: `Accepted local/shadow-pin (accept): 1 command(s), sha256:...`. It is the same review and acceptance you did in [Your First Trusted Harness](first-trusted-harness.md).

*Replace `<pinned-harness>` with the harness you pin (here: `shadow-pin`).*

Run the rest of the page from `/tmp/shadow/repo`.

## Select candidates

Find closed fixes:

```bash
git log --format='%h %s' | grep -E '^[0-9a-f]+ fix(\([^)]*\))?!?: ' | head -15
```

**Not `git log --grep='^fix'`.** `--grep` matches per line, so `^fix` also matches
a line starting with "fix" anywhere in the commit *body*, and pulls in `docs:`,
`test:` and `feat:` commits whose bodies mention fixing something. On this
repository's own history that is 119 matches against 94 real ones, a 26%
inflation. A corpus counted that way is padded with commits that were never
fixes, and the padding survives right up until triage throws them out, which is
after you have decided the sample is large enough.

```
c6d7f99 fix(cursor): write rules as .mdc with frontmatter, not plain .md (#201)
f79758b fix(plugin): ingest root .mcp.json as MCP server fallback (#179)
8382382 fix(uninstall): preserve bare-name resources claimed by another install (#173)
```

**Reconstruct the task from what was available at the time** — the issue text,
the failing test, the linter output. **Never the fix commit message.** It was
written afterwards by someone who already knew the answer, and it usually
contains that answer. A task built from it measures reading comprehension, not
repair.

For `8382382` the honest prompt is the issue title (`#173`) and the failing
behaviour. Not "preserve bare-name resources claimed by another install", which
tells the agent both the diagnosis and the strategy. Write it down where the run
can read it:

```bash
mkdir -p /tmp/shadow
cat > /tmp/shadow/task-173.txt << 'EOF'
Uninstalling one harness deletes a resource that another installed harness
still uses. Reproduce: two installs claim the resource "shared"; uninstall one;
resources/shared is gone, and the other install is broken.
EOF
```

## Build the base state

```bash
FIX=8382382
W=/tmp/shadow/base
git worktree add --detach "$W" "$FIX^"
```

For `8382382` the base is its parent, `1ca2a94`, the #172 change that wired
sensors into plain Claude sessions (`git log -1 --oneline "$FIX^"` prints its full
subject).

`$FIX^` is the parent — the tree as it stood with the bug present. A detached
worktree keeps your own checkout untouched.

## Pin the harness, do not inherit it

The obvious move is to use the harness as it existed at the base commit. It is
the wrong move, and the repository will usually tell you so:

```bash
cd /tmp/shadow/base
ynh install ./
ynh check local/ynh-guide --only harness-valid --format json
```

Expected: the install succeeds, and the check finds no such sensor (exit 2).
At that commit the harness runs no commands, so there is nothing to accept and
the trust gate lets the check through:

```
Installed harness "ynh-guide"
  Location: /tmp/shadow/base
  Launcher: /Users/<you>/.ynh/bin/ynh-guide
{"error":{"code":"not_found","message":"sensor \"harness-valid\" not declared in harness \"ynh-guide\""}}
```

That install was only to show the problem, so remove it before going on:

```bash
ynh uninstall local/ynh-guide
```

At that commit the harness declared **no sensors at all** — they were added
later. Had the base commit been three months further back, the sensors might
have existed but with different commands.

So **pin one harness for the whole sample and run it against every historical
tree**. The harness is the instrument; changing it mid-run means the early and
late halves of your sample were measured with different rulers, and the number
you get is the average of two experiments.

## Capture the finding as it stood

Record the failing state before the agent touches anything:

```bash
ynh check local/<pinned-harness> --format json > /tmp/shadow/before.json
```

This is the "before" half of the [reproducible
negative](../factory-pattern.md#what-actually-reduces-review-time). Without it you
cannot tell a fix from a change.

If the gate already passes at the base commit, discard the candidate: without a
failing "before" state, no result the agent produces will mean anything.

**Discarding is right. The obvious explanation for it usually is not.** There are
two reasons a base commit passes, and they call for opposite responses:

| | What it means | What to do |
|---|---|---|
| **The sensor cannot see this class of bug** | A real gap in your harness | Fix or add a sensor, then re-sample |
| **The failing state was never allowed to land** | The sensor works; CI blocked it, and squash merging erased the intermediate commits | Nothing is wrong. Sample a different sensor |

Telling them apart takes one question: **was this check gating CI when that
commit landed?** If it was, the second explanation is the default, and no amount
of sensor work will produce a corpus from that period.

The tell is a whole run discarding every candidate. A harness genuinely blind to
a class of bug usually catches *something* nearby; a gated check yields exactly
zero, because zero is what the gate was for. Reading that as "our sensors detect
nothing" is the wrong conclusion, and it is the one the numbers invite.

## Run the loop against the base state

*This launches:* `claude --input-format stream-json --output-format stream-json --print --verbose --plugin-dir .../ynh-agent-.../.claude --allowedTools=Read(/.../ynh-agent-.../**) --permission-mode bypassPermissions --session-id ...`
```bash
ynh agent run \
  --harness local/<pinned-harness> \
  --task "$(cat /tmp/shadow/task-173.txt)" \
  --worktree /tmp/shadow/base \
  --max-turns 15 \
  --emit-jsonl /tmp/shadow/173.jsonl
echo "exit=$?"
```

The worker opens at the pinned harness's permission level, which is `all` when
its manifest declares no `auto_approve`, so it edits and runs commands without
asking; this is why the rig runs in a container. A worker that may not edit (the
level `none`, or a narrower permission mode set by the project at that commit)
makes no change and stops `stuck` (exit `13`) or at its turn cap (`10`). That is
a measurement of nothing, not a failed attempt. See
[The controls a run does not have](agent-loop.md#the-controls-a-run-does-not-have)
before choosing a level.

**Nothing merges.** `--auto-commit` is opt-in, so never-merging is already the
default — there is no flag to remember and no mistake to make. The loop leaves
its work in the worktree as uncommitted changes.

Record the exit code with the result. A run that ended at `10` (turn cap) is a
different observation from one that ended at `0`, and lumping them together
hides the shape of the failure. See the [exit code
table](agent-loop.md#exit-codes).

## Compare

```bash
git -C /tmp/shadow/base diff > /tmp/shadow/agent-173.patch
git show "$FIX" > /tmp/shadow/human-173.patch
```

Now the important instruction: **a diff against the human fix is not a score.**

Different valid fixes exist. The human patch is one correct answer, not the
definition of correctness. An agent patch that shares no lines with it may be
equally right; one that matches it closely may still be wrong, because it
matched the shape and missed the condition.

Compare behaviour, not text. The `before.json` capture and the sensor verdict
after the run are the objective part. The rest is judgement, which is why the
next step is a human one.

## Grade blind

Grade against a fixed rubric, without knowing which patch came from where:

| Grade | Meaning |
|-------|---------|
| **Equivalent** | Fixes the same defect by substantially the same means |
| **Different, valid** | Fixes the defect by other means. Counts as success |
| **Superficial** | Silences the sensor without addressing the defect |
| **Wrong** | Changes behaviour incorrectly |
| **Does not build** | Fails to compile or run |

`y` is (equivalent + different-valid) ÷ all attempts. **Superficial is the grade
that matters most**, because it is the one an automated comparison cannot catch
and the one a factory produces under pressure. A patch that deletes the failing
assertion passes the gate.

Blind grading is not ceremony. The grader who knows which patch is the machine's
grades it differently, in both directions.

## Read the result honestly

Five things inflate the number. Every one of them makes a factory look better
than it is.

**Selection bias.** Historical fixes are the ones somebody chose to fix, which
skews toward tractable. The hard problems were deferred and never became
commits. Treat any shadow-mode yield as an **upper bound**.

**Training contamination.** If the repository is public and the fix predates the
model's training cutoff, the model may have memorised it. Split the sample at
the cutoff date and report both halves. A large gap between them is the
finding — it means you measured recall, not repair.

**Toolchain drift.** [Pin the harness, do not inherit it](#pin-the-harness-do-not-inherit-it) is the version of this you can see. The subtler one:
a linter minor version landing midway through a long run silently splits the
sample. Pin the whole run — harness, linter versions, container image — and
record what you pinned alongside the result.

**Sample size.** Twenty attempts at 60% is `12/20`, and its 95% confidence
interval runs roughly 36–81%. That is not "60% yield", it is "somewhere between
a third and four fifths". State the interval, not the point estimate.

**Repository sampling.** A result drawn from two repositories measures those two
repositories. Report per-repository as well as pooled — a pooled number hides
the case where one repository carries the whole result.

## Aggregate

The loop reads the fixes to sample from `/tmp/shadow/candidates.txt`, one hash
per line, and each fix's task from `/tmp/shadow/task-<hash>.txt`. For the one
fix followed so far:

```bash
echo 8382382 > /tmp/shadow/candidates.txt
cp /tmp/shadow/task-173.txt /tmp/shadow/task-8382382.txt
```

Each historical tree gets its own worktree, and `--cwd` points the "before"
check at it:

*This launches:* `claude --input-format stream-json --output-format stream-json --print --verbose --plugin-dir .../ynh-agent-.../.claude --allowedTools=Read(/.../ynh-agent-.../**) --permission-mode bypassPermissions --session-id ...`
```bash
for FIX in $(cat /tmp/shadow/candidates.txt); do
  W=/tmp/shadow/$FIX
  git worktree add -q --detach "$W" "$FIX^"
  ynh check local/<pinned-harness> --cwd "$W" --format json > "$W.before.json"
  ynh agent run --harness local/<pinned-harness> \
      --task "$(cat /tmp/shadow/task-$FIX.txt)" \
      --worktree "$W" --max-turns 15 --emit-jsonl "$W.jsonl"
  echo "$FIX exit=$?" >> /tmp/shadow/results.txt
  git -C "$W" diff > "$W.patch"
done
```

Clean up when finished. Remove every worktree the rig added, the base state from
[Build the base state](#build-the-base-state) included, then the scratch directory.
Run it from your own checkout, the one the worktrees were added to; `cd -`
returns there from the base state:

```bash
cd -
git worktree remove --force /tmp/shadow/base
for FIX in $(cat /tmp/shadow/candidates.txt); do
  git worktree remove --force "/tmp/shadow/$FIX"
done
cd /
rm -rf /tmp/shadow
```

`local/ynh-guide` was uninstalled when it had made its point, and the pinned
harness is yours to keep, so nothing else is left installed. The practice
harness has nothing left to pin for, so if you built it, uninstall it:

```bash
ynh uninstall local/shadow-pin
```

That loop is the whole rig. What it produces is a defensible `y`, its confidence
interval, and a pile of graded patches. Compare `y` against the `y* = r/h` you
[measured](../factory-pattern.md#the-economics-as-a-method) and you have an
evidence-based answer to whether the factory is worth running — before anything
is merged and before anyone's time is committed.

A by-product worth keeping: every graded attempt is a labelled example. If you
later want a judge model, you built its evaluation set as a side effect rather
than as a project.

## Summary

- Shadow mode measures yield against fixes whose answer is already in history.
- **Pick the sensor before the sample.** A check that gates CI has no failing
  states in history after it landed, and squash merging removes the rest. An
  empty corpus is usually that, not blind sensors.
- Reconstruct the task from what was known *then*; the fix message leaks the
  answer.
- Pin one harness across the whole sample. The historical harness is usually not
  fit for the job, and often does not exist.
- Nothing merges: `--auto-commit` is opt-in.
- A diff against the human fix is not a score. Grade blind, against a rubric,
  and watch for *superficial*.
- Report the confidence interval and the per-repository split. Treat the number
  as an upper bound.

## Next

[Your First Delegation](first-delegation.md) — install a harness with a delegate, accept both in one step, and narrow what the delegate may do.
