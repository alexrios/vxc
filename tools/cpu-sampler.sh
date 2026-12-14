#!/usr/bin/env bash
set -euo pipefail
while :; do
  awk '/^cpu /{print $2+$3+$4+$7+$8, $2+$3+$4+$5+$6+$7+$8}' /proc/stat
  sleep 5
done
