#!/usr/bin/env bash
# Vendor parity checks for the harness this repo ships.
#
# ynh's whole promise is that one harness reaches every vendor. Nothing verified
# that. Copilot shipped as a working adapter and every skill still described
# three vendors, because no check ever compared the vendor list against anything.
#
# Nine assertions:
#
#   A. Every vendor `ynh vendors` reports has a row in the vendor-adapters
#      reference index. A new adapter that nobody documented fails here.
#
#   B. Every vendor assembles the same artifact set from this repo's harness,
#      compared after normalising the vendor-specific prefixes away. An adapter
#      that silently drops skills or agents fails here.
#
#   C. The eval sandbox stubs every vendor CLI. An eval once launched the real
#      Cursor CLI because the eval page named `cursor` and the binary is `agent`.
#      Every `cli` that `ynh vendors` reports, and every program the Go source
#      launches by name, must be in the STUBS line of .agents/agents/evals.md,
#      unless it is a local tool an eval may run. A vendor CLI's name is spelled
#      only in its adapter's CLIName, which `ynh vendors` reports as `cli`, so
#      the first list covers every vendor CLI ynh or ynd runs (#524).
#
#   D. Every eval line in docs/tutorial/ (`*This launches:* ...`, the
#      model-output line, `*Replace ...*`) is well formed, a launch or output
#      line sits directly above a bash block, a launch names a stubbed program,
#      and no HTML comment carries an eval directive. run.sh checks the calls.
#
#   E. Every github.com repository a tutorial command names is one the eval
#      serves from a local fixture (scripts/eval-remotes.sh), so its blocks run
#      offline instead of being skipped (#534). A tutorial that reaches a new
#      repository fails here until a fixture exists for it. It also builds the
#      fixtures once, so a broken fixture script fails here too.
#
#   F. Every canonical hook event is mapped, or declared unsupported with a
#      reason, for every vendor (scripts/hook-event-parity.sh). A new event
#      cannot be added to the schema and forgotten on one vendor.
#
#   G. Every vendor declares the flag that grants a workspace folder, or the
#      reason it has none (scripts/workspace-parity.sh). A vendor that cannot
#      warns; it never drops a folder silently.
#
#   H. docs/vendor-parity.md agrees with ynh (scripts/parity-page.sh, #718):
#      a column for every vendor, legend marks only, every limit named, owned
#      and evidenced, every N tracked by an issue, hook and workspace cells
#      that match the adapters, support tiers that match
#      docs/vendor-tiers.md, and no second copy of the table.
#
#   I. Every vendor declares whether it has native subagents
#      (scripts/subagent-parity.sh), the answer a `transport: native`
#      delegate is checked against.
#
# Usage: scripts/vendor-parity.sh [path-to-harness]   (default: repo root)

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HARNESS="${1:-$ROOT}"
YNH="$ROOT/bin/ynh"
YND="$ROOT/bin/ynd"
INDEX="$ROOT/.agents/skills/vendor-adapters/SKILL.md"

for bin in "$YNH" "$YND"; do
	[ -x "$bin" ] || { echo "missing $bin — run 'make build' first" >&2; exit 1; }
done
command -v jq >/dev/null || { echo "jq is required" >&2; exit 1; }

TMP="$(mktemp -d)"
SB=""
# SB is check E's fixture sandbox; remove it however the script ends, but only a path it made.
trap 'rm -rf "$TMP"; case $SB in /tmp/ynh-eval-parity.?*) rm -rf "$SB" ;; esac' EXIT

# `ynh vendors --format json` is the authority on which vendors exist. Reading
# it rather than hardcoding is the entire point: a hardcoded list is what let
# Copilot go undocumented.
"$YNH" vendors --format json > "$TMP/vendors.json"
# Tolerate both a bare array and an enveloped payload.
jq -r 'if type == "array" then . else (.payload // .vendors // .data) end
       | .[] | "\(.name)\t\(.config_dir)"' "$TMP/vendors.json" > "$TMP/vendors.tsv"

