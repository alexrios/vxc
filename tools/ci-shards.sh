#!/usr/bin/env bash
set -euo pipefail
root=$(git rev-parse --show-toplevel)
cd "$root"
spec=${CI_SHARDS_SPEC:-.github/test-shards.txt}
durations=${CI_SHARD_DURATIONS:-shard-durations.json}
usage="usage: tools/ci-shards.sh check | matrix | pkgs <shard> | tests <shard> | run <shard> | rest | affected < paths"

runs() { mise tasks info test --json | jq -r '.run[]'; }
suites() { runs | grep -E '(^|&& )(\.\./)*\.bin/vxtest --all ' || true; }

suite_dir() { case "$1" in "cd "*" && "*) local d=${1#cd }; echo "${d%% && *}" ;; *) echo . ;; esac; }
suite_pats() { local s=${1#*vxtest --all }; echo "${s%% -- *}"; }
suite_flags() { echo "${1#* -- }"; }

universe() {
  local line dir
  while IFS= read -r line; do
    dir=$(suite_dir "$line")
    (cd "$dir" && go list -e -f '{{.Dir}}' $(suite_pats "$line")) | sed "s#^$root/##" | while IFS= read -r p; do printf '%s %s\n' "$p" "$dir"; done
  done < <(suites)
}

assign() {
  awk 'NR == FNR { if (NF == 0) next; n++; name[n] = $1; pat[n] = $2; next }
  {
    p = $1; best = 0; top = -1; tie = 0
    for (i = 1; i <= n; i++) {
      q = pat[i]
      if (q ~ /\/\.\.\.$/) { r = substr(q, 1, length(q) - 4); if (p != r && index(p, r "/") != 1) continue; s = 2 * length(r) }
      else if (p == q) s = 2 * length(q) + 1
      else continue
      if (s > top) { top = s; best = i; tie = 0 } else if (s == top) tie = 1
    }
    print p, $2, (best ? name[best] : "-"), tie
  }' "$spec" <(universe)
}

check() {
  local table fail=0
  table=$(assign)
  [ -n "$table" ] || { echo "ci-shards: mise run test lists no vxtest suite" >&2; exit 1; }
  if dup=$(awk 'NF { print $2 }' "$spec" | sort | uniq -d) && [ -n "$dup" ]; then echo "ci-shards: pattern listed twice in $spec: $dup" >&2; fail=1; fi
  if miss=$(awk '$3 == "-" { print $1 }' <<<"$table") && [ -n "$miss" ]; then echo "ci-shards: packages of mise run test in no shard of $spec:" >&2; echo "$miss" >&2; fail=1; fi
  if two=$(awk '$4 == 1 { print $1 }' <<<"$table") && [ -n "$two" ]; then echo "ci-shards: packages matched by two shards:" >&2; echo "$two" >&2; fail=1; fi
  if empty=$(awk 'NF { print $1 }' "$spec" | sort -u | while read -r s; do awk -v s="$s" '$3 == s { f = 1 } END { exit !f }' <<<"$table" || echo "$s"; done) && [ -n "$empty" ]; then echo "ci-shards: shards with no package: $empty" >&2; fail=1; fi
  if mixed=$(awk '$3 != "-" { d[$3] = d[$3] == "" || d[$3] == $2 ? $2 : "mixed" } END { for (s in d) if (d[s] == "mixed") print s }' <<<"$table") && [ -n "$mixed" ]; then echo "ci-shards: shards spanning two suites: $mixed" >&2; fail=1; fi
  [ $fail = 0 ] || exit 1
  awk '{ c[$3]++ } END { for (s in c) printf "%s %d\n", s, c[s] }' <<<"$table" | sort >&2
  echo "ci-shards: $(wc -l <<<"$table") packages, each in exactly one shard" >&2
}

expand() {
  awk 'NR == FNR { if ($3 ~ /^split=/) n[$1] = substr($3, 7); next }
  { if ($0 in n) for (i = 1; i <= n[$0]; i++) print $0 "@" i "of" n[$0]; else print }' "$spec" -
}

shard_tests() {
  local pkg=$1 part=$2 parts=$3 line dir files
  line=$(go list -f '{{.Dir}} {{join .TestGoFiles " "}} {{join .XTestGoFiles " "}}' "$pkg")
  dir=${line%% *}
  files=${line#* }
  [ -n "${files// /}" ] || return 0
  (cd "$dir" && awk -v part="$part" -v parts="$parts" '
    FNR == 1 { cur = "" }
    /^func / { cur = ""; if (match($0, /^func (Test([A-Z0-9_][A-Za-z0-9_]*)?|Example[A-Za-z0-9_]*)\(/)) { cur = substr($0, 6, RLENGTH - 6); if (!(cur in w)) order[++n] = cur } }
    cur != "" { w[cur]++ }
    END {
      for (i = 2; i <= n; i++) { v = order[i]; j = i - 1; while (j >= 1 && (w[order[j]] < w[v] || (w[order[j]] == w[v] && order[j] > v))) { order[j + 1] = order[j]; j-- } order[j + 1] = v }
      for (i = 1; i <= n; i++) {
        if (part == "") { print order[i]; continue }
        best = 1
        for (k = 2; k <= parts; k++) if (load[k] < load[best]) best = k
        load[best] += w[order[i]]
        if (best == part) print order[i]
      }
    }' $files)
}

longest_first() {
  if [ ! -s "$durations" ]; then cat; return; fi
  jq -r --slurpfile d "$durations" -R '[., ($d[0][.] // null)] | @tsv' | awk -F'\t' '{ n++; if ($2 == "") print 0, n, $1; else print 1, -$2, n, $1 }' | sort -k1,1n -k2,2n -k3,3n | awk '{ print $NF }'
}

reached() {
  case "${CI_AFFECTED-all}" in all) cat; return ;; esac
  awk -v list="$CI_AFFECTED" 'BEGIN { n = split(list, a, " "); for (i = 1; i <= n; i++) { if (a[i] ~ /\/\.\.\.$/) pre[substr(a[i], 1, length(a[i]) - 3)] = 1; else want[a[i]] = 1 } }
  { if ($1 in want) { print; next } for (q in pre) if (index($1 "/", q) == 1) { print; next } }'
}

shard_pkgs() { assign | reached | awk -v s="$1" '$3 == s { print $2, $1 }'; }

affected() {
  local paths mods mp md out rest p pkgs=""
  paths=$(cat)
  mods=$(printf '%s\n' "$paths" | tools/changed-modules.sh "$root") || { echo all; return; }
  [ -n "$mods" ] || return 0
  while read -r mp md; do
    grep -qx "$md" <<<"$mods" || continue
    out=$(printf '%s\n' "$paths" | tools/affected-packages.sh "$root" "$md") || { echo all; return; }
    rest=$(tail -n +2 <<<"$out")
    if grep -qx './...' <<<"$rest"; then pkgs="$pkgs $md/..."; continue; fi
    while IFS= read -r p; do
      [ -n "$p" ] || continue
      case "$p" in "$mp") pkgs="$pkgs $md" ;; "$mp"/*) pkgs="$pkgs $md/${p#"$mp"/}" ;; *) echo all; return ;; esac
    done <<<"$rest"
  done < <(tools/modules.sh)
  echo "${pkgs# }"
}

split_of() {
  case "$1" in
    *@*of*) local base=${1%@*} frac=${1##*@}; echo "$base ${frac%of*} ${frac#*of}" ;;
    *) echo "$1" ;;
  esac
}

run() {
  local rows dir line flags="" shard part="" parts="" re=""
  read -r shard part parts <<<"$(split_of "$1")"
  rows=$(shard_pkgs "$shard")
  if [ -z "$rows" ]; then
    [ "${CI_AFFECTED-all}" = all ] || { echo "ci-shards: $1: the change reaches no package of this shard" >&2; exit 0; }
    echo "ci-shards: no package in shard $1" >&2
    exit 1
  fi
  dir=$(head -n1 <<<"$rows" | cut -d' ' -f1)
  while IFS= read -r line; do [ "$(suite_dir "$line")" = "$dir" ] && flags=$(suite_flags "$line"); done < <(suites)
  [ "${CI_RACE:-true}" = true ] || flags=$(sed -E 's/(^| )-race( |$)/\1/' <<<"$flags")
  local pkgs
  pkgs=$(cut -d' ' -f2 <<<"$rows" | awk -v d="$dir" 'd == "." { print "./" $0; next } $0 == d { print "."; next } { print "./" substr($0, length(d) + 2) }')
  if [ -n "$part" ]; then
    [ "$(wc -l <<<"$pkgs")" -eq 1 ] || { echo "ci-shards: $1: a split shard holds exactly one package" >&2; exit 1; }
    local names
    names=$(cd "$dir" && shard_tests "$pkgs" "$part" "$parts" | paste -sd'|')
    [ -n "$names" ] || { echo "ci-shards: $1: no test falls in part $part of $parts" >&2; exit 1; }
    re="^($names)\$"
    flags="$flags -run $re"
  fi
  echo "ci-shards: $1: $(wc -l <<<"$pkgs") packages in $dir, go test flags: $flags" >&2
  cd "$dir" && exec "$root/.bin/vxtest" --all $pkgs -- $flags
}

rest() {
  local line
  while IFS= read -r line; do
    grep -Eq '(^|&& )(\.\./)*\.bin/vxtest --all ' <<<"$line" && continue
    echo "ci-shards: $line" >&2
    (cd "$root" && sh -c "$line")
  done < <(runs)
}

case "${1:-}" in
  check) check ;;
  matrix) check; if [ "${CI_AFFECTED-all}" = all ]; then awk 'NF { print $1 }' "$spec"; else assign | reached | awk '{ print $3 }'; fi | awk '!seen[$0]++' | expand | longest_first | jq -R . | jq -cs . ;;
  affected) affected ;;
  tests) [ -n "${2:-}" ] || { echo "$usage" >&2; exit 2; }; read -r sh part parts <<<"$(split_of "$2")"; row=$(shard_pkgs "$sh"); [ "$(wc -l <<<"$row")" -eq 1 ] || { echo "ci-shards: $2: tests lists a one-package shard" >&2; exit 1; }; d=${row%% *}; pk=${row#* }; (cd "$d" && shard_tests "./${pk#"$d"/}" "$part" "$parts") ;;
  pkgs) [ -n "${2:-}" ] || { echo "$usage" >&2; exit 2; }; shard_pkgs "$2" | cut -d' ' -f2 ;;
  run) [ -n "${2:-}" ] || { echo "$usage" >&2; exit 2; }; run "$2" ;;
  rest) rest ;;
  *) echo "$usage" >&2; exit 2 ;;
esac
