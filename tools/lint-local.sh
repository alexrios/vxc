#!/bin/sh
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
vxlint=${VXLINT:-$root/.bin/vxlint}
[ -x "$vxlint" ] || { echo "lint-local: $vxlint is missing; run mise run tools" >&2; exit 2; }
[ $# -gt 0 ] || set -- kit lint bench fmt parser test cmd/vxc
bad=0
for m in "$@"; do
  "$vxlint" -full-parse -config "$root/vxc.yml" "$m" || bad=1
  "$vxlint" -config "$root/.config/lint/.golangci.yml" "$m" || bad=1
done
exit $bad