VENDOR_COUNT=$(wc -l < "$TMP/vendors.tsv" | tr -d ' ')
[ "$VENDOR_COUNT" -gt 0 ] || { echo "ynh vendors returned nothing" >&2; exit 1; }
echo "Vendors reported by ynh: $VENDOR_COUNT"

fail=0

# --- A. every vendor is documented -----------------------------------------
# Matched on the adapter path (internal/vendor/<name>.go) rather than the
# reference filename, because Claude's reference is anthropic.md — the file name
# is a naming choice, the adapter path is not.
echo
echo "== A. reference coverage =="
while IFS=$'\t' read -r name _; do
	if grep -q "internal/vendor/${name}\.go" "$INDEX"; then
		echo "  ok       $name"
	else
		echo "  MISSING  $name — no row in $(basename "$INDEX") referencing internal/vendor/${name}.go"
		fail=1
	fi
done < "$TMP/vendors.tsv"

# --- B. assembled artifact parity ------------------------------------------
# Normalisation strips what is *supposed* to differ between vendors:
#   <config_dir>/     -> harness/     (.claude/, .codex/, .cursor/, .copilot/)
#   .<vendor>-plugin/ -> plugin/      (manifest dir; copilot nests its own)
#   .mdc              -> .md          (Cursor renders rules natively as .mdc)
#   agents/*.toml     -> agents/*.md  (Codex writes agents as TOML custom agents)
#   the hooks file    -> harness/hooks (hooks/hooks.json on Claude Code and Copilot,
#                        hooks.json on Codex and Cursor, a plugin on OpenCode)
# Top-level instructions files are counted, not name-compared: CLAUDE.md,
# .cursorrules and AGENTS.md are all correct for their vendor.
#
# This repository's own harness includes skills from other Git repositories.
# `make check` promises to need no network, so the default run assembles a copy
# of .agents/ and AGENTS.md with those includes left out. Every artifact this
# repository ships is still compared. A harness named on the command line is
# assembled as it is.
if [ "$HARNESS" = "$ROOT" ]; then
	HARNESS="$TMP/harness"
	mkdir -p "$HARNESS"
	cp -R "$ROOT/.agents" "$ROOT/AGENTS.md" "$HARNESS/"
	jq 'del(.includes[]? | select(has("git")))' "$ROOT/.agents/harness/plugin.json" > "$HARNESS/.agents/harness/plugin.json"
