#!/usr/bin/env bash
# Run the tutorial evals (.agents/agents/evals.md) headless and turn the agent's
# last line into an exit status.
#
#   scripts/evals.sh            (make evals)
#
# The evals are an LLM agent run through the Claude Code CLI, so this needs
# `claude` on PATH and a login (or CLAUDE_CODE_OAUTH_TOKEN / ANTHROPIC_API_KEY).
# It is not part of `make check`: it costs model calls and takes a while.
#
# Exit status:
#   0  the agent ended with `EVALS: PASS (...)`
#   1  it ended with `EVALS: FAIL (...)`
#   2  no verdict line: the agent did not finish, or claude failed to start.
#      That is a failed gate, never a pass. A verdict that does not say how
#      many tutorials were executed and how many only structure-checked
#      (`EVALS: PASS (N tutorials: E executed, S structure-checked, 0 failures)`,
#      E + S = N) counts as no verdict: a PASS has to say what it ran. So does a
#      PASS that reports failures or covers 0 tutorials: it contradicts itself
#      or ran nothing. And so does a PASS with any tutorial only
#      structure-checked: a release gate passes only on what was executed.
#      So does a PASS whose N is not the number of docs/tutorial/*.md files
#      (README.md aside): a tutorial left out of the total never ran.
#
# The agent's full report goes to $EVALS_REPORT (default evals-report.txt in
# the repository root, git-ignored) and the verdict line to $GITHUB_STEP_SUMMARY
# when it is set. EVALS_CLAUDE overrides the claude binary (the test seam).
set -uo pipefail

repo=$(git rev-parse --show-toplevel) || exit 2
cd "$repo" || exit 2
report=${EVALS_REPORT:-$repo/evals-report.txt}
claude_bin=${EVALS_CLAUDE:-claude}

command -v "$claude_bin" >/dev/null 2>&1 || {
  echo "evals: $claude_bin not found on PATH" >&2
  exit 2
}

# Only the tools the agent's own definition lists; no permission bypass.
# The prompt comes first: --allowedTools takes a list and would swallow it.
# The agent comes from the ynh-dev plugin, .agents/. Claude Code does not look
# there by itself, and an agent it cannot find is not an error: it runs a plain
# session instead. So check that the file is there.
[ -f "$repo/.agents/agents/evals.md" ] || {
  echo "evals: .agents/agents/evals.md not found: nothing to run" >&2
  exit 2
}
tutorials=0
for f in "$repo"/docs/tutorial/*.md; do
  [ -f "$f" ] && [ "${f##*/}" != README.md ] && tutorials=$((tutorials + 1))
done

"$claude_bin" --print "Run the full eval suite now, as your instructions say, and end with the verdict line." \
  --plugin-dir "$repo/.agents" --agent ynh-dev:evals --allowedTools "Bash,Read,Glob" \
  >"$report" 2>&1
claude_status=$?

verdict=$(grep -E '^EVALS: (PASS|FAIL) ' "$report" | tail -n 1)
if [ -z "$verdict" ]; then
  echo "evals: no verdict line in $report (claude exited $claude_status)" >&2
  verdict="EVALS: NO VERDICT (claude exited $claude_status)"
  status=2
elif ! echo "$verdict" | grep -Eq '^EVALS: (PASS|FAIL) \(([0-9]+) tutorials: ([0-9]+) executed, ([0-9]+) structure-checked, [0-9]+ failures?\)$' \
  || ! echo "$verdict" | awk '{ n = $3; sub(/^\(/, "", n); exit !(n == $5 + $7) }'; then
  echo "evals: verdict does not say executed and structure-checked counts that add up: $verdict" >&2
  verdict="EVALS: NO VERDICT (unqualified: $verdict)"
  status=2
elif [ "${verdict#EVALS: PASS }" != "$verdict" ] \
  && ! echo "$verdict" | awk '{ n = $3; sub(/^\(/, "", n); exit !(n + 0 > 0 && $9 + 0 == 0) }'; then
  echo "evals: a PASS needs at least one tutorial and no failures: $verdict" >&2
  verdict="EVALS: NO VERDICT (contradictory: $verdict)"
  status=2
elif [ "${verdict#EVALS: PASS }" != "$verdict" ] \
  && ! echo "$verdict" | awk '{ exit !($7 + 0 == 0) }'; then
  echo "evals: a PASS needs every tutorial executed: $verdict" >&2
  verdict="EVALS: NO VERDICT (not executed: $verdict)"
  status=2
elif [ "${verdict#EVALS: PASS }" != "$verdict" ] \
  && ! echo "$verdict" | awk -v want="$tutorials" '{ n = $3; sub(/^\(/, "", n); exit !(n + 0 == want + 0) }'; then
  echo "evals: a PASS needs all $tutorials tutorials in docs/tutorial: $verdict" >&2
  verdict="EVALS: NO VERDICT (wrong total, docs/tutorial holds $tutorials: $verdict)"
  status=2
elif [ "${verdict#EVALS: PASS }" != "$verdict" ]; then
  status=0
else
  status=1
fi

echo "$verdict"
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  {
    echo "## Tutorial evals"
    echo
    echo "$verdict"
    echo
    echo "Commit: \`$(git rev-parse --short HEAD)\`"
  } >>"$GITHUB_STEP_SUMMARY"
fi
exit "$status"
