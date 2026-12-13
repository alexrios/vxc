#!/bin/sh
set -eu
lib=$(cd "$(dirname "$0")" && pwd)
. "$lib/root-readers.sh"
root=$(cd "$1" && pwd)
mod=$2
cd "$root"
paths=$(cat)
[ ! -f "$mod/go.work" ] || export GOWORK=$root/$mod/go.work
all=$(cd "$mod" && go list ./...)
total=$(printf '%s\n' "$all" | grep -c . || true)
fallback() { printf '%s %s\n./...\n' "$total" "$total"; exit 0; }
if printf '%s\n' "$paths" | grep -Ev '^tools/[^/]*\.patch$' | grep -Eq '(^|/)go\.(mod|sum|work(\.sum)?)$|^mise\.toml$|^\.config/lint/|^tools/'; then fallback; fi
mods=$("$lib/modules.sh")
changed=$(mktemp)
allf=$(mktemp)
listf=$(mktemp)
trap 'rm -f "$changed" "$allf" "$listf"' EXIT INT TERM
printf '%s\n' "$all" >"$allf"
printf '%s\n' "$paths" | while IFS= read -r p; do
  [ -n "$p" ] || continue
  best=""; bestdir=""
  while read -r mp md; do
    case "$md" in .) match=true ;; *) case "$p" in "$md"/*) match=true ;; *) match=false ;; esac ;; esac
    [ $match = true ] || continue
    [ -n "$best" ] && [ ${#md} -le ${#bestdir} ] && continue
    best=$mp; bestdir=$md
  done <<EOM
$mods
EOM
  if [ -z "$best" ]; then
    readers=$(root_readers "$p")
    if [ -n "$readers" ]; then
      for pkg in $readers; do
        while read -r mp md; do
          case "$md" in .) continue ;; esac
          case "$pkg" in "$md"/*) echo "$mp/${pkg#"$md"/}" >>"$changed" ;; esac
        done <<EOM
$mods
EOM
      done
    elif ! root_ignored "$p"; then
      echo fallback >"$changed"; exit 0
    fi
    continue
  fi
  case "$bestdir" in .) rel=$p ;; *) rel=${p#"$bestdir"/} ;; esac
  d=$(dirname "$rel")
  case "$d" in
    testdata | testdata/* | _* | .?*) d=. ;;
    */testdata | */testdata/*) d=${d%%/testdata*} ;;
  esac
  while :; do
    found=false
    for f in "$root/$bestdir/$d"/*.go; do [ -e "$f" ] && { found=true; break; }; done
    [ $found = true ] && break
    [ "$d" != . ] || { case "$p" in *.md) continue 2 ;; esac; echo fallback >"$changed"; exit 0; }
    d=$(dirname "$d")
  done
  case "$d" in .) echo "$best" ;; *) echo "$best/$d" ;; esac >>"$changed"
done
if grep -qx fallback "$changed"; then fallback; fi
extra=$(while IFS= read -r c; do source_readers "$c"; done <"$changed")
[ -z "$extra" ] || printf '%s\n' "$extra" >>"$changed"
(cd "$mod" && go list -test -f '{{.ImportPath}}|{{join .Deps "|"}}' ./... >"$listf" 2>/dev/null) || fallback
sel=$(awk -F'|' -v cf="$changed" -v af="$allf" '
  function norm(s) { if (s ~ / \[/) { sub(/ \[.*$/, "", s); sub(/_test$/, "", s) } else sub(/\.test$/, "", s); return s }
  BEGIN { while ((getline l < cf) > 0) c[l] = 1; while ((getline l < af) > 0) a[l] = 1 }
  { o = norm($1); hit = (o in c); for (i = 2; i <= NF && !hit; i++) if (norm($i) in c) hit = 1; if (hit && (o in a)) print o }
' "$listf" | sort -u)
n=$(printf '%s\n' "$sel" | grep -c . || true)
if [ "$n" -ge "$total" ]; then fallback; fi
printf '%s %s\n' "$n" "$total"
[ -z "$sel" ] || printf '%s\n' "$sel"