fi
echo
echo "== B. assembled artifact parity =="
while IFS=$'\t' read -r name cfgdir; do
	out="$TMP/out-$name"
	if ! "$YND" preview "$HARNESS" -v "$name" -o "$out" >/dev/null 2>&1; then
		echo "  FAIL     $name — ynd preview failed"
		fail=1
		continue
	fi

	( cd "$out" && find . -type f | sed 's|^\./||' ) | sed \
		-e "s|^${cfgdir}/|harness/|" \
		-e 's|^harness/\.[a-z-]*-plugin/|plugin/|' \
		-e 's|^\.[a-z-]*-plugin/|plugin/|' \
		-e 's|\.mdc$|.md|' \
		-e 's|^\(harness/agents/.*\)\.toml$|\1.md|' \
		-e 's#^harness/hooks/hooks\.json$#harness/hooks#' \
		-e 's#^harness/hooks\.json$#harness/hooks#' \
		-e 's#^harness/plugins/ynh-hooks\.ts$#harness/hooks#' \
		| sort > "$TMP/set-$name.txt"

	# Codex writes a command as a skill (commands/<n>.md -> skills/<n>/SKILL.md)
	# because it reads no command files. Map each command back so the sets
	# compare. The names come from Claude's assembly, which holds every
	# command of the harness and of the harnesses it includes, and are matched
	# as exact strings, not patterns.
	if [ "$name" = codex ]; then
		ref="$TMP/out-commands-ref"
		if [ ! -d "$ref" ]; then
			"$YND" preview "$HARNESS" -v claude -o "$ref" >/dev/null 2>&1 || true
		fi
		find "$ref" -path '*/commands/*.md' -type f 2>/dev/null | sed 's|.*/commands/||; s|\.md$||' | sort > "$TMP/command-names.txt"
		awk -v names="$TMP/command-names.txt" '
			BEGIN { while ((getline n < names) > 0) cmd["harness/skills/" n "/SKILL.md"] = "harness/commands/" n ".md" }
			{ print ($0 in cmd) ? cmd[$0] : $0 }
		' "$TMP/set-$name.txt" | sort > "$TMP/set-$name.tmp"
		mv "$TMP/set-$name.tmp" "$TMP/set-$name.txt"
	fi

	# One instructions file per vendor; its name is legitimately vendor-specific.
	instr=$( ( cd "$out" && find . -maxdepth 1 -type f | wc -l ) | tr -d ' ' )
	grep -v '^harness/\|^plugin/' "$TMP/set-$name.txt" > "$TMP/top-$name.txt" || true
	if [ "$instr" -ne 1 ]; then
		echo "  FAIL     $name — expected exactly 1 top-level instructions file, found $instr"
		fail=1
	fi
	# Compare the artifact tree only; the instructions filename is expected to differ.
	grep '^harness/\|^plugin/' "$TMP/set-$name.txt" > "$TMP/artifacts-$name.txt" || true
	count=$(wc -l < "$TMP/artifacts-$name.txt" | tr -d ' ')

	# Sets that are empty, or that lost their skills, compare equal to each
	# other and pass vacuously. An earlier revision of this script did exactly
	# that when normalisation broke: every vendor collapsed to 0 entries and
	# three of four pairs still reported "ok". Two floors make that impossible.
	if [ "$count" -eq 0 ]; then
		echo "  FAIL     $name — normalised artifact set is empty; normalisation is broken, not the adapter"
		fail=1
	fi
	if ! grep -q '^harness/skills/.*/SKILL\.md$' "$TMP/artifacts-$name.txt"; then
		echo "  FAIL     $name — no harness/skills/*/SKILL.md after normalisation"
		fail=1
	fi

	echo "  $name: $count artifacts, $instr instructions file"
done < "$TMP/vendors.tsv"

# Vendors with no plugin manifest format at all, so plugin/ is absent by
# design rather than dropped. Named here, not inferred from the preview: a
# vendor that broke its manifest would otherwise exempt itself. A vendor listed
# here is still compared on every other artifact. OpenCode 2 has no manifest
# (see the vendor-adapters reference, opencode.md).
NO_MANIFEST_VENDORS="opencode"

REF=$(head -1 "$TMP/vendors.tsv" | cut -f1)
echo
while IFS=$'\t' read -r name _; do
	[ "$name" = "$REF" ] && continue
	want="$TMP/artifacts-$REF.txt"
	case " $NO_MANIFEST_VENDORS " in
	*" $name "*)
		if grep -q '^plugin/' "$TMP/artifacts-$name.txt"; then
			echo "  FAIL     $name: listed as having no manifest, but wrote plugin/ entries"
			fail=1
		fi
		grep -v '^plugin/' "$want" > "$TMP/want-$name.txt" || true
		want="$TMP/want-$name.txt"
		;;
	esac
	if ! diff -u "$want" "$TMP/artifacts-$name.txt" > "$TMP/diff-$name.txt"; then
		echo "  MISMATCH $REF vs $name:"
		sed 's/^/      /' "$TMP/diff-$name.txt"
		fail=1
	else
		echo "  ok       $REF == $name"
	fi
done < "$TMP/vendors.tsv"

# --- C. the eval sandbox stubs every vendor CLI -----------------------------
echo
echo "== C. eval stubs =="
EVALS="$ROOT/.agents/agents/evals.md"
# Programs an eval may run for real: none of them is a vendor CLI or needs a
# network or Docker.
EVAL_LOCAL_TOOLS="git sh bash /bin/sh ps"
stub_lines=$(grep -c '^STUBS="' "$EVALS" || true)
if [ "$stub_lines" -ne 1 ]; then
	echo "  FAIL     $(basename "$EVALS") must have exactly one STUBS=\"...\" line, found $stub_lines"
	fail=1
