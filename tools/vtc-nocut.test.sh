#!/usr/bin/env bash
set -u
here=$(cd "$(dirname "$0")" && pwd)
tool=$here/vtc-nocut.sh
fail=0
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
printf 'TestWholePart1of2\nTestWholePart2of2\nTestOther\n' > "$scratch/names"
check() {
  name=$1 want=$2 body=$3
  printf 'gates:\n  pr:\n    steps:\n      - split:\n%s\n          flags: "-count=1"\n' "$body" > "$scratch/vtc.yml"
  "$tool" "$scratch/vtc.yml" "$scratch/names" 2>/dev/null
  got=$?
  [ "$got" = "$want" ] || { echo "FAIL $name: exit $got, want $want" >&2; fail=1; }
}
check suffix-glob 0 '          nocut: [TestWholePart*]'
check exact 0 '          nocut: [TestOther]'
check both 0 '          nocut: [TestWholePart*, TestOther]'
check quoted 0 '          nocut: ["TestWholePart*", '\''TestOther'\'']'
check package-form 0 '          nocut: ["github.com/x/p TestOther"]'
check trailing-comment 1 '          nocut: [TestGone] # keep whole'
check block-list 0 $'          nocut:\n            - TestWholePart*\n            - TestOther'
check block-list-stale 1 $'          nocut:\n            - TestOther\n            # a comment\n            - TestGone'
check empty-key 1 '          nocut:'
check empty-list 1 '          nocut: []'
check bare-name-without-suffix 1 '          nocut: [TestWhole]'
check one-stale 1 '          nocut: [TestOther, TestGone]'
check no-key 0 '          shards: 2'
root=$(cd "$here/.." && pwd)
modules=$(sed -n -E 's/^[[:space:]]*modules:[[:space:]]*\[(.*)\][[:space:]]*$/\1/p' "$root/vtc.yml" | tr ',' '\n' | sed -E 's/^[[:space:]]*//;s/[[:space:]]*$//' | sort -u)
specs=()
while IFS= read -r m; do [ -n "$m" ] && specs+=("$m/*_test.go"); done <<< "$modules"
git -C "$root" grep -h -o -E '^func Test[A-Za-z0-9_]*\(t \*testing\.T\)' -- "${specs[@]}" ':!**/testdata/**' | sed -E 's/^func (Test[A-Za-z0-9_]*)\(.*/\1/' | sort -u > "$scratch/repo-names"
"$tool" "$root/vtc.yml" "$scratch/repo-names" || { echo "FAIL repo: vtc.yml lists a nocut entry that matches no test" >&2; fail=1; }
exit "$fail"
