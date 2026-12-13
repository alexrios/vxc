#!/usr/bin/env bash
set -euo pipefail
root=$(git rev-parse --show-toplevel)
cd "$root"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
golden=tools/ci-lanes.golden

cat >"$tmp/stub" <<'EOS'
#!/bin/sh
name=$(basename "$0")
case "$name" in
  mise)
    case "$1" in
      exec) shift; [ "$1" != -- ] || shift; exec "$@" ;;
      run) shift; [ "$1" != --skip-deps ] || shift; name="mise run $1"; shift ;;
    esac ;;
esac
n=$(($(cat "$BOX/n") + 1))
echo "$n" >"$BOX/n"
printf '%s|%s|%s %s\n' "$LANE" "$(pwd | sed "s#^$BOX/\{0,1\}##;s#^\$#.#")" "$name" "$*" | sed "s#$BOX#BOX#g" >>"$BOX/log"
[ "$n" != "${FAIL_AT:-0}" ] || exit 1
EOS
chmod +x "$tmp/stub"

cat >"$tmp/parallel" <<'EOS'
#!/bin/sh
shift
i=0
for spec in "$@"; do i=$((i + 1)); printf "%s" "${spec#*=}" >"$OUT/$i"; done
EOS
chmod +x "$tmp/parallel"

make_box() {
  local box=$1 d t
  rm -rf "$box"
  mkdir -p "$box/path" "$box/.bin" "$box/tools" "$box/docs/assets/src"
  for d in kit lint fmt parser test cmd/vxc bench; do mkdir -p "$box/$d"; done
  for t in vxlint; do cp "$tmp/stub" "$box/.bin/$t"; done
  for t in no-binaries golangci-parallel no-decision-docs ci-shards.test ci-parallel.test ci-lanes.test; do cp "$tmp/stub" "$box/tools/$t.sh"; done
  cp "$tmp/stub" "$box/tools/ci-shards.sh"
  for t in mise vlint golangci-lint node npm; do cp "$tmp/stub" "$box/path/$t"; done
}

specs_of() {
  local script=$1 lane=$2 go=$3 out=$4
  rm -rf "$out"
  mkdir -p "$out"
  CI_PARALLEL=$tmp/parallel CI_GO=$go OUT=$out bash "$script" "$lane" >/dev/null
}

run_spec() {
  local box=$1 lane=$2 spec=$3 fail=$4
  echo 0 >"$box/n"
  (cd "$box" && BOX=$box LANE=$lane FAIL_AT=$fail PATH="$box/path:$PATH" bash -c "$(cat "$spec")" >/dev/null 2>&1)
}

check_lanes() {
  local script=$1 lane go key box=$tmp/box out=$tmp/specs spec n k want
  for key in lint-a:true lint-b:true checks:true checks:false; do
    lane=${key%%:*}
    go=${key##*:}
    specs_of "$script" "$lane" "$go" "$out"
    make_box "$box"
    : >"$box/log"
    for spec in "$out"/*; do
      run_spec "$box" "$lane" "$spec" 0 || { echo "ci-lanes.test: a command of $lane fails with every tool succeeding" >&2; return 1; }
    done
    cp "$box/log" "$tmp/log.$lane.$go"
    for spec in "$out"/*; do
      run_spec "$box" "$lane" "$spec" 0
      n=$(cat "$box/n")
      for k in $(seq 1 "$n"); do
        if run_spec "$box" "$lane" "$spec" "$k"; then echo "ci-lanes.test: $lane: tool call $k of a command is allowed to fail and the lane passes" >&2; return 1; fi
      done
    done
    sort -u "$tmp/log.$lane.$go" >"$tmp/got"
    want=$(awk -F'|' -v lane="$lane" -v go="$go" '$1 == lane || (go == "true" && $1 == lane "+go")' "$golden" | sed 's/^[^|]*+go|/'"$lane"'|/' | sort -u)
    if [ "$want" != "$(cat "$tmp/got")" ]; then
      diff <(echo "$want") "$tmp/got" >&2 || true
      echo "ci-lanes.test: $lane (go=$go) runs another set of tool calls than the old ci.yml (tools/ci-lanes.golden)" >&2
      return 1
    fi
  done
}

check_lanes tools/ci-lanes.sh || exit 1

mutate() {
  local name=$1 expr=$2
  sed "$expr" tools/ci-lanes.sh >"$tmp/mutant.sh"
  cmp -s tools/ci-lanes.sh "$tmp/mutant.sh" && { echo "ci-lanes.test: mutation $name changed nothing" >&2; exit 1; }
  if check_lanes "$tmp/mutant.sh" 2>"$tmp/why"; then echo "ci-lanes.test: mutation $name is not caught" >&2; exit 1; fi; echo "ci-lanes.test: mutation $name fails the test: $(grep "ci-lanes.test" "$tmp/why" | head -1 | cut -c1-150)"
}
mutate "a module loop cut to kit" "s/'golangci=for m in kit lint fmt parser test;/'golangci=for m in kit;/"
mutate "a dropped exit in the vet loop" '0,/-no-config \.) || exit 1; done/s//-no-config .); done/'
mutate "a dropped command" "/'bite=mise run bite'/d"

echo "ci-lanes.test: ok"