else
	stubs=" $(sed -n 's/^STUBS="\([^"]*\)".*/\1/p' "$EVALS") "
	jq -r 'if type == "array" then . else (.payload // .vendors // .data) end | .[].cli' \
		"$TMP/vendors.json" | sort -u > "$TMP/clis.txt"
	# Every program the Go source launches or looks up by a literal name.
	grep -rhoE --include='*.go' --exclude='*_test.go' \
		'exec\.(LookPath|Command|CommandContext)\((ctx, )?"[^"]+"' "$ROOT/cmd" "$ROOT/internal" \
		| sed -E 's/.*"([^"]+)"$/\1/' | sort -u > "$TMP/launched.txt"
	while read -r bin; do
		case "$stubs" in *" $bin "*) echo "  ok       $bin (vendor CLI)" ;; *)
			echo "  MISSING  $bin: a vendor CLI, not in STUBS in $(basename "$EVALS")"
			fail=1 ;;
		esac
	done < "$TMP/clis.txt"
	while read -r bin; do
		case " $EVAL_LOCAL_TOOLS " in *" $bin "*) continue ;; esac
		grep -qx "$bin" "$TMP/clis.txt" && continue
		case "$stubs" in *" $bin "*) echo "  ok       $bin" ;; *)
			echo "  MISSING  $bin: launched by ynh or ynd, not in STUBS in $(basename "$EVALS")"
			fail=1 ;;
		esac
	done < "$TMP/launched.txt"
fi

