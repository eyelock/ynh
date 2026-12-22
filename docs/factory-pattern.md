# The Factory Pattern

A **factory** here is a narrow, governed pipeline that proposes changes for one
class of task where done-ness is decidable by a command.

It is not a general-purpose autonomous developer, and the distance between those
two ideas is the whole subject of this page. The word carries baggage — it is
worth saying plainly what is being claimed and what is not, before anything
else.

This page is about *whether* to build one and *how to know if it is working*.
For the mechanics, see [Sensors](sensors.md), [Gating with `ynh check`](tutorial/check.md)
and the [Agent Loop](agent.md).

## What a Factory Is Here

Three layers stack up, and only the middle one is a tool you can install.

<svg viewBox="0 0 720 288" role="img" aria-label="Three-layer stack: an acceptance layer that is specific to your repositories, a harness layer that ynh provides, and a runtime layer that provides containment">
<g font-family="IBM Plex Mono, monospace" font-size="10.5" fill="currentColor">

<rect x="14" y="26" width="560" height="66" fill="none" stroke="currentColor" stroke-width="2"/>
<text x="30" y="48" font-size="11.5" font-weight="600">ACCEPTANCE</text>
<text x="30" y="66" font-size="10" opacity=".8">sensor contract &middot; baseline ratchet &middot; the gate &middot; evidence bundle</text>
<text x="30" y="82" font-size="10" opacity=".8">what &ldquo;done&rdquo; means <tspan font-weight="600">in your repositories</tspan></text>
<rect x="586" y="26" width="120" height="66" fill="none" stroke="var(--ynh-external, #93372c)" stroke-width="1.5"/>
<text x="646" y="52" text-anchor="middle" font-size="10.5" font-weight="600" fill="var(--ynh-external, #93372c)">YOURS</text>
<text x="646" y="70" text-anchor="middle" font-size="9" fill="var(--ynh-external, #93372c)" opacity=".85">necessarily</text>

<rect x="14" y="104" width="560" height="66" fill="none" stroke="currentColor" stroke-width="2"/>
<text x="30" y="126" font-size="11.5" font-weight="600">HARNESS</text>
<text x="30" y="144" font-size="10" opacity=".8">guides &middot; focus &middot; profiles &middot; MCP config &middot; distribution &middot; pinning &middot; provenance</text>
<text x="30" y="160" font-size="10" opacity=".8">one definition, many repositories, every supported vendor</text>
<rect x="586" y="104" width="120" height="66" fill="none" stroke="var(--ynh-owns, #1d5a66)" stroke-width="1.5"/>
<text x="646" y="130" text-anchor="middle" font-size="10.5" font-weight="600" fill="var(--ynh-owns, #1d5a66)">ynh</text>
<text x="646" y="148" text-anchor="middle" font-size="9" fill="var(--ynh-owns, #1d5a66)" opacity=".85">this tool</text>

<rect x="14" y="182" width="560" height="76" fill="none" stroke="currentColor" stroke-width="2" opacity=".55"/>
<text x="30" y="204" font-size="11.5" font-weight="600" opacity=".75">RUNTIME</text>
<text x="30" y="222" font-size="10" opacity=".7">model &middot; execution &middot; sandbox &middot; egress &middot; credential scoping</text>
<text x="30" y="238" font-size="10" opacity=".7">queue &middot; scheduling &middot; audit log</text>
<text x="30" y="252" font-size="9.5" opacity=".6">containment is the runtime&rsquo;s, never ynh&rsquo;s &mdash; whoever the runtime is</text>
<rect x="586" y="182" width="120" height="76" fill="none" stroke="currentColor" stroke-dasharray="4 3"/>
<text x="646" y="216" text-anchor="middle" font-size="10.5" font-weight="600">THE OPERATOR&rsquo;S</text>
<text x="646" y="234" text-anchor="middle" font-size="9" opacity=".75">vendor CLI, CI,</text>
<text x="646" y="247" text-anchor="middle" font-size="9" opacity=".75">or a container</text>
</g></svg>

