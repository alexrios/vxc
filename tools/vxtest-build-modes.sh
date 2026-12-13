#!/usr/bin/env bash
set -euo pipefail

repo=$1
ref=$2
dir=$3
pkgs=$4
runs=${5:-5}
vxtest=${VXTEST:?path of the vxtest binary}
out=${OUT:?directory for the results}
work=$(mktemp -d)
src=$work/src
name=${repo//\//_}${dir:+_${dir//\//_}}
mkdir -p "$out"

git clone -q --depth 1 --branch "$ref" "https://github.com/$repo" "$src"
sha=$(git -C "$src" rev-parse HEAD)
cd "$src/$dir"
export GOFLAGS=
go mod download >"$out/$name-modules.txt" 2>&1

read -r -a targets <<<"$pkgs"
tools=(go native scheduled)

command_for() {
  case $1 in
  go) cmd=(go test -count=1 -run '^$' "${targets[@]}") ;;
  *) cmd=("$vxtest" -no-config -all -build "$1" -count=1 -cache "$work/vx" -run '^$' "${targets[@]}") ;;
  esac
}

fresh() {
  rm -rf "$work/gc" "$work/vx" "$work/xdg"
  mkdir -p "$work/xdg"
}

prime() {
  command_for "$1"
  env GOCACHE="$work/gc" XDG_CACHE_HOME="$work/xdg" VXTEST_CACHE="$work/vx" "${cmd[@]}" >/dev/null 2>&1 || true
}

measure() {
  local scenario=$1 tool=$2 i=$3 code=0
  command_for "$tool"
  env GOCACHE="$work/gc" XDG_CACHE_HOME="$work/xdg" VXTEST_CACHE="$work/vx" \
    /usr/bin/time -f '%e %U %S %M' -o "$work/time" "${cmd[@]}" >"$work/out.txt" 2>"$work/err.txt" || code=$?
  local wall user sys rss
  read -r wall user sys rss <<<"$(tail -n 1 "$work/time")"
  printf '%s@%s %s %s %s %s %s %s %s\n' "$repo" "$sha" "$scenario" "$tool" "$i" "$wall" "$(echo "$user + $sys" | bc -l)" "$rss" "$code" >>"$out/times.txt"
  tail -n 5 "$work/err.txt" >"$out/$name-$scenario-$tool-$i.stderr" || true
}

fresh
command_for scheduled
env GOCACHE="$work/gc" XDG_CACHE_HOME="$work/xdg" VXTEST_CACHE="$work/vx" VXC_DEBUG=trace VXC_DEBUG_DIR="$work/dbg" "${cmd[@]}" >/dev/null 2>&1 || true
{
  printf '%s %s\n' "$repo@$sha" "$pkgs"
  cat "$work/dbg/events.jsonl" 2>/dev/null || echo "no fallback: the scheduled build ran"
} >>"$out/fallbacks.txt"

fresh
GOCACHE="$work/base" go test -count=1 -run '^$' "${targets[@]}" >/dev/null 2>&1 || true

for i in $(seq 1 "$runs"); do
  shift_by=$((i % ${#tools[@]}))
  order=("${tools[@]:shift_by}" "${tools[@]:0:shift_by}")
  for tool in "${order[@]}"; do
    fresh
    measure cold "$tool" "$i"

    fresh
    cp -al "$work/base" "$work/gc"
    measure vxtest-cache-empty "$tool" "$i"

    fresh
    cp -al "$work/base" "$work/gc"
    prime "$tool"
    measure warm "$tool" "$i"
  done
done
rm -rf "$work"
