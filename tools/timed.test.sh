#!/usr/bin/env bash
set -euo pipefail
timed=$(cd "$(dirname "$0")" && pwd)/timed.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
GATE_STEPS_FILE=$tmp/steps "$timed" ok 'true' 2>"$tmp/err" || { echo "FAIL: passing step refused" >&2; exit 1; }
grep -q '^gate-step: ok [0-9]*s (exit 0)$' "$tmp/err" || { echo "FAIL: no seconds line for a passing step" >&2; exit 1; }
if GATE_STEPS_FILE=$tmp/steps "$timed" bad 'exit 3' 2>"$tmp/err"; then echo "FAIL: failing step accepted" >&2; exit 1; fi
grep -q '^gate-step: bad [0-9]*s (exit 3)$' "$tmp/err" || { echo "FAIL: no seconds line for a failing step" >&2; exit 1; }
[ "$(jq -s 'map(select(has("secs") and (.secs | type == "number"))) | length' "$tmp/steps")" = 2 ] || { echo "FAIL: steps file lacks secs" >&2; exit 1; }
[ "$(jq -s '.[1].exit' "$tmp/steps")" = 3 ] || { echo "FAIL: exit code not recorded" >&2; exit 1; }
echo ok
