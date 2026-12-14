#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
config=${VTC_CONFIG:-shinsoku.yml}
skipped=${VTC_UNTESTED:-.github/vtc-untested.txt}
planned=$(grep -oE 'modules: \[[^]]*\]' "$config" | sed -E 's/modules: \[//; s/\]//' | tr ',' '\n' | tr -d ' ' | sort -u)
[ -n "$planned" ] || { echo "vtc-modules: no split modules list in $config" >&2; exit 1; }
fail=0
while read -r _ dir; do
  grep -qxF -- "$dir" <<<"$planned" && continue
  [ -f "$skipped" ] && grep -qxF -- "$dir" "$skipped" && continue
  echo "vtc-modules: module $dir is in go.work but in no split of $config and not in $skipped" >&2
  fail=1
done < <(tools/modules.sh)
exit $fail
