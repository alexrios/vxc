#!/usr/bin/env bash
set -euo pipefail

vxc_ref=$1
k8s_ref=$2
runs=${3:-3}
part=${4:-both}
here=$(cd "$(dirname "$0")" && pwd)
base=${BENCH_BASE:-${RUNNER_TEMP:-$(mktemp -d)}/k8s-vet-bench}
mkdir -p "$base"
work=$base/work
rm -rf "$work"
mkdir -p "$work/bin" "$work/findings" "$work/raw" "$work/cache"
: >"$work/cells.tsv"

export GOFLAGS=
export GOTOOLCHAIN=local
export GOMODCACHE=${GOMODCACHE:-$(go env GOMODCACHE)}

if [ -n "${VXLINT_BIN:-}" ]; then
  cp "$VXLINT_BIN" "$work/bin/vxlint"
  vxc_sha=prebuilt
else
  git fetch -q --depth 1 origin "$vxc_ref"
  git worktree add -q --detach "$work/vxc-src" FETCH_HEAD
  vxc_sha=$(git -C "$work/vxc-src" rev-parse HEAD)
  (cd "$work/vxc-src" && go build -o "$work/bin/vxlint" ./lint/cmd/vxlint)
  git worktree remove --force "$work/vxc-src"
fi
(cd "$work" && GOWORK=off GOBIN="$work/bin" go install honnef.co/go/tools/cmd/staticcheck@v0.8.2)

if [ -n "${K8S_SRC:-}" ]; then
  k8s=$K8S_SRC
  k8s_sha=local
else
  k8s=$work/kubernetes
  mkdir -p "$k8s"
  git -C "$k8s" init -q
  git -C "$k8s" fetch -q --depth 1 https://github.com/kubernetes/kubernetes.git "$k8s_ref"
  git -C "$k8s" checkout -q --detach FETCH_HEAD
  k8s_sha=$(git -C "$k8s" rev-parse HEAD)
fi

go tool vet help | awk '/^Registered analyzers:/{f=1;next} f&&/^    [a-z]/{print $1}' >"$work/vet-analyzers.txt"
{
  echo 'version: "2"'
  echo 'run:'
  echo '  timeout: 120m'
  echo 'linters:'
  echo '  default: none'
  echo '  enable: [govet]'
  echo '  settings:'
  echo '    govet:'
  echo '      disable-all: true'
  echo "      enable: [$(paste -sd, "$work/vet-analyzers.txt" | sed 's/,/, /g')]"
  echo '  exclusions:'
  echo '    generated: disable'
  echo 'issues:'
  echo '  max-issues-per-linter: 0'
  echo '  max-same-issues: 0'
  echo '  uniq-by-line: false'
} >"$work/vet.yml"

sc_checks='all,-QF*,-ST1000,-ST1003,-ST1016,-ST1020,-ST1021,-ST1022'
{
  echo 'version: "2"'
  echo 'run:'
  echo '  timeout: 120m'
  echo 'linters:'
  echo '  default: none'
  echo '  enable: [staticcheck]'
  echo '  settings:'
  echo '    staticcheck:'
  echo "      checks: [\"${sc_checks//,/\", \"}\"]"
  echo '  exclusions:'
  echo '    generated: disable'
  echo 'issues:'
  echo '  max-issues-per-linter: 0'
  echo '  max-same-issues: 0'
  echo '  uniq-by-line: false'
} >"$work/sa.yml"

{
  echo "go: $(go version)"
  echo "vxc_ref: $vxc_ref ($vxc_sha)"
  echo "kubernetes: $k8s_ref ($k8s_sha)"
  echo "staticcheck: $("$work/bin/staticcheck" -version)"
  echo "runner: $(nproc) cpus, $(awk '/MemTotal/{printf "%d MiB", $2/1024}' /proc/meminfo)"
  echo "vet analyzers ($(wc -l <"$work/vet-analyzers.txt")): $(paste -sd' ' "$work/vet-analyzers.txt")"
  echo "staticcheck checks: $sc_checks"
} | tee "$work/context.txt"

