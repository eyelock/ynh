# Performance

What ynh's commands cost, measured so that the next release can be compared with this one ([ynh #1366](https://github.com/eyelock/ynh/issues/1366)). Reference.

## Method

[`scripts/perf.py`](https://github.com/eyelock/ynh/blob/develop/scripts/perf.py) copies a ynh home into a temporary folder and times commands against the copy. `HOME`, `YNH_HOME`, `YNR_SPOOL` and `TMPDIR` all point into that folder, and the vendor CLI is a stand-in that records when it started and exits.

```bash
python3 scripts/perf.py --bin release=<released ynh> --bin develop=bin/ynh \
    --runs 7 --home ~/.ynh --harness <installed id> --delegator <installed id with delegates> \
    --install <harness folder with remote includes> --ynr "$(command -v ynr)"
```

- Binaries are run in turn, so a change in the machine's load falls on both.
- The figures below are from 7 runs after the first; 3 for `install`, `update` and `--check-updates`. The telemetry table is from a separate pass of the script's telemetry cases alone, with 9 (the default).
- **Warm** is the median of the runs after the first. **Cold** is the first run of a freshly copied binary, a run with the harness's snapshot removed, or an install into an empty home. The operating system's file cache is not dropped.
- Child processes are counted in one extra run, with `git` and `ps` wrapped. That run is not timed.
- `install`, `update` and `--check-updates` reach GitHub, so their figures include the network.

## What was measured

| | |
|---|---|
| Date | 2026-12-24 |
| Binaries | v0.19.2 (the released `darwin_arm64` archive) and `develop` 7593083f |
| Machine | Apple M2, 8 CPUs, 16 GB, macOS 27.3.1, in use (one-minute load average 2 to 15) |
| Home | 40 installed harnesses, 111,748 files in the cache, 3,573 presence records (76 not marked ended), 3,089 delegation records |
| Harness A | 7 includes, no delegates |
| Harness B | 4 includes, 10 delegates |
| Empty harness | a folder whose manifest has a name, a version and a vendor |

Times are medians, v0.19.2 then `develop`. The two do not differ by more than the noise in any case below.

## Commands

| Command | v0.19.2 | develop | Child processes |
|---|---|---|---|
| `ynh version`, `help`, `vendors` | 10 ms | 10 ms | none |
| the same, first run of a new binary | 0.4 to 0.5 s | 0.5 s | none |
| `ynh ls` | 22 ms | 21 ms | none |
| `ynh ps` | **0.57 s** | **0.52 s** | 152 `ps`. [Since changed](#listing-since-it-starts-no-ps) |
| `ynh info` (harness A) | **0.25 s** | **0.25 s** | 19 `git`, of which 2 reach the network. [Since changed](#info-since-it-only-reads) |
| `ynh install`, empty cache | **9.0 s** | **9.1 s** | 65 `git`, 9 network |
| `ynh install`, everything cached | **7.3 s** | **7.3 s** | 70 `git`, 10 network |
| `ynh update`, nothing new | **16 s** | **16 s** | 247 `git`, 18 network. [Since changed](#update-since-it-fetches-each-remote-once) |
| `ynh ls --format json --check-updates` | **9.1 s** | **9.0 s** | 194 `git ls-remote`, 8 at a time. [Since changed](#checking-updates-since-each-remote-is-asked-once) |
| `ynh info --format json --check-updates` (harness A) | 0.83 s | 0.84 s | 26 `git`, 9 network |

### `info` since it only reads

Timed again on 2026-12-25 with the same script, machine and harness A, after `info` stopped refreshing the cached clone of the harness's own repository ([ynh #1401](https://github.com/eyelock/ynh/issues/1401)). The home had 114,881 files in the cache and 3,173 delegation records; the one-minute load average was about 4. Times are medians of 9 runs.

| `ynh info` (harness A) | Time | Child processes |
|---|---|---|
| `develop` 47df06ae, before | 356 ms | 19 `git`, of which 2 are a `fetch` and an `ls-remote` |
| after | **272 ms** | 15 `git`, no `fetch`, `ls-remote` or `clone` |

When the own repository has a commit the cache does not hold, `info` reads it from a temporary clone of that local repository and removes it: 15 `git`, one of them the `clone`, and 0.63 s for harness A in a separate measurement (median of 7 runs, load about 4). This lasts until a run or `ynh update` refreshes the cache. `info --check-updates` was not timed again.

### Listing since it starts no `ps`

Timed on 2026-12-26 with the same script, after macOS began reading a process's start time from the kernel (`sysctl kern.proc.pid`) instead of running `ps` ([ynh #1396](https://github.com/eyelock/ynh/issues/1396)). The home had 91 presence records not marked ended (3,774 ended) and 3,312 delegation records; harness A was one with 7 includes and B one with 4 includes and 10 delegates. The machine was busy with other builds (one-minute load average 12 to 62), so compare the two columns with each other and not with the tables above. Times are medians of 7 runs.

| Case | `develop` a8eeb050, before | after | `ps` processes, before and after |
|---|---|---|---|
| `ynh ps` | 3.2 s | 2.2 s | 182, none |
| `ynh run`, empty harness, to the vendor | 1.7 s | 0.65 s | 184, none |
| `ynh delegate-run start` from B, until it returns | 3.5 s | 2.6 s | 374, 8 |
| the same, until the delegate's vendor starts | 6.3 s | 4.6 s | |

The 8 that remain are for the delegation's own processes, not one for each presence record. Launches of A and B no longer run these `ps` either, but their times moved by less than the noise at this load. Linux already read `/proc`; the BSDs still run `ps`.

### Install with everything cached

A cached install spent most of its time asking remotes for commits it already had ([ynh #1399](https://github.com/eyelock/ynh/issues/1399)). A clone already at the full SHA an include pins is no longer fetched; its working tree is still put back to that commit. The harness's own repository is also fetched once instead of twice.

Timed on 2026-12-26 with the same script and machine, on a harness with 7 includes (6 remote ones at a full SHA, and its own repository), installed into an otherwise empty home. Other work was running: the one-minute load average was 22 to 27, so compare the two columns with each other, not with the table above. Times are medians of 3 runs after the first.

| `ynh install` | `develop` a8eeb050 | after | `git` commands, network (before, after) |
|---|---|---|---|
| everything cached | 11.2 s | **2.7 s** | 68, 10 and 50, 2 |
| empty cache | 13.1 s | 13.5 s | 63, 9 and 57, 7 |

The script counts any `fetch`, `ls-remote` or `clone` as network. The 2 left in the cached case are a `fetch` and an `ls-remote` of the harness's own repository, which is on disk.

Where the time went, from one traced run of `develop` with each `git` call timed: the 6 fetches of pinned commits took 7.5 s of the 11.2 s spent in `git`, one after another. After the change a traced run spent 1.5 s in `git`, mostly `clean` and `rev-parse`; the repeated `rev-parse` questions were [ynh #1395](https://github.com/eyelock/ynh/issues/1395), [since changed](#launch-since-each-git-question-is-asked-once). A branch, a tag or no ref can move, so those are still fetched.

### `update` since it fetches each remote once

Measured on 2026-12-26 on the same machine with harness A, after `update` stopped fetching a source again on each walk of the harness's sources ([ynh #1398](https://github.com/eyelock/ynh/issues/1398)). The machine was far busier than for the figures above (one-minute load average 35 to 63), so compare the two rows with each other, not with the table. Times are medians of 9 alternating runs after the first; the child processes are from a run of `scripts/perf.py`.

| `ynh update` (harness A), nothing new | Time | Child processes |
|---|---|---|
| `develop` a8eeb050, before | 32 s (25 to 44) | 247 `git`, 18 network |
| after | **20 s** (18 to 37) | 201 `git`, **8 network** |

The remaining calls still run one after another.

### Checking updates since each remote is asked once

The `--check-updates` rows, measured on 2026-12-26 with the cases of `scripts/perf.py`, `develop` a8eeb050 and the change for [ynh #1400](https://github.com/eyelock/ynh/issues/1400) in turn, 5 runs after the first. The machine was busy (one-minute load average 29 to 57) and the home has changed since the table above (39 harnesses), so compare the two rows with each other, not with that table. Harness A has 7 includes.

| Command | `develop` a8eeb050 | after | `git ls-remote` |
|---|---|---|---|
| `ynh ls --format json --check-updates` | 12.0 s | **2.7 s** | 202 before, 20 after (one for each distinct command) |
| `ynh info --format json --check-updates` (harness A) | 1.45 s | 1.49 s | 7 network calls, both |

### Listing since finished records are kept apart

Timed on 2026-12-26 with `scripts/perf.py` (7 runs after the first), after a listing stopped opening the records of ended sessions and finished delegations ([ynh #1397](https://github.com/eyelock/ynh/issues/1397)). The home had 39 installed harnesses, 129,129 files in the cache, 3,866 ended presence records (79 not marked ended) and 3,378 delegation records; the one-minute load average was 7 to 8. Times are medians.

| Case | `develop` 8e645372, before | after |
|---|---|---|
| `ynh ps` | 243 ms | **19 ms** |
| `ynh run`, empty harness, to the vendor | 169 ms | **39 ms** |
| `ynh ps`, first run on a home an earlier ynh wrote | 1.4 s | 1.7 s |

The first listing moves the ended records and indexes the open delegations, once. What a listing still grows with is the records not marked ended (dead sessions among them) and the delegations not yet final.

## Launch

Time from starting `ynh run` to the vendor CLI starting.

| Harness | v0.19.2 | develop | Child processes |
|---|---|---|---|
| empty, in an empty home (timed outside the script) | 66 ms | 71 ms | |
| empty, in the home above | **0.54 s** | **0.54 s** | 154 `ps`, 4 `git` |
| A | **2.3 s** | **2.3 s** | 154 `ps`, 161 `git` |
| A, snapshot removed | **2.6 s** | **2.9 s** | the same |
| B | **12.6 s** | **13.0 s** | 154 `ps`, 970 `git` |
| `ynh delegate-run start` from B, until it returns | **1.9 s** | **1.8 s** | 309 `ps`, 211 `git` |
| the same, until the delegate's vendor starts | **3.8 s** | **3.6 s** | |

### Launch since each `git` question is asked once

Timed again on 2026-12-26 on the same machine and harnesses, after a run began to remember what `git` answered ([ynh #1395](https://github.com/eyelock/ynh/issues/1395)). The home had 39 installed harnesses, 128,366 files in the cache, 3,878 presence records (84 not marked ended) and 3,323 delegation records; the one-minute load average was 4 to 6. Both binaries were run in turn by `scripts/perf.py`'s cases for these commands, 7 runs after the first. Times are medians to the vendor CLI starting.

| Case | `develop` a8eeb050 | after | `git` commands |
|---|---|---|---|
| empty, in the home above | 539 ms | 508 ms | 4, then 1 |
| A | **4.0 s** | **2.5 s** | 161, then 18 |
| A, snapshot removed | **3.8 s** | **2.4 s** | 161, then 18 |
| B | **13.5 s** | **4.2 s** | 956, then 24 |
| `ynh delegate-run start` from B, until it returns | **1.9 s** | **1.1 s** | 211, then 28 |
| the same, until the delegate's vendor starts | **3.9 s** | **2.1 s** | |

A and B each run 2 network commands, and `delegate-run start` 4, before and after. In a separate trace of A's and B's launches, the one command still run twice was `rev-parse HEAD` in the cached clone of the own repository, asked before and after that clone is fetched.

## Session hooks

ynh declares no session-start or session-end hook of its own. It does change how some vendors run a harness's `on_session_start` hook ([how its output reaches the model](hooks.md#on-session-start-output-becomes-model-context)):

| Vendor | Who runs the command | What ynh adds to its time |
|---|---|---|
| Claude Code, Codex | the vendor, with no wrapper | nothing |
| Copilot CLI, Cursor | the vendor, through a `sh` and `awk` wrapper that ynh generates | about 18 ms |
| OpenCode | ynh, before launch, so the whole of the hook's time is added to the launch | not timed |

The wrapper figure is for a command that prints one line: 4 ms run as `sh -c "<command>"` and 22 ms run as `sh hooks/ynh-session-context.sh additionalContext "<command>"`. These are medians of 50 runs, the same in three passes, on the machine above at a load average of 4, timed outside the script. The wrapper is the same in v0.19.2 and `develop`.

No harness's own hook commands were timed, on any vendor, at session start or session end.

The hooks ynh does add to a run each take about 10 ms: `inbox-hook` (`before_prompt`, `on_stop`), `stop-hook` and `permission-check`. They were timed with nothing waiting for them. `inbox-hook before_prompt` read 21 to 25 ms in the timed pass and 10 ms in two others.

## Telemetry

Time to the vendor starting, measured with the three settings in turn (load average about 3 to 4).

| Setting | Empty harness, v0.19.2 / develop | Harness A, v0.19.2 / develop |
|---|---|---|
| `OTEL_SDK_DISABLED=true` | 434 / 456 ms | 1901 / 1945 ms |
| spans written to the spool | 445 / 477 ms | 1914 / 1954 ms |
| spool, and the relay (`YNH_TELEMETRY_RELAY=1`) | 476 / 515 ms | 1945 / 2006 ms |

Writing to the spool adds 10 to 20 ms to a launch, and the relay a further 30 to 50 ms.

## Where the time goes

- **One `ps` for each record not marked ended, twice over** (2026-12-24; macOS [no longer does](#listing-since-it-starts-no-ps)). Listing sessions asked `ps` for the start time of each recorded process, on systems with no `/proc` (macOS and the BSDs). A session that died without ending its record is asked about every time, and records stay until `ynh reap --history` removes them. `ynh ps`, every `ynh run` (the check for a live session of the same harness) and delegate starts all paid this: an empty harness launched in 66 ms in an empty home and 0.54 s in this one.
- **Old records were read on every listing** (2026-12-24; [since changed](#listing-since-finished-records-are-kept-apart)). Reading the delegation records alone took `ynh ps` from 9 ms to about 120 ms. With the delegation records removed it took about 430 ms, and with both kinds present about 660 ms (`develop`, one measurement outside the script).
- **The same `git` questions, asked again** (2026-12-24; [since changed](#launch-since-each-git-question-is-asked-once)). A launch of harness A ran 161 `git` commands, 17 of them distinct; harness B ran 970, 23 distinct. Most are `git rev-parse --show-toplevel` and `git rev-parse HEAD`. At about 10 ms each they are most of the launch.
- **Remote checks repeated per include.** `ls --check-updates` ran 194 `git ls-remote` commands for 18 distinct ones ([since changed](#checking-updates-since-each-remote-is-asked-once)). `update` of harness A made 18 network calls, 8 of them distinct, one after another. For `update`, [since changed](#update-since-it-fetches-each-remote-once).
- **`info` fetched** (2026-12-24). `ynh info` of harness A fetched and reset one cached include; see [`info` since it only reads](#info-since-it-only-reads).