# --- D. tutorial eval lines are well formed -------------------------------
# A tutorial says what each launch hands the vendor in a visible line above the
# block, `*This launches:* `<command>``, and run.sh checks the stub call against
# it. Model-dependent output and reader-supplied values have their own fixed
# lines. A line that drifted off its block, is misspelt, or names a program
# that is not stubbed would be read by nobody, so all three are checked here.
# Nothing the eval reads may be hidden: an HTML comment carrying a directive fails.
echo
echo "== D. tutorial eval lines =="
markers=0
for md in "$ROOT"/docs/tutorial/*.md; do
	out=$(awk -v stubs="${stubs:-}" -v file="$(basename "$md")" '
		function bad(msg) { printf "  BAD      %s:%d: %s\n", file, NR, msg; nbad++ }
		/^```/ { infence = !infence }
		infence && !/^```bash$/ { next }
		/^\*Replace `/ {
			if ($0 !~ /^\*Replace `[^`]+` with .* \(here: `.*`\)\.\*$/) bad("expected *Replace `<from>` with ... (here: `<to>`).*")
			n++; next
		}
		/^\*Your output will differ/ {
			if ($0 != "*Your output will differ: it shows what the model did.*") bad("expected *Your output will differ: it shows what the model did.*")
			n++; pending = NR; next
		}
		/^\*This launches/ {
			if ($0 !~ /^\*This launches:\* `[^`]+`$/) { bad("expected *This launches:* `<command>`"); n++; next }
			m = $0; sub(/^\*This launches:\* `/, "", m); sub(/`$/, "", m); split(m, w, " ")
			if (index(stubs, " " w[1] " ") == 0) bad("launches \"" w[1] "\", which is not in STUBS")
			n++; pending = NR; next
		}
		pending && /^```bash$/ { pending = 0; next }
		pending && /^[[:space:]]*$/ { next }
		pending { bad("line " pending " is not followed by a ```bash block"); pending = 0 }
		END { if (pending) bad("line " pending " is not followed by a ```bash block"); printf "COUNT %d %d\n", n, nbad }
	' "$md")
	printf '%s\n' "$out" | grep -v '^COUNT ' || true
	set -- $(printf '%s\n' "$out" | sed -n 's/^COUNT //p')
	markers=$((markers + $1))
	[ "$2" -eq 0 ] || fail=1
done
hidden=$(grep -rn '<!-- *eval' "$ROOT/docs" "$ROOT/.agents" 2>/dev/null || true)
if [ -n "$hidden" ]; then
	printf '%s\n' "$hidden" | sed "s|^$ROOT/|  HIDDEN   |"
	fail=1
fi
echo "  $markers eval lines checked"

# --- E. tutorial remotes are served by the eval fixtures --------------------
# An eval sandbox points git at local copies of the repositories the tutorials
# fetch (scripts/eval-remotes.sh). A repository named in a tutorial command and
# missing there would be fetched from GitHub: the sandbox refuses that, and the
# block fails or, worse, gets skipped again. Comment lines in a block, and the
# README and manual test plan (which the eval handles itself), are not commands.
echo
echo "== E. tutorial remotes =="
SB=$(mktemp -d /tmp/ynh-eval-parity.XXXXXX)
mkdir -p "$SB/home"
if ! "$ROOT/scripts/eval-remotes.sh" "$SB" > "$TMP/remotes.log" 2>&1; then
	sed 's/^/  /' "$TMP/remotes.log"
	echo "  FAIL     scripts/eval-remotes.sh did not build the fixtures"
	fail=1
fi
sed -n 's|^[[:space:]]*insteadOf = https://github.com/||p' "$SB/remotes/gitconfig" | sort -u > "$TMP/served.txt"
# Named in a tutorial command but never fetched: `ynh include add` on a harness
# directory only edits its manifest, so the repository is a name, not a source.
NEVER_FETCHED="example-org/tools"
for md in "$ROOT"/docs/tutorial/*.md; do
	case "$(basename "$md")" in README.md|manual-test-plan.md) continue ;; esac
	awk -v file="$(basename "$md")" '
		/^```/ { if (open) { open = 0; bash = 0 } else { open = 1; bash = ($0 == "```bash") } next }
		open && bash && $0 !~ /^[[:space:]]*#/ { print }
	' "$md" | grep -oE 'github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+' \
		| sed -E 's|^github\.com/||; s|\.git$||; s|\.+$||' | sort -u \
		| sed "s|\$|\t$(basename "$md")|" || true
done > "$TMP/named.tsv"
named=0
while IFS=$'\t' read -r repo file; do
	named=$((named + 1))
	case " $NEVER_FETCHED " in *" $repo "*) continue ;; esac
	grep -qx "$repo" "$TMP/served.txt" && continue
	echo "  MISSING  github.com/$repo, named in $file, has no fixture in scripts/eval-remotes.sh"
	fail=1
done < "$TMP/named.tsv"
echo "  $(wc -l < "$TMP/served.txt" | tr -d ' ') repositories served, $named named in tutorial commands"

# --- F. every hook event is accounted for on every vendor ------------------
echo
echo "== F. hook events =="
if ! "$ROOT/scripts/hook-event-parity.sh" "$ROOT" $(cut -f1 "$TMP/vendors.tsv"); then
	fail=1
fi

# --- G. every vendor declares its workspace flag ---------------------------
echo
echo "== G. workspace folders =="
if ! "$ROOT/scripts/workspace-parity.sh" "$ROOT" $(cut -f1 "$TMP/vendors.tsv"); then
	fail=1
fi

# --- H. the parity page agrees with ynh -------------------------------------
echo
echo "== H. parity page =="
if ! "$ROOT/scripts/parity-page.sh" "$ROOT" "$TMP/vendors.json"; then
	fail=1
fi

# --- I. every vendor declares native subagent support ----------------------
echo
echo "== I. native subagents =="
if ! "$ROOT/scripts/subagent-parity.sh" "$ROOT" $(cut -f1 "$TMP/vendors.tsv"); then
	fail=1
fi

echo
if [ "$fail" -ne 0 ]; then
	echo "Vendor parity FAILED."
	exit 1
fi
echo "Vendor parity OK across $VENDOR_COUNT vendors."