cache_dir() { echo "$work/cache/$1"; }

wipe() { rm -rf "$(cache_dir "$1")"; mkdir -p "$(cache_dir "$1")/go" "$(cache_dir "$1")/tool"; }

cmd_for() {
  local label=$1 c
  c=$(cache_dir "$label")
  case $label in
    go-vet) echo "go vet -json ./..." ;;
    vxlint-govet) echo "$work/bin/vxlint -c $work/vet.yml -rules none -typed govet -format json -cache-dir $c/tool ." ;;
    staticcheck) echo "$work/bin/staticcheck -f json -checks $sc_checks ./..." ;;
    vxlint-staticcheck) echo "$work/bin/vxlint -c $work/sa.yml -rules none -typed staticcheck -format json -cache-dir $c/tool ." ;;
  esac
}

kind_for() {
  case $1 in
    go-vet) echo vet ;;
    staticcheck) echo sc ;;
    *) echo vx ;;
  esac
}

cell() {
  local part=$1 label=$2 mode=$3 i=$4 c out tf mem base_kb min_kb start end rc rss
  c=$(cache_dir "$label")
  [ "$mode" = cold ] && wipe "$label"
  out=$work/raw/$label.$mode.$i.out
  tf=$work/raw/$label.$mode.$i.time
  mem=$work/raw/$label.$mode.$i.mem
  base_kb=$(awk '/^MemAvailable:/{print $2}' /proc/meminfo)
  (while :; do awk '/^MemAvailable:/{print $2}' /proc/meminfo; sleep 0.5; done >"$mem") &
  local sampler=$!
  start=$(date +%s.%N)
  rc=0
  (cd "$k8s" && env GOCACHE="$c/go" XDG_CACHE_HOME="$c/tool" "${TIME_BIN:-/usr/bin/time}" -v -o "$tf" $(cmd_for "$label") >"$out" 2>"$out.err") || rc=$?
  end=$(date +%s.%N)
  kill "$sampler" 2>/dev/null || true
  wait "$sampler" 2>/dev/null || true
  min_kb=$(sort -n "$mem" | head -1)
  rss=$(awk -F': ' '/Maximum resident set size/{print $2}' "$tf")
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$part" "$label" "$mode" "$i" \
    "$(awk -v s="$start" -v e="$end" 'BEGIN{printf "%.2f", e-s}')" "$rss" "$(((base_kb - min_kb) / 1024))" "$rc" >>"$work/cells.tsv"
  tail -n 1 "$work/cells.tsv"
}

pair() {
  local part=$1 a=$2 b=$3 i
  wipe "$a"
  wipe "$b"
  for i in $(seq 1 "$runs"); do
    cell "$part" "$a" cold "$i"
    cell "$part" "$b" cold "$i"
  done
  for i in $(seq 1 "$runs"); do
    cell "$part" "$a" warm "$i"
    cell "$part" "$b" warm "$i"
  done
  for label in "$a" "$b"; do
    python3 -I "$here/k8s-vet-bench-norm.py" "$(kind_for "$label")" "$work/raw/$label.warm.$runs.out" "$k8s" >"$work/findings/$label.txt"
    echo "$label findings: $(wc -l <"$work/findings/$label.txt")"
  done
  rm -rf "$(cache_dir "$a")" "$(cache_dir "$b")"
}

case $part in
  vet | both) pair vet go-vet vxlint-govet ;;
esac
case $part in
  staticcheck | both) pair staticcheck staticcheck vxlint-staticcheck ;;
esac

{
  echo "## kubernetes vet and staticcheck against vxlint native"
  echo
  echo '```'
  cat "$work/context.txt"
  echo '```'
  echo
  python3 -I "$here/k8s-vet-bench-summary.py" "$work"
} | tee "$work/summary.md"
[ -z "${GITHUB_STEP_SUMMARY:-}" ] || cp "$work/summary.md" "$GITHUB_STEP_SUMMARY"
echo "$work" >"$base/work-path"
