#!/usr/bin/env bash
set -euo pipefail
config=${1:?usage: vtc-nocut.sh <vtc.yml> <file of test names, one per line>}
names=${2:?usage: vtc-nocut.sh <vtc.yml> <file of test names, one per line>}
patterns=$(awk '
  function emit(v) { sub(/[[:space:]]+#.*$/, "", v); gsub(/^[[:space:]"'\'']+|[[:space:]"'\'']+$/, "", v); if (v != "") print v }
  inblock && /^[[:space:]]*-[[:space:]]*/ { v = $0; sub(/^[[:space:]]*-[[:space:]]*/, "", v); emit(v); next }
  inblock && /^[[:space:]]*(#|$)/ { next }
  { inblock = 0 }
  /^[[:space:]]*nocut:/ {
    keys++
    v = $0; sub(/^[[:space:]]*nocut:[[:space:]]*/, "", v); sub(/[[:space:]]+#.*$/, "", v)
    if (v == "") { inblock = 1; next }
    gsub(/^\[|\][[:space:]]*$/, "", v)
    n = split(v, parts, ",")
    for (i = 1; i <= n; i++) emit(parts[i])
  }
  END { if (keys > 0) print "\001keys" }
' "$config")
fail=0
if grep -q $'^\001keys$' <<< "$patterns" && ! grep -qv $'^\001keys$' <<< "$patterns"; then
  echo "vtc-nocut: $config has a nocut key with no entry" >&2
  exit 1
fi
while IFS= read -r pat; do
  [ -n "$pat" ] && [ "$pat" != $'\001keys' ] || continue
  test=${pat##* }
  re=$(printf '%s' "$test" | sed -e 's/[].[\^$+(){}|]/\\&/g' -e 's/\*/.*/g' -e 's/?/./g')
  if ! grep -qxE "$re" "$names"; then
    echo "vtc-nocut: $config lists $pat, which matches no test of the plan, so vtc may cut the test it was meant to keep whole" >&2
    fail=1
  fi
done <<< "$patterns"
exit "$fail"
