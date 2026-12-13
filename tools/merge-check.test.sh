#!/usr/bin/env bash
set -euo pipefail
script=$(cd "$(dirname "$0")" && pwd)/merge-check.sh
schema=$(cd "$(dirname "$0")/.." && pwd)/docs/merge-check.schema.json
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q -b main
git config user.email t@t
git config user.name t
printf 'one\n' >a.txt
git add .
git commit -qm base
git switch -q -c topic
printf 'two\n' >a.txt
git commit -qam change
head=$(git rev-parse HEAD)
base=$(git rev-parse main)
git switch -q main
mkdir -p "$tmp/bin"
printf '#!/bin/sh\nexit 0\n' >"$tmp/bin/mise"
chmod +x "$tmp/bin/mise"
PATH="$tmp/bin:$PATH" "$script" --head "$head" --base "$base" >/dev/null 2>&1 || true
report=$(git rev-parse --git-common-dir)/merge-check/$head.json
[ -f "$report" ] || { echo "FAIL: no report written" >&2; exit 1; }
for key in schema head base ok checks paths; do
  grep -q "\"$key\"" "$report" || { echo "FAIL: report lacks $key" >&2; exit 1; }
  grep -q "\"$key\"" "$schema" || { echo "FAIL: schema lacks $key" >&2; exit 1; }
done
grep -q '"schema":"merge-check/1"' "$report" || { echo "FAIL: report schema string" >&2; exit 1; }
grep -q '"merge: ok"' "$report" || { echo "FAIL: merge check missing" >&2; exit 1; }
echo ok
