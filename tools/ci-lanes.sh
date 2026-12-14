#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
usage="usage: tools/ci-lanes.sh lint-a | lint-b | checks   (CI_GO=false drops the checks that need Go code)"
go=${CI_GO:-true}
parallel=${CI_PARALLEL:-tools/ci-parallel.sh}

lint_a() {
  specs=(
    'fmt=mise run --skip-deps fmt:check'
    'vet=for m in kit lint fmt parser test; do (cd $m && ../.bin/vxlint -rules none -typed govet -no-config .) || exit 1; done
for m in kit lint fmt parser; do (cd $m && ../.bin/vxlint -rules none -typed govet -no-config -tags parity .) || exit 1; done
(cd lint && ../.bin/vxlint -rules none -typed govet -no-config -tags parity,history ./internal/paritytest) || exit 1
(cd test && ../.bin/vxlint -rules none -typed govet -no-config -tags replay .)'
    'directives=mise run directives'
    'debug-off=mise run debug:off'
    'bite=mise run bite'
    'lint-vx=for m in kit lint fmt parser test cmd/vxc; do .bin/vxlint -full-parse -config vxc.yml $m || exit 1; done'
  )
  jobs=2
}

lint_b() {
  specs=(
    'vlint=vlint golangci -out .config/lint -check && vlint ./kit/... ./lint/... ./fmt/... ./parser/... ./test/...'
    'golangci=for m in kit lint fmt parser test; do (cd $m && golangci-lint run --allow-parallel-runners -c ../.config/lint/.golangci.yml ./...) || exit 1; done'
    'complexity=for m in kit lint fmt parser test cmd/vxc; do (cd $m && golangci-lint run --allow-parallel-runners -c "$OLDPWD/.config/lint/.golangci-complexity.yml" ./...) || exit 1; done'
    'bench-lint=cd bench && vlint ./... && golangci-lint run --allow-parallel-runners -c ../.config/lint/.golangci.yml ./...'
  )
  jobs=2
}

checks() {
  specs=(
    'no-binaries=tools/no-binaries.sh'
    'golangci-parallel=tools/golangci-parallel.sh'
    'no-decision-docs=tools/no-decision-docs.sh'
    'ci-shards-test=tools/ci-shards.test.sh && tools/ci-parallel.test.sh && tools/ci-lanes.test.sh'
    'licence=mise run licence'
    'docs=cd docs/assets/src && npm ci --silent && node readme-lint.mjs && cd ../../.. && node docs/benchmarks/src/verdicts.mjs --check && mise run report:check && node docs/benchmarks/src/verdicts.mjs --floor --report && mise run site:drift && mise run site:check && mise run changes:check'
    'semgrep=mise run semgrep'
  )
  if [ "$go" = true ]; then
    specs+=(
      'guards-test=mise run guards:test && mise run standalone'
      'build-all=mise run build:all'
      'conform-fast=mise run conform:fast'
      'test-corpus=tools/ci-shards.sh rest'
    )
  fi
  jobs=3
}

lane=${1:-}
case "$lane" in
  lint-a) lint_a ;;
  lint-b) lint_b ;;
  checks) checks ;;
  *) echo "$usage" >&2; exit 2 ;;
esac
exec "$parallel" "$jobs" "${specs[@]}"
