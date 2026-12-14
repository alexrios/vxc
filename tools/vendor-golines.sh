#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
dest=${1:-$here/../fmt/internal/golines}
"$here/vendor-module.sh" tools/vendor-golines.sh github.com/golangci/golines v0.16.0 "$dest" \
  "shorten shorten/internal shorten/internal/annotation shorten/internal/comments shorten/internal/graph shorten/internal/tags" \
  github.com/golangci/golines=github.com/versatile-sh/vxc/fmt/internal/golines \
  github.com/ldez/structtags/parser=github.com/versatile-sh/vxc/fmt/internal/structtags/parser
patch -s -d "$dest" -p1 < "$here/golines-untouched.patch"
echo "patched github.com/golangci/golines with golines-untouched.patch"
