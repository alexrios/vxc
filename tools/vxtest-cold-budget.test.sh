#!/bin/sh
set -eu
tool=$(cd "$(dirname "$0")" && pwd)/vxtest-cold-budget.py
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail=0
run() {
  name=$1 want=$2 times=$3 parity=$4
  printf '%s\n' "$times" >"$tmp/times.txt"
  printf '%s\n' "$parity" >"$tmp/parity.txt"
  got=0
  python3 "$tool" "$tmp" >/dev/null || got=$?
  if [ "$got" != "$want" ]; then
    echo "FAIL $name: exit $got, want $want" >&2
    fail=1
  fi
}
good='o/r go 1 10 40 1 0
o/r vx 1 9 38 1 0
o/r vx 2 9.5 39 1 0
o/r go 2 10 40 1 0
o/r go 3 10.5 41 1 0
o/r vx 3 9 38 1 0'
same='o/r 1 parity same events=3 go_exit=0 vx_exit=0'
run within-budget 0 "$good" "$same"
run slower-wall 1 "$(echo "$good" | sed 's/^o\/r vx \([0-9]\) 9[.0-9]* /o\/r vx \1 12 /')" "$same"
run higher-cpu 1 "$(echo "$good" | sed 's/^o\/r vx \([0-9]\) \([0-9.]*\) 3[89] /o\/r vx \1 \2 52 /')" "$same"
run outcome-differs 1 "$good" 'o/r 1 parity DIFF go_events=3 vx_events=2'
run no-parity 1 "$good" ''
pool() {
  name=$1 want=$2 r1=$3 r2=$4
  mkdir -p "$tmp/r1" "$tmp/r2"
  printf '%s\n' "$r1" >"$tmp/r1/times.txt"
  printf '%s\n' "$r2" >"$tmp/r2/times.txt"
  printf '%s\n' "$same" >"$tmp/r1/parity.txt"
  printf '%s\n' "$same" >"$tmp/r2/parity.txt"
  got=0
  python3 "$tool" "$tmp/r1:$tmp/r2" >/dev/null || got=$?
  if [ "$got" != "$want" ]; then
    echo "FAIL $name: exit $got, want $want" >&2
    fail=1
  fi
}
rows() {
  printf 'o/r go 1 10 40 1 0\no/r vx 1 %s %s 1 0\no/r go 2 10 40 1 0\no/r vx 2 %s %s 1 0\no/r go 3 10 40 1 0\no/r vx 3 %s %s 1 0\n' "$@"
}
bad=$(rows 12 60 12 60 12 60)
ok=$(rows 9 38 9 38 9 38)
noisy=$(rows 12 60 9 38 9 38)
pool real-regression-both-rounds-over 1 "$bad" "$bad"
pool one-off-noisy-round-then-clean-round 0 "$noisy" "$ok"
pool bad-round-1-clean-round-2-still-over 1 "$bad" "$(rows 12 60 9 38 12 60)"
aa() {
  name=$1 want=$2 vx2=$3
  printf 'o/r go 1 10 40 1 0\no/r vx 1 12 40 1 0\no/r vx2 1 %s 40 1 0\n' "$vx2" >"$tmp/times.txt"
  printf '%s\n' "$same" >"$tmp/parity.txt"
  got=0
  python3 "$tool" "$tmp" >/dev/null || got=$?
  if [ "$got" != "$want" ]; then
    echo "FAIL $name: exit $got, want $want" >&2
    fail=1
  fi
}
aa quiet-aa-keeps-the-floor-limit 1 12
aa noisy-aa-widens-the-limit 0 9
exit $fail
