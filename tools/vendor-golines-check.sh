#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tree=${1:-$here/../fmt/internal/golines}
scratch=$(mktemp -d)
trap 'rm -rf "${scratch:?}"' EXIT
"$here/vendor-golines.sh" "$scratch/golines" >/dev/null 2>&1
if ! diff -r "$scratch/golines" "$tree" >"$scratch/diff"; then
  cat "$scratch/diff" >&2
  echo "vendor-golines-check: $tree is not golines v0.16.0 plus tools/golines-untouched.patch; regenerate it with tools/vendor-golines.sh" >&2
  exit 1
fi
