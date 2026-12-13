#!/usr/bin/env bash
set -euo pipefail
timeout_min=${1:-30}
share=${2:-50}
limit=${TEST_WALL_LIMIT_SECS:-$((timeout_min * 60 * share / 100))}
if [ -n "${TEST_WALL_LIMIT_SECS:-}" ]; then
  rule="over the ${limit}s ceiling of one package"
else
  rule="over ${share}% of the ${timeout_min}m test timeout (${limit}s)"
fi
walls=$(jq -rs '
  [.[] | select(.Test == null and .Elapsed != null and (.Action == "pass" or .Action == "fail")) | {package: .Package, wall: .Elapsed}]
  | sort_by(-.wall) | .[] | "\(.package) \(.wall)"' || true)
if [ -n "$walls" ]; then
  echo "test-wall: slowest packages (seconds):" >&2
  head -n "${TEST_WALL_SHOWN:-10}" <<<"$walls" | awk '{ printf "test-wall:   %9.1f %s\n", $2, $1 }' >&2
fi
over=$(awk -v limit="$limit" 'NF && $2 + 0 > limit { print }' <<<"$walls")
if [ -n "$over" ]; then
  while read -r pkg wall; do
    echo "test-wall: $pkg took ${wall}s, $rule; split its slow tests into sibling packages (runMu serialises typed-host runs inside one test binary)" >&2
  done <<<"$over"
  exit 1
fi
