#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

tools/ci-shards.sh check 2>"$tmp/ok" || { cat "$tmp/ok" >&2; echo "ci-shards.test: the committed shards do not hold every package exactly once" >&2; exit 1; }

expect_fail() {
  local name=$1 want=$2
  if CI_SHARDS_SPEC=$tmp/spec tools/ci-shards.sh check 2>"$tmp/err"; then echo "ci-shards.test: $name: check passed" >&2; exit 1; fi
  grep -q "$want" "$tmp/err" || { cat "$tmp/err" >&2; echo "ci-shards.test: $name: no '$want' in the error" >&2; exit 1; }
}

grep -v '^lint-rest ' .github/test-shards.txt >"$tmp/spec"
expect_fail "package in no shard" "in no shard"

{ cat .github/test-shards.txt; echo "again kit/..."; } >"$tmp/spec"
expect_fail "pattern listed twice" "pattern listed twice"

{ cat .github/test-shards.txt; echo "ghost lint/nothere"; } >"$tmp/spec"
expect_fail "shard with no package" "shards with no package: ghost"

{ cat .github/test-shards.txt; echo "across kit/load"; echo "across bench/app"; } >"$tmp/spec"
expect_fail "shard across two suites" "shards spanning two suites: across"

want_matrix() {
  local name=$1 affected=$2 want=$3 got
  got=$(CI_AFFECTED=$affected tools/ci-shards.sh matrix 2>/dev/null)
  [ "$got" = "$want" ] || { echo "ci-shards.test: $name: matrix $got, want $want" >&2; exit 1; }
}
want_matrix "nothing reached" "" "[]"
want_matrix "one package" "kit/load" '["kit"]'
want_matrix "a module" "test/..." '["test"]'
printf '{"lint-rest": 300, "kit": 100, "test": 700}' >"$tmp/dur"
got=$(CI_SHARD_DURATIONS=$tmp/dur tools/ci-shards.sh matrix 2>/dev/null | jq -r '.[]' | grep -nx -e test -e lint-rest -e kit | cut -d: -f2 | tr '\n' ' ')
[ "$got" = "test lint-rest kit " ] || { echo "ci-shards.test: matrix not longest first: $got" >&2; exit 1; }
first=$(CI_SHARD_DURATIONS=$tmp/dur tools/ci-shards.sh matrix 2>/dev/null | jq -r '.[0]')
[ "$first" != test ] || { echo "ci-shards.test: a shard with no recorded duration does not run first" >&2; exit 1; }
[ "$(CI_SHARD_DURATIONS=$tmp/missing tools/ci-shards.sh matrix 2>/dev/null)" = "$(awk 'NF { if ($3 ~ /^split=/) { n = substr($3, 7); for (i = 1; i <= n; i++) print $1 "@" i "of" n } else print $1 }' .github/test-shards.txt | jq -R . | jq -cs .)" ] || { echo "ci-shards.test: no durations file does not keep the file order" >&2; exit 1; }
split=$(awk '$3 ~ /^split=/ { print $1 " " substr($3, 7) }' .github/test-shards.txt)
[ -n "$split" ] || { echo "ci-shards.test: no shard is split by test name" >&2; exit 1; }
while read -r sh n; do
  tools/ci-shards.sh tests "$sh" | sort >"$tmp/all"
  [ -s "$tmp/all" ] || { echo "ci-shards.test: $sh lists no test" >&2; exit 1; }
  : >"$tmp/parts"
  for i in $(seq 1 "$n"); do
    tools/ci-shards.sh tests "$sh@${i}of$n" >"$tmp/part"
    [ -s "$tmp/part" ] || { echo "ci-shards.test: $sh@${i}of$n holds no test" >&2; exit 1; }
    cat "$tmp/part" >>"$tmp/parts"
  done
  sort "$tmp/parts" | cmp -s - "$tmp/all" || { echo "ci-shards.test: the $n parts of $sh do not hold every test exactly once" >&2; exit 1; }
done <<<"$split"
jq -e 'type == "object" and (keys | length) > 0 and all(.[]; type == "number")' shard-durations.json >/dev/null || { echo "ci-shards.test: shard-durations.json is not a shard to seconds map" >&2; exit 1; }
[ "$(printf 'changes/x.md\n' | tools/ci-shards.sh affected)" = "" ] || { echo "ci-shards.test: a changelog fragment reaches a package" >&2; exit 1; }
[ "$(printf 'mise.toml\n' | tools/ci-shards.sh affected | tr ' ' '\n' | grep -c '/\.\.\.$')" -ge 7 ] || { echo "ci-shards.test: mise.toml does not reach every module" >&2; exit 1; }

echo "ci-shards.test: ok"
