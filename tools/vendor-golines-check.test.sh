#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
scratch=$(mktemp -d)
trap 'rm -rf "${scratch:?}"' EXIT
cp -r "$here/../fmt/internal/golines" "$scratch/golines"
"$here/vendor-golines-check.sh" "$scratch/golines" || { echo "FAIL: the vendored golines tree is refused" >&2; exit 1; }
echo "// edited" >> "$scratch/golines/shorten/shortener.go"
if "$here/vendor-golines-check.sh" "$scratch/golines" 2>/dev/null; then
  echo "FAIL: an edited golines tree passes" >&2
  exit 1
fi
rm -rf "${scratch:?}/golines"
cp -r "$here/../fmt/internal/golines" "$scratch/golines"
rm "$scratch/golines/shorten/untouched.go"
if "$here/vendor-golines-check.sh" "$scratch/golines" 2>/dev/null; then
  echo "FAIL: a golines tree without the Untouched patch passes" >&2
  exit 1
fi
echo "vendor-golines-check: ok"
