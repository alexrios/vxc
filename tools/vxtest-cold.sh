#!/usr/bin/env bash
set -euo pipefail

repo=$1
sha=${2:-}
runs=${3:-3}
vxtest=${VXTEST:?path of the vxtest binary}
out=${OUT:?directory for the results}
work=$(mktemp -d)
src=$work/src
mkdir -p "$out"

git clone -q "https://github.com/$repo" "$src"
[ -z "$sha" ] || git -C "$src" checkout -q "$sha"
if ! (cd "$src" && go mod download >"$out/${repo//\//_}-modules.txt" 2>&1); then
  echo "$repo modules FAILED" >>"$out/parity.txt"
fi

name=${repo//\//_}
prime=$work/prime
if [ -n "${WARM_COSTS:-}" ]; then
  mkdir -p "$prime/go"
  (cd "$src" && env GOCACHE="$prime/go" XDG_CACHE_HOME="$prime/xdg" VXTEST_CACHE="$prime/vx" "$vxtest" --all --no-config ${SPLIT:+--split "$SPLIT"} -- -count=1 -json >/dev/null 2>"$out/$name-prime.stderr") || true
  rm -rf "$prime/go" "$prime/xdg"
fi
measure() {
  local tag=$1 i=$2
  shift 2
  local cache=$work/cache-$tag-$i
  mkdir -p "$cache/vx"
  if [ "$tag" = vx ] && [ -d "$prime/vx/costs" ]; then
    cp -r "$prime/vx/costs" "$cache/vx/costs"
  fi
  local t0 t1 code=0
  t0=$(date +%s.%N)
  (cd "$src" && env GOCACHE="$cache/go" XDG_CACHE_HOME="$cache/xdg" VXTEST_CACHE="$cache/vx" \
    /usr/bin/time -f '%U %S %M' -o "$cache/time" "$@" >"$cache/out.json" 2>"$cache/err.txt") || code=$?
  t1=$(date +%s.%N)
  local user=0 sys=0 rss=0
  read -r user sys rss <"$cache/time" || true
  jq -r 'select(.Action=="pass" or .Action=="fail" or .Action=="skip") | "\(.Package) \(.Test // "-") \(.Action)"' "$cache/out.json" 2>/dev/null | LC_ALL=C sort -u >"$out/$name-$tag-$i.results" || true
  printf '%s %s %s %s %s %s %s\n' "$repo" "$tag" "$i" "$(echo "$t1 - $t0" | bc -l)" "$(echo "$user + $sys" | bc -l)" "$rss" "$code" >>"$out/times.txt"
  tail -n 20 "$cache/err.txt" >"$out/$name-$tag-$i.stderr" || true
  rm -rf "$cache/go"
}

for i in $(seq 1 "$runs"); do
  if [ $((i % 2)) -eq 1 ]; then order="go vx"; else order="vx go"; fi
  for tag in $order; do
    if [ "$tag" = go ]; then
      measure go "$i" go test -count=1 -json ./...
    else
      measure vx "$i" "$vxtest" --all --no-config ${SPLIT:+--split "$SPLIT"} --trace "$out/$name-trace-$i.json" -- -count=1 -json
    fi
  done
  if [ -n "${COLD_AA:-}" ]; then
    measure vx2 "$i" "$vxtest" --all --no-config ${SPLIT:+--split "$SPLIT"} -- -count=1 -json
  fi
done

for i in $(seq 1 "$runs"); do
  a=$out/$name-go-$i.results
  b=$out/$name-vx-$i.results
  ca=$(awk -v r="$repo" '$1==r && $2=="go" && $3==i {print $7}' i="$i" "$out/times.txt")
  cb=$(awk -v r="$repo" '$1==r && $2=="vx" && $3==i {print $7}' i="$i" "$out/times.txt")
  na=$(wc -l <"$a")
  nb=$(wc -l <"$b")
  if [ "$na" -eq 0 ] || [ "$nb" -eq 0 ]; then
    echo "$repo $i parity EMPTY go_events=$na vx_events=$nb" >>"$out/parity.txt"
  elif [ $((ca == 0)) -ne $((cb == 0)) ]; then
    echo "$repo $i parity EXITDIFF go_exit=$ca vx_exit=$cb" >>"$out/parity.txt"
  elif diff -q "$a" "$b" >/dev/null; then
    echo "$repo $i parity same events=$na go_exit=$ca vx_exit=$cb" >>"$out/parity.txt"
  else
    echo "$repo $i parity DIFF go_events=$na vx_events=$nb" >>"$out/parity.txt"
    diff "$a" "$b" | head -40 >"$out/$name-diff-$i.txt" || true
  fi
done
rm -rf "$work"
