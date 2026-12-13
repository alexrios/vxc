#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

tools/ci-parallel.sh 2 "a=echo from-a" "b=echo from-b" >"$tmp/ok" 2>&1 || { cat "$tmp/ok" >&2; echo "ci-parallel.test: two passing commands failed" >&2; exit 1; }
grep -q "from-a" "$tmp/ok" && grep -q "from-b" "$tmp/ok" || { echo "ci-parallel.test: output of a command is missing" >&2; exit 1; }

if tools/ci-parallel.sh 2 "a=echo fine" "b=echo broken >&2; exit 3" "c=echo also-fine" >"$tmp/bad" 2>&1; then
  echo "ci-parallel.test: a failing command did not fail the lane" >&2
  exit 1
fi
grep -q "also-fine" "$tmp/bad" || { echo "ci-parallel.test: a command after the failing one did not run" >&2; exit 1; }
grep -Eq "ci-parallel: b +FAIL" "$tmp/bad" || { echo "ci-parallel.test: the failing label is not named" >&2; exit 1; }
grep -Eq "ci-parallel: a +ok" "$tmp/bad" || { echo "ci-parallel.test: the passing label is not named" >&2; exit 1; }

start=$SECONDS
tools/ci-parallel.sh 4 "a=sleep 2" "b=sleep 2" "c=sleep 2" "d=sleep 2" >/dev/null
[ $((SECONDS - start)) -lt 6 ] || { echo "ci-parallel.test: four 2 s commands with 4 jobs took $((SECONDS - start)) s" >&2; exit 1; }

start=$SECONDS
tools/ci-parallel.sh 1 "a=sleep 1" "b=sleep 1" >/dev/null
[ $((SECONDS - start)) -ge 2 ] || { echo "ci-parallel.test: one job at a time ran two commands together" >&2; exit 1; }

if tools/ci-parallel.sh 0 "a=true" 2>/dev/null; then echo "ci-parallel.test: zero jobs accepted" >&2; exit 1; fi
if tools/ci-parallel.sh 2 "no-equals" 2>/dev/null; then echo "ci-parallel.test: a spec with no label accepted" >&2; exit 1; fi

echo "ci-parallel.test: ok"
