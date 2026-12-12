#!/usr/bin/env bash
set -euo pipefail

repo=$1
sha=$2
commits=${3:-8}
runs=${4:-3}
vxtest=${VXTEST:?path of the vxtest binary}
out=${OUT:?directory for the results}
work=$(mktemp -d)
src=$work/src
name=${repo//\//_}
mkdir -p "$out"

git clone -q "https://github.com/$repo" "$src"
git -C "$src" checkout -q "$sha"
(cd "$src" && go mod download)

mapfile -t picked < <(git -C "$src" log --format=%H -n 400 --no-merges -- '*.go' ':(exclude)*_test.go' | head -n "$commits")

run_arm() {
  local arm=$1 commit=$2 run=$3 prime=$4
  local cache=$work/cache-$arm-$run
  rm -rf "$cache"
  mkdir -p "$cache"
  cp -a "$prime/go" "$cache/go"
  cp -a "$prime/vx" "$cache/vx"
  git -C "$src" checkout -q -f "$commit"
  local t0 t1 code=0
  t0=$(date +%s.%N)
  (cd "$src" && env GOCACHE="$cache/go" VXTEST_CACHE="$cache/vx" \
    "$vxtest" --no-config -since "$commit~1" -granularity "$arm" -- -count=1 -json >"$cache/out.json" 2>"$cache/err.txt") || code=$?
  t1=$(date +%s.%N)
  local ran failed
  ran=$(jq -r 'select((.Action=="pass" or .Action=="fail" or .Action=="skip") and .Test != null) | "\(.Package) \(.Test)"' "$cache/out.json" 2>/dev/null | LC_ALL=C sort -u | wc -l || echo 0)
  jq -r 'select(.Action=="fail" and .Test != null) | "\(.Package) \(.Test)"' "$cache/out.json" 2>/dev/null | LC_ALL=C sort -u >"$out/$name-${commit:0:8}-$arm-$run.failed" || true
  failed=$(wc -l <"$out/$name-${commit:0:8}-$arm-$run.failed")
  printf '%s %s %s %s %s %s %s %s\n' "$repo" "${commit:0:8}" "$arm" "$run" "$(echo "$t1 - $t0" | bc -l)" "$ran" "$failed" "$code" >>"$out/runs.txt"
  tail -n 5 "$cache/err.txt" >"$out/$name-${commit:0:8}-$arm-$run.stderr" || true
  rm -rf "$cache"
}

for commit in "${picked[@]}"; do
  prime=$work/prime
  rm -rf "$prime"
  mkdir -p "$prime/go" "$prime/vx"
  git -C "$src" checkout -q -f "$commit~1"
  (cd "$src" && env GOCACHE="$prime/go" VXTEST_CACHE="$prime/vx" "$vxtest" --all --no-config -- -count=1 -json >/dev/null 2>"$out/$name-${commit:0:8}-prime.stderr") || true
  for run in $(seq 1 "$runs"); do
    if [ $((run % 2)) -eq 1 ]; then order="package test"; else order="test package"; fi
    for arm in $order; do
      run_arm "$arm" "$commit" "$run" "$prime"
    done
  done
  a=$out/$name-${commit:0:8}-package-1.failed
  b=$out/$name-${commit:0:8}-test-1.failed
  if diff -q "$a" "$b" >/dev/null; then
    echo "$repo ${commit:0:8} parity same failed=$(wc -l <"$a")" >>"$out/parity.txt"
  else
    echo "$repo ${commit:0:8} parity DIFF" >>"$out/parity.txt"
    diff "$a" "$b" | head -40 >"$out/$name-${commit:0:8}-diff.txt" || true
  fi
done
rm -rf "$work"
