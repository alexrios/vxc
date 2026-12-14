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
want_matrix "one package" "kit/load" '["g1"]'
[ "$(CI_AFFECTED="test/..." tools/ci-shards.sh matrix 2>/dev/null | jq length)" -ge 1 ] || { echo "ci-shards.test: a change in test/... plans no group" >&2; exit 1; }
[ "$(CI_AFFECTED=kit/load tools/ci-shards.sh groups 2>/dev/null)" = "g1 kit" ] || { echo "ci-shards.test: a change in kit/load does not give one group holding only the kit shard" >&2; exit 1; }
CI_AFFECTED=lint/typed/native/oracle/findings tools/ci-shards.sh groups 2>/dev/null | awk '{ print $2 }' | sort >"$tmp/narrow"
awk 'NR == FNR { want[$0] = 1; next } !($0 in want) { bad = 1 } END { exit bad }' "$tmp/narrow" - <<<"$(printf 'lint-oracle-findings@%dof4\n' 1 2 3 4)" || { echo "ci-shards.test: a change in lint/typed/native/oracle/findings pulls in a shard it does not reach" >&2; exit 1; }
[ "$(wc -l <"$tmp/narrow")" -eq 4 ] || { echo "ci-shards.test: a change in lint/typed/native/oracle/findings does not reach every part of the split shard" >&2; exit 1; }
[ "$(CI_AFFECTED=lint/app/... tools/ci-shards.sh groups 2>/dev/null | awk '{ print $1 }' | sort -u | wc -l)" -lt "$(tools/ci-shards.sh groups 2>/dev/null | awk '{ print $1 }' | sort -u | wc -l)" ] || { echo "ci-shards.test: a change reaching a few shards does not run fewer groups than a full run" >&2; exit 1; }

expected=$(awk 'NF { if ($3 ~ /^split=/) { n = substr($3, 7); for (i = 1; i <= n; i++) print $1 "@" i "of" n } else print $1 }' .github/test-shards.txt | sort)
tools/ci-shards.sh groups 2>/dev/null | awk '{ print $2 }' | sort >"$tmp/grouped"
[ "$(cat "$tmp/grouped")" = "$expected" ] || { echo "ci-shards.test: the groups do not hold every shard exactly once" >&2; exit 1; }
[ "$(tools/ci-shards.sh groups 2>/dev/null)" = "$(tools/ci-shards.sh groups 2>/dev/null)" ] || { echo "ci-shards.test: groups are not deterministic" >&2; exit 1; }
[ "$(CI_AFFECTED=all tools/ci-shards.sh matrix 2>/dev/null)" = "$(tools/ci-shards.sh groups 2>/dev/null | awk '{ print $1 }' | uniq | jq -R . | jq -cs .)" ] || { echo "ci-shards.test: a full run does not list every group" >&2; exit 1; }
[ "$(CI_GROUP_SECS=100000 tools/ci-shards.sh groups 2>/dev/null | awk '{ print $1 }' | sort -u | wc -l)" -eq 1 ] || { echo "ci-shards.test: a huge time budget does not give one group" >&2; exit 1; }
[ "$(CI_GROUP_SECS=1 tools/ci-shards.sh groups 2>/dev/null | awk '{ print $1 }' | sort -u | wc -l)" -eq "$(wc -l <<<"$expected")" ] || { echo "ci-shards.test: a one second budget does not give a group per shard" >&2; exit 1; }
printf '{"kit": 100, "test-rest": 700, "lint-rest": 100}' >"$tmp/dur"
CI_UNKNOWN_SECS=50 CI_GROUP_SECS=400 CI_SHARD_DURATIONS=$tmp/dur tools/ci-shards.sh groups 2>/dev/null >"$tmp/g"
[ "$(awk '$2 == "test-rest" { print $1 }' "$tmp/g")" != "$(awk '$2 == "kit" { print $1 }' "$tmp/g")" ] || { echo "ci-shards.test: the longest shard shares a group with a short one under a budget it fills alone" >&2; exit 1; }
if CI_AFFECTED="" tools/ci-shards.sh run g1 2>/dev/null; then echo "ci-shards.test: a group no change reaches ran" >&2; exit 1; fi
if tools/ci-shards.sh run g999 2>/dev/null; then echo "ci-shards.test: an unknown group ran" >&2; exit 1; fi

stub=$tmp/vxtest
cat >"$stub" <<'EOS'
#!/bin/sh
[ -z "$STUBLOG" ] || echo "$*" >>"$STUBLOG"
case "$STUB" in
  fail) exit 1 ;;
  garbage) echo "not json" ;;
  all) echo '{"schema":"vxtest.plan/v1","result":{"all":true,"selected":[]}}' ;;
  one) case "$(pwd)" in */bench) echo '{"schema":"vxtest.plan/v1","result":{"all":false,"selected":[]}}' ;; *) echo '{"schema":"vxtest.plan/v1","result":{"all":false,"selected":[{"package":"github.com/versatile-sh/vxc/kit/load","trigger":{"class":"go"}},{"package":"github.com/versatile-sh/vxc/test/app","trigger":{"class":"unrecorded"}},{"package":"github.com/versatile-sh/vxc/fmt/app","trigger":{"class":"unrecorded"}}]}}' ;; esac ;;
  foreign) echo '{"schema":"vxtest.plan/v1","result":{"all":false,"selected":[{"package":"example.com/other/pkg"}]}}' ;;
