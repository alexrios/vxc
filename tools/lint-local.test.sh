#!/bin/sh
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
script=$root/tools/lint-local.sh
fail() { echo "FAIL: $1" >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
printf 'module fixture\n\ngo 1.24\n' >"$tmp/go.mod"
cat >"$tmp/fixture.go" <<'EOF'
// Package fixture holds one violation of each linter CI rejected after a clean local run.
package fixture

import (
	"os"
	"path/filepath"
)

// Bad is an error type without the Error suffix.
type Bad struct{}

// Error implements error.
func (Bad) Error() string { return "bad" }

// Walk returns nil inside an error check.
func Walk(root string) error {
	return filepath.WalkDir(root, func(_ string, _ os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		return nil
	})
}

// Read opens a variable path.
func Read(p string) (*os.File, error) { return os.Open(p) }

// Nothing returns a nil pointer and a nil error.
func Nothing() (*int, error) { return nil, nil }

// Both applies De Morgan's law.
func Both(a, b bool) bool { return !(a && b) }
EOF
out=$("$script" "$tmp" 2>&1) && fail "fixture linted clean"
for want in "(nilerr)" "(nilnil)" "(errname)" "G304" "QF1001"; do
  printf '%s\n' "$out" | grep -qF -- "$want" || fail "lint-local did not report $want"
done
ci=$root/.github/workflows/ci.yml
grep -qF -- 'vxlint -full-parse -config vxc.yml $m' "$ci" || fail "ci vxlint job no longer runs vxlint -full-parse -config vxc.yml"
grep -qF -- 'golangci-lint run --allow-parallel-runners -c ../.config/lint/.golangci.yml' "$ci" || fail "ci vlint job no longer runs the .golangci.yml config"
grep -qF -- '-config "$root/vxc.yml"' "$script" || fail "lint-local does not read vxc.yml"
grep -qF -- '-config "$root/.config/lint/.golangci.yml"' "$script" || fail "lint-local does not read .config/lint/.golangci.yml"
for m in kit lint fmt parser test cmd/vxc; do
  grep -qE "^\[ [$]# -gt 0 \] .*set --.* $m( |$)" "$script" || fail "lint-local default modules lack $m"
done
grep -qF 'tools/lint-local.sh' "$root/mise.toml" || fail "mise.toml does not call tools/lint-local.sh"
echo ok
