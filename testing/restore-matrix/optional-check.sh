#!/bin/sh
# optional-check.sh - tell a job that never started from a job that failed.
#
# The macOS legs of restore-matrix.yml are continue-on-error: GitHub often has
# no macOS runner free and gives up on the job, and that must not fail the run.
# But continue-on-error also hides a real failure. This reads the run's jobs
# (a stream of job objects, as `gh api .../jobs --paginate --jq '.jobs[]'`
# prints them) on standard input and, for each optional job:
#   no steps, or no runner_name  never acquired a runner: a warning and a line
#                                in the step summary, the check passes
#   conclusion failure           it ran and failed: an error, the check fails
#   anything else                fine
# Other jobs are not looked at (their own result already fails the run).
#
# Environment: OPTIONAL_RE, the optional jobs' names (default: the macOS legs);
# GITHUB_STEP_SUMMARY, where the lines go (default: nowhere).
set -eu

RE=${OPTIONAL_RE:-'^(Back up|Restore) on darwin'}
SUMMARY=${GITHUB_STEP_SUMMARY:-/dev/null}
TAB=$(printf '\t')
LIST=$(mktemp)
trap 'rm -f "$LIST"' EXIT

# name, result, number of steps, runner name (last, so an empty one is kept)
jq -r --arg re "$RE" '
    select(.name | test($re))
    | [.name, (.conclusion // .status // ""), ((.steps // []) | length | tostring), (.runner_name // "")]
    | @tsv' >"$LIST"

fail=0
count=0
echo "### Optional jobs (macOS)" >>"$SUMMARY"
echo >>"$SUMMARY"
while IFS="$TAB" read -r name result steps runner; do
    count=$((count + 1))
    if [ "$steps" = 0 ] || [ -z "$runner" ]; then
        echo "::warning title=$name::$name did not start: no runner available"
        echo "- $name did not start: no runner available" >>"$SUMMARY"
    elif [ "$result" = failure ] || [ "$result" = timed_out ]; then
        echo "::error title=$name::$name ran and $result"
        echo "- $name ran and $result" >>"$SUMMARY"
        fail=1
    else
        echo "$name: $result"
        echo "- $name: $result" >>"$SUMMARY"
    fi
done <"$LIST"
if [ "$count" = 0 ]; then
    echo "No optional jobs found (pattern $RE)."
    echo "- none found" >>"$SUMMARY"
fi
exit "$fail"