esac
EOS
chmod +x "$stub"
sel() { STUB=$1 CI_VXTEST=$stub CI_BASE=${2-abc} CI_CHANGED=${3-test/app/app.go} tools/ci-shards.sh select 2>/dev/null; }
[ "$(sel one)" = "kit/load test/app" ] || { echo "ci-shards.test: select answered $(sel one), want kit/load test/app: a recorded package by vxtest, an unrecorded one only when the import closure reaches it" >&2; exit 1; }
[ "$(sel one abc changes/x.md)" = "kit/load" ] || { echo "ci-shards.test: an unrecorded package outside the import closure was selected" >&2; exit 1; }
[ "$(sel one abc go.mod | tr ' ' '\n' | grep -c .)" -eq 3 ] || { echo "ci-shards.test: a go.mod change does not take every unrecorded package" >&2; exit 1; }
sel all | tr ' ' '\n' | grep -qx 'bench/...' || { echo "ci-shards.test: a vxtest answer of all does not select the bench suite" >&2; exit 1; }
[ "$(sel all | tr ' ' '\n' | grep -c '/\.\.\.$')" -ge 6 ] || { echo "ci-shards.test: a vxtest answer of all does not reach every module" >&2; exit 1; }
for bad in fail garbage foreign; do
  if sel "$bad" >/dev/null; then echo "ci-shards.test: select accepted a vxtest answer of $bad" >&2; exit 1; fi
done
if sel one "" >/dev/null; then echo "ci-shards.test: select ran with no base" >&2; exit 1; fi
[ "$(CI_AFFECTED="$(sel one)" tools/ci-shards.sh matrix 2>/dev/null | jq length)" -ge 1 ] || { echo "ci-shards.test: vxtest picking two packages plans no group" >&2; exit 1; }
for f in .github/workflows/ci.yml; do
  grep -q 'ci-shards.sh select' "$f" || { echo "ci-shards.test: $f does not take its selection from select" >&2; exit 1; }
done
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

for race in true false; do
  : >"$tmp/log"
  STUBLOG=$tmp/log STUB=one CI_RACE=$race CI_VXTEST=$stub CI_BASE=abc CI_CHANGED=changes/x.md tools/ci-shards.sh select >/dev/null 2>&1
  if [ $race = true ]; then grep -q -- '-race' "$tmp/log" || { echo "ci-shards.test: select drops -race on a race run" >&2; exit 1; }
  else ! grep -q -- '-race' "$tmp/log" || { echo "ci-shards.test: select keeps -race on a run without it, so its records differ from the test job" >&2; exit 1; }; fi
done
grep -q 'vxtest-base' .github/workflows/ci.yml || { echo "ci-shards.test: the plan does not select with the vxtest of the base commit" >&2; exit 1; }
[ "$(grep -c 'vxtest-base' .github/workflows/ci.yml)" -ge 4 ] || { echo "ci-shards.test: the plan and the test jobs do not both build the vxtest of the base commit" >&2; exit 1; }
grep -q 'CI_VXTEST: .*vxtest-base' .github/workflows/ci.yml || { echo "ci-shards.test: the test job does not run the base vxtest" >&2; exit 1; }
[ -d test/spawntrace ] && grep -qxF test/spawntrace .github/test-untraced.txt || { echo "ci-shards.test: test/spawntrace is not listed in .github/test-untraced.txt" >&2; exit 1; }
: >"$tmp/log"
CI_AFFECTED=all CI_RACE=false STUBLOG=$tmp/log STUB=one CI_VXTEST=$stub tools/ci-shards.sh run "$(tools/ci-shards.sh groups | awk '$2 == "test-rest" { print $1 }')" >/dev/null 2>&1 || true
grep -q -- '-count=1' "$tmp/log" || { echo "ci-shards.test: test/spawntrace is not run with -count=1 on its own" >&2; exit 1; }
[ "$(grep -c -- '-count=1' "$tmp/log")" = 1 ] || { echo "ci-shards.test: -count=1 reaches more than the untraced packages" >&2; exit 1; }

grep -q 'key: ${{ needs.plan.outputs.cachekey }}' .github/workflows/ci.yml || { echo "ci-shards.test: the test jobs do not restore the exact cache key the plan restored" >&2; exit 1; }
tools/ci-shards.sh balance 2>"$tmp/bal" || { cat "$tmp/bal" >&2; echo "ci-shards.test: the committed durations plan an unbalanced or over-budget group" >&2; exit 1; }
printf '{"kit": 100, "test-app": 5000}' >"$tmp/skew"
if CI_SHARD_DURATIONS=$tmp/skew tools/ci-shards.sh balance 2>/dev/null; then echo "ci-shards.test: balance passed durations with a shard far over the budget and shards unrecorded" >&2; exit 1; fi
echo "ci-shards.test: ok"
