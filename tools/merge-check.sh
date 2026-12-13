#!/bin/sh
set -eu
cd "$(git rev-parse --show-toplevel)"
here=$(pwd)
common=$(cd "$(git rev-parse --git-common-dir)" && pwd)
full=false
[ "${1:-}" = --full ] && { full=true; shift; }
head=""; base=""
case "${1:-}" in
  --head)
    head=$(git rev-parse --verify "$2^{commit}")
    [ "${3:-}" = --base ] && base=$(git rev-parse --verify "$4^{commit}") ;;
  *)
    set -- $(gh pr view ${1:+"$1"} --json number,headRefOid,baseRefName --jq '"\(.number) \(.headRefOid) \(.baseRefName)"')
    git fetch -q origin "$3" "+refs/pull/$1/head:refs/merge-check/pr-$1"
    head=$2; base=$(git rev-parse "origin/$3") ;;
esac
[ -n "$base" ] || { git fetch -q origin main; base=$(git rev-parse origin/main); }
if [ -f "$common/info/attributes" ] && grep -Eq '(^|[[:space:]])merge=' "$common/info/attributes"; then
  echo "merge-check: refusing to run: $common/info/attributes sets a merge= driver that GitHub ignores and that can hide a conflict" >&2
  exit 2
fi
mkdir -p "$common/merge-check"
report="$common/merge-check/$head.json"
wt="$common/merge-check/wt-$head"
log="$common/merge-check/$head.log"
git worktree remove --force "$wt" 2>/dev/null || true
git worktree add -q --detach "$wt" "$base"
trap 'rm -f "$log"; git worktree remove --force "$wt" 2>/dev/null || rm -rf "$wt"' EXIT INT TERM

paths=$(git -c core.quotePath=false diff --name-only "$base...$head" 2>/dev/null || git -c core.quotePath=false diff --name-only "$base" "$head")
checks=""; ok=true
record() { checks="$checks${checks:+,}\"$(printf '%s' "$1" | tr '\t\n' '  ' | tr -d '\000-\010\013-\037' | sed 's/\\/\\\\/g; s/"/\\"/g')\""; case "$1" in *FAIL*) ok=false; echo "merge-check: $1" >&2 ;; esac; }
first() { grep -v '^[[:space:]]*$' "$1" | head -n "${2:-5}" | tr '\t' ' ' | tr -d '\r' | awk 'NR > 1 { printf " | " } { printf "%s", $0 }'; }
mise_in() { (cd "$wt" && mise trust -q mise.toml >/dev/null 2>&1; "$@"); }

if git -C "$wt" -c core.attributesFile=/dev/null -c user.name=merge-check -c user.email=merge-check@localhost -c rerere.enabled=false merge -q --no-ff --no-edit "$head" >"$log" 2>&1; then
  record "merge: ok"
elif unmerged=$(git -C "$wt" diff --name-only --diff-filter=U) && [ -n "$unmerged" ]; then
  record "merge: FAIL conflicts with $base in $(printf '%s\n' "$unmerged" | head -n 5 | paste -sd' ' -)"
else
  cat "$log" >&2
  record "merge: FAIL git merge: $(first "$log" 3)"
fi

if [ $ok = true ] && [ $full = false ] && [ -n "$paths" ]; then
  if printf '%s\n' "$paths" | (cd "$wt" && xargs -r -d '\n' "$here/tools/no-binaries.sh") >"$log" 2>&1; then record "no-binaries: ok"; else cat "$log" >&2; record "no-binaries: FAIL $(first "$log")"; fi
  if (cd "$wt" && "$here/tools/no-decision-docs.sh") >"$log" 2>&1; then record "no-decision-docs: ok"; else cat "$log" >&2; record "no-decision-docs: FAIL $(first "$log")"; fi
  if mise_in mise run changes:check >"$log" 2>&1; then record "changes: ok"; else cat "$log" >&2; record "changes: FAIL $(first "$log")"; fi
fi

if [ $ok = true ] && printf '%s\n' "$paths" | grep -Eq '\.go$|(^|/)go\.(mod|sum|work)$'; then
  if mise_in mise run build:all >&2; then record "build: ok"; else record "build: FAIL go build ./... on the merge result"; fi
fi

if [ $ok = true ] && printf '%s\n' "$paths" | grep -Eq '\.go$|^(mise\.toml|\.config/lint/)'; then
  if mise_in mise run lint:gate >&2; then record "lint: ok"; else record "lint: FAIL on the merge result"; fi
fi

if [ $ok = true ] && [ $full = true ]; then
  if mise_in mise run check:gate >&2; then record "check: ok (full)"; else record "check: FAIL mise run check:gate on the merge result"; fi
elif [ $ok = true ]; then
  tested=$(printf '%s\n' "$paths" | (cd "$wt" && mise trust -q mise.toml >/dev/null 2>&1; mise exec -- "$here/tools/changed-modules.sh" "$wt"))
  picked=0; total=0
  for m in $tested; do
    sel=$(printf '%s\n' "$paths" | (cd "$wt" && mise exec -- "$here/tools/affected-packages.sh" "$wt" "$m")) || sel=$(printf '0 0\n./...')
    counts=$(printf '%s\n' "$sel" | sed -n 1p)
    args=$(printf '%s\n' "$sel" | sed 1d)
    picked=$((picked + ${counts% *})); total=$((total + ${counts#* }))
    echo "merge-check: $m tests ${counts% *} of ${counts#* } packages" >&2
    [ -z "$args" ] || (cd "$wt/$m" && mise exec -- go test -count=1 -timeout 30m $args) >&2 || { record "test: FAIL $m"; break; }
  done
  [ -z "$tested" ] || [ $ok = false ] || record "test: ok ($picked of $total packages)"
fi

printf '{"schema":"merge-check/1","head":"%s","base":"%s","ok":%s,"checks":[%s],"paths":%s%s}\n' "$head" "$base" "$ok" "$checks" "$(printf '%s\n' "$paths" | grep -c .)" "$([ $full = true ] && echo ',"full":true')" >"$report"
echo "merge-check: $([ $ok = true ] && echo passed || echo FAILED), report $report"
[ $ok = true ]
