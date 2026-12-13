#!/usr/bin/env bash
set -uo pipefail
[ $# -eq 2 ] || { echo "usage: tools/timed.sh <label> <command>" >&2; exit 2; }
label=$1
start=$SECONDS
bash -c "$2"
rc=$?
secs=$((SECONDS - start))
echo "gate-step: $label ${secs}s (exit $rc)" >&2
if [ -n "${GATE_STEPS_FILE:-}" ]; then
  printf '{"step":"%s","secs":%d,"exit":%d}\n' "$label" "$secs" "$rc" >>"$GATE_STEPS_FILE"
fi
exit $rc