The acceptance layer is the one nobody can hand you. What "done" means in your
repositories is a statement about your code, your debt and your risk appetite,
and it has to be written down locally before any of the rest is worth running.
ynh exists to make that statement declarable, portable and executable; it does
not supply its content.

## The Economics, as a Method

A factory does not remove work from the queue. It removes some fraction of it
and adds a review pass to everything that remains. Whether that trade is worth
making is arithmetic, and you can do it before writing a single sensor.

Let:

- **`h`** — hours to do the work by hand
- **`r`** — hours to review one agent-proposed attempt
- **`y`** — yield, the fraction of attempts that are actually mergeable

Running the factory is worth it when the expected cost is lower than doing it by
hand:

```
r + (1 − y)·h  <  h
```

which reduces to a single break-even yield:

```
y* = r / h
```

Below `y*` you are paying review time for work you then do again anyway.

**Measuring your own inputs.** The equation is general; the numbers never are.

- **`h`** — time a sample of the same task class done by hand. Not estimated,
  timed.
- **`r`** — time reviews of agent-proposed changes honestly, and include the
  attempts you rejected. A review that ends in "no" still cost its full price.
  This is the input most often understated.
- **`y`** — measure it before trusting it, against work whose correct answer is
  already known. That is what [shadow mode](tutorial/shadow-mode.md) is for.

**A worked example — the numbers below are invented, and yours will differ.**
Say a task takes `h = 4` hours by hand, and reviewing one attempt takes
`r = 30` minutes. Then `y* = 0.5 / 4 = 12.5%`. Roughly one attempt in eight has
to be mergeable just to break even. If review instead takes two hours because
the change is sprawling and the evidence is thin, `y*` jumps to 50% — the same
factory, four times harder to justify, purely because review got more expensive.

That is the load-bearing conclusion, and it is safe to state in general:
**the economics live in review time, not model cost.** Model spend is the line
item everyone watches and rarely the one that decides the outcome. Halving `r`
moves `y*` as much as doubling model quality.

## What Actually Reduces Review Time

Since `r` dominates, the useful question is what genuinely shrinks it. This is
the most counter-intuitive part of the pattern, because the obvious answers are
wrong.

Most of what an agent can hand a reviewer is **produced by the system under
review**, and is therefore anti-informative:

- **Sensor results reported by the agent.** The artifact under test can
  influence the instrument. A change that edits a linter's configuration
  alongside the code it lints has adjusted its own examiner.
- **A model's verdict on its own work.** Confidence is not evidence, and it is
  uncorrelated with correctness in exactly the cases that matter.
- **The trajectory.** Thousands of lines of reasoning. Read it and review time
  rises; skip it and it saved nothing. Either way it did not help.

What does work is a **reproducible negative**: a check that demonstrably failed
before the change and demonstrably passes after, produced by a pinned tool
outside the agent's write path. A reviewer verifies it in seconds without
trusting anything the agent said — they re-run it.

Three properties make it trustworthy, and all three are required:

1. **Pinned** — the tool and its version are fixed, so the before and after are
   comparable.
2. **Outside the write path** — the agent cannot modify the checker, its
   configuration, or the baseline it is judged against.
3. **Both ends observed** — a passing check alone proves nothing. The failure
   before the change is what makes the pass meaningful.

