#!/usr/bin/env bash
set -uo pipefail
usage="usage: tools/ci-parallel.sh <jobs> <label=command>..."
[ $# -ge 2 ] || { echo "$usage" >&2; exit 2; }
jobs=$1
shift
case "$jobs" in '' | *[!0-9]* | 0) echo "$usage" >&2; exit 2 ;; esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

labels=()
n=0
running=0
for spec in "$@"; do
  case "$spec" in *=*) ;; *) echo "ci-parallel: not label=command: $spec" >&2; exit 2 ;; esac
  n=$((n + 1))
  labels[n]=${spec%%=*}
  (
    start=$SECONDS
    bash -c "${spec#*=}" >"$tmp/$n.log" 2>&1
    rc=$?
    echo "$((SECONDS - start))" >"$tmp/$n.secs"
    echo "$rc" >"$tmp/$n.rc"
  ) &
  running=$((running + 1))
  if [ "$running" -ge "$jobs" ]; then wait -n; running=$((running - 1)); fi
done
wait

fail=0
for i in $(seq 1 "$n"); do
  rc=$(cat "$tmp/$i.rc")
  echo "::group::${labels[i]} ($(cat "$tmp/$i.secs")s, exit $rc)"
  cat "$tmp/$i.log"
  echo "::endgroup::"
  if [ "$rc" != 0 ]; then fail=1; echo "::error title=${labels[i]}::${labels[i]} failed with exit $rc"; fi
done
for i in $(seq 1 "$n"); do
  rc=$(cat "$tmp/$i.rc")
  printf 'ci-parallel: %-20s %-4s %5ss\n' "${labels[i]}" "$([ "$rc" = 0 ] && echo ok || echo FAIL)" "$(cat "$tmp/$i.secs")"
done
exit $fail
