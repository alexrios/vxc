#!/usr/bin/env bash
set -uo pipefail
root=$(git rev-parse --show-toplevel)
cd "$root"
ceiling=${TEST_WALL_LIMIT_SECS:-600}
rc=0
while read -r _ dir; do
  echo "test-wall-all: $dir" >&2
  (cd "$dir" && go test -race -count=1 -timeout 30m -json ./... | TEST_WALL_LIMIT_SECS=$ceiling "$root/tools/test-wall.sh") || rc=1
done < <(tools/modules.sh)
exit $rc
