#!/usr/bin/env bash
set -euo pipefail
guard=$(cd "$(dirname "$0")" && pwd)/no-binaries.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q
git config user.email t@t
git config user.name t
printf '#!/bin/sh\n' >ok.sh
chmod +x ok.sh
printf 'text\n' >plain.txt
git add . && git commit -qm base
"$guard" || { echo "FAIL: clean tree refused" >&2; exit 1; }
expect_refused() {
  if "$guard" 2>/dev/null; then echo "FAIL: $1 accepted" >&2; exit 1; fi
  git reset -q --hard
  git clean -qfd
}
printf '\177ELF....' >bin
git add bin
expect_refused "ELF executable"
printf 'data\n' >data.txt
chmod +x data.txt
git add data.txt
expect_refused "executable bit on a non-script"
ln -s plain.txt link
git add link
expect_refused "symlink"
head -c 2000000 /dev/urandom >big.bin
git add big.bin
expect_refused "binary over 1 MB"
mkdir -p pkg/testdata
printf '\177ELF....' >pkg/testdata/fixture
git add pkg
"$guard" || { echo "FAIL: ELF fixture under testdata refused" >&2; exit 1; }
echo ok