This is why the [baseline ratchet](harness-engineering.md#sensor-gate-ratchet-loop)
is refused to the agent: `--update-baseline` is rejected inside an agent run.
An agent that can rewrite the record of what counts as failure can manufacture
its own reproducible negative.

It also turns into a selection criterion. A task that cannot produce a
reproducible negative cannot produce cheap review, and cheap review is the whole
economic case.

## Choosing What to Automate

Domain is the wrong axis. "Automate the security work" and "automate the test
work" are not decisions that predict anything. Two properties do:

- **Is done-ness decidable by a command?** Can a machine, with no judgement,
  say yes or no?
- **How far does one bad merge travel?** If a mistake gets through, what is the
  blast radius?

Only tasks that are decidable **and** low blast radius are viable. Both, not
either.

<svg viewBox="0 0 720 396" role="img" aria-label="Candidate factories plotted against decidability of done-ness and blast radius of one bad merge, showing which are viable">
<g font-family="IBM Plex Mono, monospace" font-size="10.5" fill="currentColor">
<line x1="96" y1="326" x2="676" y2="326" stroke="currentColor" opacity=".5"/>
<line x1="96" y1="40" x2="96" y2="326" stroke="currentColor" opacity=".5"/>
<text x="386" y="362" text-anchor="middle" font-size="11" font-weight="600">DONE-NESS  &rarr;  decidable by a command</text>
<text x="30" y="183" font-size="11" font-weight="600" transform="rotate(-90 30 183)" text-anchor="middle">BLAST RADIUS  &rarr;  small</text>
<text x="112" y="344" font-size="9" opacity=".6">needs judgement</text>
<text x="664" y="344" font-size="9" opacity=".6" text-anchor="end">exit code</text>
<text x="80" y="320" font-size="9" opacity=".6" text-anchor="end" transform="rotate(-90 80 320)">incident-grade</text>

<rect x="96" y="184" width="290" height="142" fill="var(--ynh-external, #93372c)" opacity=".07"/>
<rect x="386" y="40" width="290" height="144" fill="var(--ynh-owns, #1d5a66)" opacity=".09"/>
<text x="241" y="204" text-anchor="middle" font-size="9.5" font-weight="600" fill="var(--ynh-external, #93372c)" opacity=".9">DO NOT BUILD</text>
<text x="531" y="60" text-anchor="middle" font-size="9.5" font-weight="600" fill="var(--ynh-owns, #1d5a66)">VIABLE</text>

<circle cx="600" cy="94" r="5" fill="var(--ynh-owns, #1d5a66)"/>
<text x="612" y="92" font-size="10.5" font-weight="600">Lint-debt paydown</text>
<text x="612" y="105" font-size="9" opacity=".7">linter exit code &middot; worst case is a lint regression</text>
<circle cx="556" cy="136" r="5" fill="var(--ynh-owns, #1d5a66)"/>
<text x="568" y="134" font-size="10.5" font-weight="600">Doc / comment drift</text>
<text x="568" y="147" font-size="9" opacity=".7">no runtime effect at all</text>
<circle cx="494" cy="168" r="5" fill="var(--ynh-owns, #1d5a66)"/>
<text x="506" y="166" font-size="10.5" font-weight="600">Codemod / migration</text>
<text x="506" y="179" font-size="9" opacity=".7">build + tests green &middot; mechanical</text>

<circle cx="470" cy="216" r="5" fill="var(--ynh-caution, #8f6714)"/>
<text x="482" y="214" font-size="10.5" font-weight="600">Test coverage uplift</text>
<text x="482" y="227" font-size="9" opacity=".7">coverage-threshold gaming is a known red flag</text>
<circle cx="430" cy="258" r="5" fill="var(--ynh-external, #93372c)"/>
<text x="442" y="256" font-size="10.5" font-weight="600">Dependency bumps</text>
<text x="442" y="269" font-size="9" opacity=".7">supply-chain radius &middot; unreviewable lockfiles</text>

<circle cx="300" cy="118" r="5" fill="var(--ynh-caution, #8f6714)"/>
<text x="312" y="116" font-size="10.5" font-weight="600">Flaky-test quarantine</text>
<text x="312" y="129" font-size="9" opacity=".7">root cause needs judgement</text>
<circle cx="214" cy="266" r="5" fill="var(--ynh-external, #93372c)"/>
<text x="226" y="264" font-size="10.5" font-weight="600">Vulnerability remediation</text>
<text x="226" y="277" font-size="9" opacity=".7">a plausible patch can close a finding that is still live</text>
<circle cx="150" cy="302" r="5" fill="var(--ynh-external, #93372c)"/>
<text x="162" y="300" font-size="10.5" font-weight="600">Credential rotation</text>
<text x="162" y="313" font-size="9" opacity=".7">effects outside git &middot; irreversible</text>
</g></svg>

**Viable, and dull on purpose.** Lint-debt paydown: the linter's exit code is
the oracle, and the worst outcome of a bad merge is a lint regression. Doc and
comment drift: no runtime effect whatsoever. Mechanical codemods: the build and
the test suite decide, and the change is structurally repetitive.

**Not viable, with reasons.** Coverage uplift looks decidable — coverage is a
number — but the number is gameable, and tests written to move it are a known
failure mode rather than a hypothetical one. Dependency bumps fail on radius:
the diff is a lockfile no reviewer reads line by line, and the supply chain is
an active attack surface [3][4]. Anything incident-grade fails on blast radius
no matter how decidable it looks.

**The uncomfortable part.** The tasks teams most want to automate first —
security fixes, credential rotation — usually fail *both* axes. Security
remediation is not decidable by a command: a patch that satisfies the scanner
can leave the vulnerability reachable, so the check says yes while the finding
is still live [5][6]. And it is maximum blast radius by construction, because
it is what you reach for under time pressure. Credential rotation is worse
still: its effects land outside version control and cannot be reverted with a
revert [7].

Start with the boring end. The value of the first factory is not the work it
does; it is the measurement it produces.

## An Adoption Ladder

Each rung ends in a measurement rather than a date. A rung is complete when you
can show the number, not when the calendar says so.

1. **Declare sensors and gate on them.** Get [`ynh check`](tutorial/check.md)
   running with explicit `tolerance` and a pipeline that branches on its exit
   code. *Measurement: the gate runs on every change and its verdict is
   trusted.*
2. **Take a baseline.** Record the debt that already exists so the gate becomes
   reachable on a real repository. *Measurement: a clean run on unchanged code.*
3. **Measure before trusting.** Run [shadow mode](tutorial/shadow-mode.md)
   against your own history. *Measurement: an observed `y`, with its confidence
   interval stated.*
4. **Run the loop propose-only.** [`ynh agent run`](tutorial/agent-loop.md)
   without `--auto-commit`, output routed to code owners as a proposal. Never
   auto-merge. *Measurement: an observed `r` from real reviews.*
5. **Widen only on evidence.** A second task class is justified by the first
   one's numbers, not by its promise.

Rungs three and four are the ones under pressure to skip. They are the two that
produce the only numbers that matter.

## Stop Conditions

Write these down **before** starting, in a place that requires deliberate effort
to change. Fix five things:

- A **yield floor** below which the effort stops
- A **review-time ceiling** above which the evidence bundle is not working
- An **escaped-defect limit** — issues that reached production through the
  factory
- A **rubber-stamping detector** — review durations trending toward zero mean
  the reviews stopped happening, not that quality improved
- A **queue-divergence auto-pause** — proposals accumulating faster than they
  are reviewed

The thresholds are yours. They derive from your cost base and publishing
somebody else's would be worse than useless.

Why write them first? Because **they are renegotiated under pressure by people
who want the programme to succeed.** Not by cynics or saboteurs — by its
advocates, in good faith, at the exact moment the evidence turns against it.
A number agreed in advance is the only thing that survives that conversation.

## Governance

Everything above measures whether a factory works. This is what makes a change
it produced defensible later, when whoever merged it has moved on and somebody
is asking how it got in.

Four things to settle before the first merge. The practices transfer; the policy
does not — who may sign, and how long you keep a trajectory, are yours. **This
is not compliance guidance**: ynh produces evidence, and whether that evidence
is sufficient is your determination.

### 1. Put attribution in the commit message

```
Co-Authored-By: <backend/model>
YNH-Session: 9f2c4b7a1e03d5c8
```

In the message, not the pull request. A squash merge keeps the message and
discards the thread, so a trailer survives and a comment does not.

The session id comes from `session_id` in the run result, and the trailer is
written by whatever opens the pull request — your CI job or the script that
raises it. ynh does not add it. Note in particular what does *not* do this job:
`--auto-commit` writes `agent: turn N` per turn, a working commit inside the run
rather than attribution, and it disappears in the squash like everything else on
the branch.

Without a trailer you cannot answer *which of these defects came from the
factory*, which makes the escaped-defect limit in
[§Stop Conditions](#stop-conditions) unenforceable. Choose the mechanism before
the first merge, not after the first incident.

### 2. A named person approves the merge

The tool proposes; approving is a human act outside it — that is
[§Where ynh Stops](#where-ynh-stops) restated at the level of who signs. *The
agent did it* is not an answer to who approved a change [10].

This is what the rubber-stamping detector is watching: in the record, sign-off
that has gone reflexive looks identical to sign-off that never happened.

### 3. Capture the run result

```bash
ynh agent run --harness local/demo --focus tidy --format json > run.json
```

One object per run, and the only evidence here the agent did not narrate —
[§What Actually Reduces Review Time](#what-actually-reduces-review-time) rejects
the rest:

| Field | Answers |
|---|---|
| `exit_code`, `reason`, `converged` | how the run ended, and why |
| `budgets`, `budget_sources`, `consumed` | what stopped it, and whether a human chose that cap |
| `harness.sha`, `base_commit`, `image_digest` | what it ran against, so it can be repeated |
| `sensors`, `changed_files` | what the gate saw, and what moved |

Declare [`version_command`](sensors.md#version-command-which-tool-produced-this)
on your sensors, or the record cannot say *which* linter passed. Then declare a
[`reference`](sensors.md#reference-proving-a-sensor-still-observes) and run
`ynh check --calibrate`, which reports per sensor whether it is `calibrated`,
`failed`, `uncalibrated` or `error`. A version says which instrument ran;
calibration says it still fires. *The gate was green* and *the gate was green
and the linter was proven to still detect* are different claims, and only the
second survives a sensor that has quietly stopped examining anything.

A run that alters what it is judged against fails rather than passes, which
makes the baseline tamper-evident.

One thing this does not contain is any assurance the run was
[contained](harness-engineering.md#ynh-does-not-own-containment) while it
happened. A well-behaved run and a run that could not misbehave are separate
claims, and only the first is in the box.

### 4. Write down two decisions before you need them

**Do you tell downstream consumers?** If you publish a library or run a service,
are they told a change was agent-authored? For: it is material to anyone
deciding how far to trust a dependency, and finding out later costs more.
Against: it singles out one authorship route when the obligation that matters —
correct, reviewed, owned — is identical either way. The field has not settled
this. Decide, record why, revisit it.

**How long do you keep trajectories?** They can hold credentials, customer data
and source. ynh redacts secret values it knows and does not pass your
environment to the worker [4], but it is not a sanitiser — it cannot redact a
token fetched mid-run or a customer record read from a database, having never
seen them. Read a real one from your own harness, then pick a period: longer
answers more questions later and is a larger thing to be holding when something
goes wrong.

## What Pinning Means Here

Pinning is per include, and it is only as strong as the `ref` you write:

| `ref` of an include | State | What `ynh update` does |
|---|---|---|
| a full 40-character commit SHA | **pinned** | stays on that commit |
| a branch name, or no `ref` | **floating** | follows the branch (or the remote's default branch) to its new tip |
| a tag | **floating** | re-resolves the tag, which a publisher can move |
| a short SHA, such as `abc1234` | **floating** (not pinned) | `ynh info` says so; `ynh install` refuses it with a message naming the fix: use the full 40-character SHA (`git rev-parse <short>`) |

`ynh info` shows each include as `pinned` or `floating` (a short SHA shows `floating: short SHA is not pinned, use the full 40 characters`), and `ynh info --format json`
carries the same as `is_pinned` on each include. There is no lock file: the
installed SHA that `installed.json` records is a record of what was fetched, not
a constraint on the next update. If a factory needs a reproducible harness, pin
every include to a full SHA.

## Where ynh Stops

The [containment doctrine](harness-engineering.md#ynh-does-not-own-containment)
applies with full force here. ynh declares, executes and packages. It does not
enforce containment, and it never claims to.

For a factory this is not a caveat, it is a **prerequisite**. A loop that runs
unattended, proposes changes and touches credentials needs a container and an
egress policy that the operator owns [8]. That is not optional hardening to be
scheduled later: an unattended agent without it is an unattended agent with
your credentials on an open network. `--sandbox` may hand the request to a
sandbox you installed; where a backend cannot honour it, ynh fails rather than
proceeding unsandboxed. A containment control that cannot be applied is an
error, not a warning.

ynh still does not contain or isolate a worker. From v0.18.2,
`ynh agent run --harness` opens the worker at the harness's permission level,
which is `all` unless the manifest declares less, so it acts without prompting
unless you narrow it (`--auto-approve none|edits`, or `auto_approve` in the
manifest). That exists for exactly the runs described above, inside containment
the operator owns (container, egress policy, diff gate, human review). Used
outside such containment, `all` hands an unattended agent your credentials. A
project permission mode narrower than the run's level wins, a vendor refusal
ends the run, and the level is recorded on the trajectory. See
[Permissions](agent.md#permissions-and-auto-approve).

One property is worth relying on when you build the pipeline around it:
**environment parity**. There is no TTY-dependent behaviour, exactly one
CI-conditional branch, and every environment variable is a documented fallback
for an explicit flag. A run is fully described by its arguments — so a failed CI
run reproduces on a laptop by copying the command, and the local reproduction is
the same run, not an approximation of it.

## References

1. Martin Fowler — [Harness engineering for coding agent users](https://martinfowler.com/articles/harness-engineering.html)
2. Thoughtworks — [Technology Radar: techniques](https://www.thoughtworks.com/radar/techniques)
3. Cloud Security Alliance — [Slopsquatting and the AI supply chain](https://labs.cloudsecurityalliance.org/research/csa-research-note-slopsquatting-ai-supply-chain-20260419-csa/)
4. Cloud Security Alliance — [AI coding agent CI prompt injection](https://labs.cloudsecurityalliance.org/research/csa-research-note-ai-coding-agent-ci-prompt-injection-202608/)
5. GitHub — [Responsible use of Copilot Autofix for code scanning](https://docs.github.com/en/code-security/code-scanning/managing-code-scanning-alerts/responsible-use-autofix-code-scanning)
6. Google DeepMind — [CodeMender: an AI agent for code security](https://deepmind.google/blog/introducing-codemender-an-ai-agent-for-code-security/)
7. Oasis Security — [Cloudflare's outage and the need for safer rotations](https://www.oasis.security/blog/dont-look-back-in-anger-how-cloudflares-outage-highlights-the-need-for-safer-rotations)
8. Docker — [How the coding agent sandboxes team uses a fleet of agents](https://www.docker.com/blog/a-virtual-agent-team-at-docker-how-the-coding-agent-sandboxes-team-uses-a-fleet-of-agents-to-ship-faster/)
9. GitClear — [The AI code quality and maintainability gap](https://www.gitclear.com/the_ai_code_quality_maintainability_gap)
10. GitHub — [Agent pull requests are everywhere: how to review them](https://github.blog/ai-and-ml/generative-ai/agent-pull-requests-are-everywhere-heres-how-to-review-them/)
