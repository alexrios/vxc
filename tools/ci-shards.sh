#!/usr/bin/env bash
set -euo pipefail
root=$(git rev-parse --show-toplevel)
cd "$root"
spec=${CI_SHARDS_SPEC:-.github/test-shards.txt}
durations=${CI_SHARD_DURATIONS:-shard-durations.json}
group_secs=${CI_GROUP_SECS:-1500}
unknown_secs=${CI_UNKNOWN_SECS:-300}
vxtest=${CI_VXTEST:-$root/.bin/vxtest}
usage="usage: tools/ci-shards.sh check | balance | matrix | groups | pkgs <shard> | tests <shard> | run <group> | rest | affected < paths | select"

runs() { mise tasks info test --json | jq -r '.run[]'; }
suites() { runs | grep -E '(^|&& )(\.\./)*\.bin/vxtest --all ' || true; }

suite_dir() { case "$1" in "cd "*" && "*) local d=${1#cd }; echo "${d%% && *}" ;; *) echo . ;; esac; }
suite_pats() { local s=${1#*vxtest --all }; echo "${s%% -- *}"; }
suite_flags() { echo "${1#* -- }"; }

run_flags() {
  local f
  f=$(sed -E 's/(^| )-count=1( |$)/\1/g' <<<"$1")
  [ "${CI_RACE:-true}" = true ] || f=$(sed -E 's/(^| )-race( |$)/\1/' <<<"$f")
  echo "$f"
}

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
  local wf=${CI_TEST_WEIGHTS:-$root/.github/test-weights.txt} key=${dir#"$root"/} wfile=()
  [ ! -f "$wf" ] || wfile=("$wf")
  (cd "$dir" && awk -v part="$part" -v parts="$parts" -v key="$key" -v wf="$wf" '
    FILENAME == wf { if ($1 == key) { m[$2] = $3; haveweights = 1 } next }
    FNR == 1 { cur = "" }
    /^func / { cur = ""; if (match($0, /^func (Test([A-Z0-9_][A-Za-z0-9_]*)?|Example[A-Za-z0-9_]*)\(/)) { cur = substr($0, 6, RLENGTH - 6); if (!(cur in w)) order[++n] = cur } }
    cur != "" { w[cur]++ }
    END {
      if (haveweights) for (t in w) w[t] = (t in m) ? m[t] : 0.5
      for (i = 2; i <= n; i++) { v = order[i]; j = i - 1; while (j >= 1 && (w[order[j]] < w[v] || (w[order[j]] == w[v] && order[j] > v))) { order[j + 1] = order[j]; j-- } order[j + 1] = v }
      for (i = 1; i <= n; i++) {
        if (part == "") { print order[i]; continue }
        best = 1
        for (k = 2; k <= parts; k++) if (load[k] < load[best]) best = k
        load[best] += w[order[i]]
        if (best == part) print order[i]
      }
    }' "${wfile[@]}" $files)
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

items() { awk 'NF { print $1 }' "$spec" | awk '!seen[$0]++' | expand; }

groups() {
  local table
  table=$(assign)
  { if [ -s "$durations" ]; then jq -r 'to_entries[] | "D \(.key) \(.value)"' "$durations"; fi
    awk '{ t[$3]++ } END { for (s in t) print "C", s, t[s] }' <<<"$table"
    if [ "${CI_AFFECTED-all}" != all ]; then reached <<<"$table" | awk '{ r[$3]++ } END { for (s in r) print "R", s, r[s] }'; fi
    items | sed 's/^/I /'; } | awk -v target="$group_secs" -v unk="$unknown_secs" -v secs="${CI_GROUPS_SECS:-0}" -v narrow="$([ "${CI_AFFECTED-all}" != all ] && echo 1 || echo 0)" '
    $1 == "D" { d[$2] = $3; next }
    $1 == "C" { c[$2] = $3; next }
    $1 == "R" { r[$2] = $3; next }
    {
      it = $2; base = it; parts = 1
      if (it ~ /@[0-9]+of[0-9]+$/) { sub(/@.*$/, "", base); parts = it; sub(/^.*of/, "", parts) }
      frac = 1
      if (narrow) { if (!(base in r)) next; frac = r[base] / c[base]; if (frac < 0.05) frac = 0.05 }
      w[it] = ((it in d) ? d[it] : (base in d) ? d[base] / parts : unk) * frac
      order[++n] = it; total += w[it]
    }
    END {
      if (!n) exit
      g = int((total + target - 1) / target); if (g < 1) g = 1
      for (i = 2; i <= n; i++) { v = order[i]; j = i - 1; while (j >= 1 && (w[order[j]] < w[v] || (w[order[j]] == w[v] && order[j] > v))) { order[j + 1] = order[j]; j-- } order[j + 1] = v }
      for (;;) {
        for (k = 1; k <= g; k++) load[k] = 0
        mx = 0
        for (i = 1; i <= n; i++) { best = 1; for (k = 2; k <= g; k++) if (load[k] < load[best]) best = k; load[best] += w[order[i]]; at[i] = best; if (load[best] > mx) mx = load[best] }
        if (mx <= target || g >= n) break
        g++
      }
      for (i = 1; i <= n; i++) if (secs) print "g" at[i], order[i], int(w[order[i]]); else print "g" at[i], order[i]
    }' | sort -k1.2,1n -k2,2
}

balance() {
  local rows unknown
  rows=$(CI_AFFECTED=all CI_GROUPS_SECS=1 groups)
  [ -n "$rows" ] || { echo "ci-shards: no groups to balance" >&2; exit 1; }
  unknown=$(awk '{ print $2 }' <<<"$rows" | while read -r it; do b=${it%@*}; jq -e --arg i "$it" --arg b "$b" 'has($i) or has($b)' "$durations" >/dev/null || echo "$it"; done)
  [ -z "$unknown" ] || { echo "ci-shards: shards with no recorded duration in $durations: $unknown" >&2; exit 1; }
  awk -v budget="$group_secs" -v ratio="${CI_BALANCE_RATIO:-1.25}" '
    { s[$1] += $3; if ($3 > budget) { print "ci-shards: " $2 " alone takes " $3 "s, over the " budget "s budget" > "/dev/stderr"; bad = 1 } }
    END {
      for (g in s) { n++; t += s[g]; if (s[g] > mx) mx = s[g] }
      mean = t / n
      printf "ci-shards: %d groups, max %ds, mean %ds, max/mean %.2f\n", n, mx, mean, mx / mean > "/dev/stderr"
      if (mx > budget) { print "ci-shards: the longest group is over the " budget "s budget" > "/dev/stderr"; bad = 1 }
      if (mx > ratio * mean) { print "ci-shards: the longest group is over " ratio " times the mean" > "/dev/stderr"; bad = 1 }
      exit bad
    }' <<<"$rows"
}

in_list() {
  awk -v list="$2" 'BEGIN { n = split(list, a, " "); for (i = 1; i <= n; i++) { if (a[i] ~ /\/\.\.\.$/) pre[substr(a[i], 1, length(a[i]) - 3)] = 1; else want[a[i]] = 1 } }
  $0 in want { print; next } { for (q in pre) if (index($0 "/", q) == 1) { print; next } }' <<<"$1"
}

select_pkgs() {
  local base=${CI_BASE:-} line dir pats flags json mods rows p recorded="" unrecorded="" files aff
  [ -n "$base" ] && [ -x "$vxtest" ] || return 1
  mods=$(tools/modules.sh)
  while IFS= read -r line; do
    dir=$(suite_dir "$line")
    pats=$(suite_pats "$line")
    flags=$(run_flags "$(suite_flags "$line")")
    json=$(cd "$dir" && "$vxtest" -dry-run -format json -since "$base" $pats -- $flags 2>/dev/null) || return 1
    jq -e '.schema == "vxtest.plan/v1" and (.result | has("all"))' <<<"$json" >/dev/null || return 1
    if jq -e '.result.all' <<<"$json" >/dev/null; then
      for p in $pats; do
        p=${p#./}
        case "$dir" in .) recorded="$recorded $p" ;; *) recorded="$recorded $dir/$p" ;; esac
      done
      continue
    fi
    rows=$(jq -r '.result.selected[] | "\(.trigger.class // "-") \(.package)"' <<<"$json" | awk 'NR == FNR { mp[++n] = $1; md[n] = $2; next }
      { best = 0; for (i = 1; i <= n; i++) if (($2 == mp[i] || index($2, mp[i] "/") == 1) && (!best || length(mp[i]) > length(mp[best]))) best = i
        if (!best) { print "? ?"; next }
        print $1, ($2 == mp[best]) ? md[best] : md[best] "/" substr($2, length(mp[best]) + 2) }' <(printf '%s\n' "$mods") -)
    case "$rows" in *"?"*) return 1 ;; esac
    recorded="$recorded $(awk '$1 != "unrecorded" { print $2 }' <<<"$rows" | paste -sd' ')"
    unrecorded="$unrecorded $(awk '$1 == "unrecorded" { print $2 }' <<<"$rows" | paste -sd' ')"
  done < <(suites)
  if [ -n "${unrecorded// /}" ]; then
    files=${CI_CHANGED-$(git diff --name-only --no-renames "$base" HEAD)}
    aff=$(affected <<<"$files")
    if [ "$aff" = all ]; then recorded="$recorded $unrecorded"; else recorded="$recorded $(in_list "$(tr ' ' '\n' <<<"$unrecorded" | grep .)" "$aff" | paste -sd' ')"; fi
  fi
  tr ' ' '\n' <<<"$recorded" | grep . | sort -u | paste -sd' ' || true
}

split_of() {
  case "$1" in
    *@*of*) local base=${1%@*} frac=${1##*@}; echo "$base ${frac%of*} ${frac#*of}" ;;
    *) echo "$1" ;;
  esac
}

matrix() { groups | awk '{ print $1 }' | uniq | jq -R . | jq -cs .; }

untraced() {
  local dir=$1 p rel
  p=${2#./}
  [ "$p" = . ] && p=""
  rel=${dir#.}
  rel=${rel#/}
  rel=${rel:+$rel/}$p
  [ -f "$root/.github/test-untraced.txt" ] && grep -qxF -- "${rel%/}" "$root/.github/test-untraced.txt"
}

vxtest_call() {
  local dir=$1 flags traced="" bare="" rc=0 p
  flags=$(run_flags "$2")
  for p in $3; do
    if untraced "$dir" "$p"; then bare="$bare $p"; else traced="$traced $p"; fi
  done
  if [ -n "$traced" ]; then
    echo "ci-shards: $dir: vxtest --all $(wc -w <<<"$traced") packages, go test flags: $flags $4" >&2
    (cd "$dir" && "$vxtest" --all $traced -- $flags $4) || rc=1
  fi
  if [ -n "$bare" ]; then
    flags="$flags -count=1"
    echo "ci-shards: $dir: vxtest --all$bare, go test flags: $flags $4 (they trace themselves: no result cache, so no tracer around them)" >&2
    (cd "$dir" && "$vxtest" --all $bare -- $flags $4) || rc=1
  fi
  return $rc
}

launch() {
  while [ "$(jobs -rp | wc -l)" -ge "${CI_JOBS:-1}" ]; do wait -n || rc=1; done
  vxtest_call "$@" &
}

run() {
  local its it shard part parts rows dir line flags pkgs names re rc=0 ran=0 d
  local -A whole=() wflags=()
  local started=$SECONDS est
  its=$(groups | awk -v g="$1" '$1 == g { print $2 }')
  [ -n "$its" ] || { echo "ci-shards: no group $1" >&2; exit 1; }
  while IFS= read -r it; do
    read -r shard part parts <<<"$(split_of "$it")"
    rows=$(shard_pkgs "$shard")
    [ -n "$rows" ] || continue
    dir=$(head -n1 <<<"$rows" | cut -d' ' -f1)
    flags=""
    while IFS= read -r line; do [ "$(suite_dir "$line")" = "$dir" ] && flags=$(suite_flags "$line"); done < <(suites)
    pkgs=$(cut -d' ' -f2 <<<"$rows" | awk -v d="$dir" 'd == "." { print "./" $0; next } $0 == d { print "."; next } { print "./" substr($0, length(d) + 2) }')
    ran=1
    if [ -n "$part" ]; then
      [ "$(wc -l <<<"$pkgs")" -eq 1 ] || { echo "ci-shards: $it: a split shard holds exactly one package" >&2; exit 1; }
      names=$(cd "$dir" && shard_tests "$pkgs" "$part" "$parts" | paste -sd'|')
      [ -n "$names" ] || { echo "ci-shards: $it: no test falls in part $part of $parts" >&2; exit 1; }
      re="^($names)\$"
      launch "$dir" "$flags" "$pkgs" "-run $re"
    else
      whole[$dir]="${whole[$dir]-} $(tr '\n' ' ' <<<"$pkgs")"
      wflags[$dir]=$flags
    fi
  done <<<"$its"
  for d in "${!whole[@]}"; do launch "$d" "${wflags[$d]}" "${whole[$d]}" ""; done
  while [ -n "$(jobs -rp)" ]; do wait -n || rc=1; done
  if [ "$ran" = 0 ]; then
    [ "${CI_AFFECTED-all}" = all ] || { echo "ci-shards: $1: the change reaches no package of this group" >&2; exit 0; }
    echo "ci-shards: no package in group $1" >&2
    exit 1
  fi
  if [ "${CI_AFFECTED-all}" = all ] && [ "${CI_RACE:-true}" = true ]; then
    est=$(CI_GROUPS_SECS=1 groups | awk -v g="$1" '$1 == g { t += $3 } END { print int(t) }')
    drift "$1" "$est" $((SECONDS - started)) || rc=1
  fi
  exit $rc
}

drift() {
  awk -v g="$1" -v est="$2" -v got="$3" -v ratio="${CI_DRIFT_RATIO:-1.5}" 'BEGIN {
    if (est > 0 && (got > ratio * est || got * ratio < est)) {
      printf "::error::ci-shards: group %s ran %ds, recorded %ds: refresh shard-durations.json (drift beyond %.1fx)\n", g, got, est, ratio > "/dev/stderr"; exit 1
    }
    printf "ci-shards: group %s ran %ds, recorded %ds\n", g, got, est > "/dev/stderr"
  }'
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
  balance) balance ;;
  matrix) check; matrix ;;
  groups) groups ;;
  select) select_pkgs ;;
  affected) affected ;;
  tests) [ -n "${2:-}" ] || { echo "$usage" >&2; exit 2; }; read -r sh part parts <<<"$(split_of "$2")"; row=$(shard_pkgs "$sh"); [ "$(wc -l <<<"$row")" -eq 1 ] || { echo "ci-shards: $2: tests lists a one-package shard" >&2; exit 1; }; d=${row%% *}; pk=${row#* }; (cd "$d" && shard_tests "./${pk#"$d"/}" "$part" "$parts") ;;
  pkgs) [ -n "${2:-}" ] || { echo "$usage" >&2; exit 2; }; shard_pkgs "$2" | cut -d' ' -f2 ;;
  run) [ -n "${2:-}" ] || { echo "$usage" >&2; exit 2; }; run "$2" ;;
  rest) rest ;;
  *) echo "$usage" >&2; exit 2 ;;
esac
