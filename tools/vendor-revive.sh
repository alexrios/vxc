#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
"$here/vendor-module.sh" tools/vendor-revive.sh github.com/mgechev/revive v1.17.1 "$here/../lint/host/revive/internal/revive" \
  "config formatter lint logging rule internal/astutils internal/config internal/ifelse internal/rule internal/syncset internal/typeparams" \
  github.com/mgechev/revive=github.com/versatile-sh/vxc/lint/host/revive/internal/revive \
  github.com/hashicorp/go-version=github.com/versatile-sh/vxc/lint/internal/goversion
for p in "$here"/revive-*.patch; do
  patch -s -d "$here/../lint/host/revive/internal/revive" -p1 < "$p"
done
echo "vendored revive with the revive-*.patch files"
