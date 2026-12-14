#!/usr/bin/env bash
out=${1:?}
mkdir -p "$out"
: >"$out/cpu.csv"; : >"$out/top.txt"
echo "nproc=$(nproc)" >"$out/info.txt"; free -m >>"$out/info.txt"; lscpu | grep -E 'Model name|^CPU\(s\)' >>"$out/info.txt"
prev=$(awk '/^cpu /{print $2+$3+$4+$7+$8+$9, $2+$3+$4+$5+$6+$7+$8+$9; exit}' /proc/stat)
i=0
while sleep 2; do
  i=$((i+2))
  cur=$(awk '/^cpu /{print $2+$3+$4+$7+$8+$9, $2+$3+$4+$5+$6+$7+$8+$9; exit}' /proc/stat)
  read -r pb pt <<<"$prev"; read -r cb ct <<<"$cur"
  iow=$(awk '/^cpu /{print $6}' /proc/stat)
  mem=$(awk '/MemAvailable/{a=$2} /SwapFree/{s=$2} /SwapTotal/{t=$2} END{printf "%d,%d", a/1024, (t-s)/1024}' /proc/meminfo)
  echo "$(date +%s),$i,$(awk -v b=$((cb-pb)) -v t=$((ct-pt)) -v n=$(nproc) 'BEGIN{printf "%.2f", t? n*b/t : 0}'),$(cut -d' ' -f1-3 /proc/loadavg | tr ' ' ,),$mem" >>"$out/cpu.csv"
  prev=$cur
  if [ $((i % 10)) = 0 ]; then
    { echo "== $(date +%s) t=$i"; ps -eo pcpu,rss,comm,args --sort=-pcpu --no-headers | head -6 | cut -c1-200; } >>"$out/top.txt"
  fi
done
