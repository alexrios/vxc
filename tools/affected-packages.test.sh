#!/bin/sh
set -eu
tool=$(cd "$(dirname "$0")" && pwd)/affected-packages.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
mkdir -p a/leaf/testdata/x a/mid a/other a/helper a/tuser b/app
printf 'module example.com/a\n\ngo 1.21\n' >a/go.mod
printf 'module example.com/b\n\ngo 1.21\n\nrequire example.com/a v0.0.0\n' >b/go.mod
printf 'go 1.21\n\nuse (\n\t./a\n\t./b\n)\n' >go.work
printf 'package leaf\n\nfunc L() int { return 1 }\n' >a/leaf/leaf.go
printf 'package x\n' >a/leaf/testdata/x/x.go
printf 'package mid\n\nimport "example.com/a/leaf"\n\nfunc M() int { return leaf.L() }\n' >a/mid/mid.go
printf 'package other\n' >a/other/other.go
printf 'package helper\n\nfunc H() int { return 2 }\n' >a/helper/helper.go
printf 'package tuser\n' >a/tuser/tuser.go
printf 'package tuser\n\nimport (\n\t"testing"\n\n\t"example.com/a/helper"\n)\n\nfunc TestH(t *testing.T) { _ = helper.H() }\n' >a/tuser/tuser_test.go
printf 'package app\n\nimport "example.com/a/leaf"\n\nfunc A() int { return leaf.L() }\n' >b/app/app.go
expect() {
  got=$(printf '%s\n' "$2" | "$tool" "$tmp" "$3" | tr '\n' ' ')
  [ "$got" = "$4" ] || { echo "FAIL $1: got '$got', want '$4'" >&2; exit 1; }
}
expect leaf-and-dependents a/leaf/leaf.go a '2 5 example.com/a/leaf example.com/a/mid '
expect cross-module-dependent a/leaf/leaf.go b '1 1 ./... '
expect cross-module-selected 'a/leaf/leaf.go
b/app/app.go' a '2 5 example.com/a/leaf example.com/a/mid '
expect test-only-dependency a/helper/helper.go a '2 5 example.com/a/helper example.com/a/tuser '
expect testdata-maps-to-owner a/leaf/testdata/x/x.go a '2 5 example.com/a/leaf example.com/a/mid '
expect unrelated-module docs/x.md a '0 5 '
expect other-module-only b/app/app.go a '0 5 '
expect gomod a/go.mod a '5 5 ./... '
expect gowork go.work a '5 5 ./... '
expect tools tools/x.sh a '5 5 ./... '
expect markdown-outside-package a/README.md a '0 5 '
expect file-outside-package a/data.json a '5 5 ./... '
mkdir -p a/broken
printf 'package broken\n' >a/broken/broken.go
printf 'package broken\n\nimport _ "example.com/a/missing"\n' >a/broken/broken_test.go
expect broken-test-import a/leaf/leaf.go a '6 6 ./... '
rm -rf a/broken
mkdir -p lint/typed lint/coverage lint/rules
printf 'module example.com/lint\n\ngo 1.21\n' >lint/go.mod
printf 'package typed\n' >lint/typed/typed.go
printf 'package coverage\n' >lint/coverage/coverage.go
printf 'package rules\n' >lint/rules/rules.go
printf 'go 1.21\n\nuse (\n\t./a\n\t./b\n\t./lint\n)\n' >go.work
expect root-file-selects-reader NOTICE lint '1 3 example.com/lint/coverage '
expect root-file-selects-readers docs/vxlint.schema.json lint '2 3 example.com/lint/rules example.com/lint/typed '
expect root-patch-selects-typed tools/staticcheck-x.patch lint '1 3 example.com/lint/typed '
expect root-file-other-module NOTICE a '0 5 '
expect root-file-unmapped docs/other.json lint '3 3 ./... '
expect root-file-ignored README.md lint '0 3 '
mkdir -p vx/test/build vx/test/recovery vx/test/other vx/kit/x
printf 'module github.com/versatile-sh/vxc/test\n\ngo 1.21\n' >vx/test/go.mod
printf 'module github.com/versatile-sh/vxc/kit\n\ngo 1.21\n' >vx/kit/go.mod
printf 'package build\n' >vx/test/build/build.go
printf 'package recovery\n' >vx/test/recovery/recovery.go
printf 'package other\n' >vx/test/other/other.go
printf 'package x\n' >vx/kit/x/x.go
printf 'go 1.21\n\nuse (\n\t./a\n\t./b\n\t./lint\n\t./vx/test\n\t./vx/kit\n)\n' >go.work
expect source-reader-follows-engine-source vx/test/build/build.go vx/test '2 3 github.com/versatile-sh/vxc/test/build github.com/versatile-sh/vxc/test/recovery '
expect source-reader-follows-kit-source vx/kit/x/x.go vx/test '1 3 github.com/versatile-sh/vxc/test/recovery '
expect source-reader-not-for-other-modules a/leaf/leaf.go vx/test '0 3 '
