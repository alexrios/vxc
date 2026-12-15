#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
# A runner refuses an action.yml that is not valid YAML before any step runs (v0.5.0 shipped one, #669).
root=$(cd "$here/.." && pwd)
for f in "$root/action.yml" "$root"/.github/actions/*/action.yml "$root"/audit/action/action.yml "$root"/audit/action/merge/action.yml "$root"/test/action/action.yml; do
  ruby -ryaml -e 'YAML.safe_load(File.read(ARGV[0]))' "$f" 2>/dev/null || fail "${f#"$root"/} is not valid YAML"
done
v=9.9.9
g=9.9.8
mkdir -p "$tmp/rel/v$v" "$tmp/grel/v$g" "$tmp/grel/v2.15.0" "$tmp/fake" "$tmp/ws"
stage() {
  local dir=$1 out=$2
  shift 2
  mkdir -p "$tmp/stage/$dir"
  for b in "$@"; do
    printf '#!/bin/sh\necho %s %s "$@"\n' "$dir" "$b" >"$tmp/stage/$dir/$b"
    chmod +x "$tmp/stage/$dir/$b"
  done
  tar -C "$tmp/stage" -czf "$out/$dir.tar.gz" "$dir"
}
release() { (cd "$1" && sha256sum ./*.tar.gz | sed 's|  \./|  |' >"$2"); }
for p in linux_amd64 darwin_arm64; do stage "vxc_${v}_$p" "$tmp/rel/v$v" vxc vxc-typed; done
release "$tmp/rel/v$v" SHA256SUMS
for p in linux-amd64 darwin-arm64; do stage "golangci-lint-$g-$p" "$tmp/grel/v$g" golangci-lint; done
release "$tmp/grel/v$g" "golangci-lint-$g-checksums.txt"
stage golangci-lint-2.15.0-linux-amd64 "$tmp/grel/v2.15.0" golangci-lint
release "$tmp/grel/v2.15.0" golangci-lint-2.15.0-checksums.txt
: >"$tmp/ws/.golangci.yml"

install_with() {
  rm -rf "$tmp/runner" && mkdir -p "$tmp/runner"
  : >"$tmp/runner/path"
  : >"$tmp/runner/output"
  env RUNNER_TEMP="$tmp/runner" GITHUB_PATH="$tmp/runner/path" GITHUB_OUTPUT="$tmp/runner/output" GITHUB_WORKSPACE="$tmp/ws" \
    VXC_DOWNLOAD_BASE="file://$tmp/rel" GOLANGCI_LINT_DOWNLOAD_BASE="file://$tmp/grel" RUNNER_OS=Linux RUNNER_ARCH=X64 \
    VXC_VERSION= VXC_ACTION_REF= GOLANGCI_LINT_VERSION= "$@" \
    bash "$here/install.sh" >"$tmp/runner/out" 2>"$tmp/runner/err"
}
bin() { echo "$(cat "$tmp/runner/path")/$1"; }

install_with VXC_VERSION=$v || fail "install of a listed archive"
grep -qx "version=$v" "$tmp/runner/output" || fail "version output"
[[ $("$(bin vxc)" x) == "vxc_${v}_linux_amd64 vxc x" ]] || fail "vxc on GITHUB_PATH"
[[ -x $(bin vxc-typed) ]] || fail "vxc-typed installed"
[[ ! -e $(bin golangci-lint) ]] || fail "golangci-lint installed with an empty golangci-lint-version"
install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=$g || fail "install of golangci-lint $g: $(cat "$tmp/runner/err")"
[[ $("$(bin golangci-lint)") == "golangci-lint-$g-linux-amd64 golangci-lint" ]] || fail "golangci-lint on GITHUB_PATH"
grep -q "golangci-lint $g has no SHA-256 pinned" "$tmp/runner/out" || fail "no warning for an unpinned golangci-lint version"
install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=v$g || fail "golangci-lint version with a v prefix"
install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=$g RUNNER_OS=macOS RUNNER_ARCH=ARM64 || fail "install on darwin/arm64: $(cat "$tmp/runner/err")"
[[ $("$(bin vxc)") == "vxc_${v}_darwin_arm64 vxc" ]] || fail "vxc archive for darwin/arm64"
[[ $("$(bin golangci-lint)") == "golangci-lint-$g-darwin-arm64 golangci-lint" ]] || fail "golangci-lint archive for darwin/arm64"
mkdir -p "$tmp/nosha"
for t in bash env curl grep cut tar gzip install mkdir rm find cat sed shasum perl; do ln -sf "$(command -v "$t")" "$tmp/nosha/$t"; done
install_with PATH="$tmp/nosha" VXC_VERSION=$v GOLANGCI_LINT_VERSION=$g || fail "install with shasum and no sha256sum: $(cat "$tmp/runner/err")"
[[ -x $(bin golangci-lint) ]] || fail "golangci-lint installed through the shasum fallback"
install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=$g GITHUB_WORKSPACE="$tmp/fake" || fail "install without a golangci-lint config"
[[ ! -e $(bin golangci-lint) ]] || fail "golangci-lint installed in a workspace with no .golangci config"
grep -q 'golangci-lint not installed: the workspace has no .golangci' "$tmp/runner/out" || fail "skip message"
install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=$g VXC_INSTALL_ONLY=true || fail "install-only install: $(cat "$tmp/runner/err")"
[[ -x $(bin vxc) ]] || fail "install-only does not put vxc on GITHUB_PATH"
[[ ! -e $(bin golangci-lint) ]] || fail "install-only installed golangci-lint"
grep -q '^  install-only:$' "$here/../action.yml" || fail "action.yml has no install-only input"
[[ $(grep -c "inputs.install-only != 'true'" "$here/../action.yml") == 3 ]] || fail "action.yml does not skip the cache restore, lint and cache save on install-only"
install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=latest && fail "a golangci-lint version that is not X.Y.Z accepted"
grep -q "golangci-lint version 'latest' is not X.Y.Z" "$tmp/runner/err" || fail "golangci-lint version message"
install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=2.14.0 && fail "a missing golangci-lint release accepted"
install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=2.15.0 && fail "a golangci-lint 2.15.0 archive its checksums list but the pin does not accepted"
grep -q 'golangci-lint-2.15.0-linux-amd64.tar.gz does not match the SHA-256 the action pins for it' "$tmp/runner/err" || fail "pin message"
for pin in 9b7fe6a6bf6334b98decf8d86b11415ea7889afdabdd1959fdce23af2a9ebcea b4d8f17068b35ee6060cc2f69a16fb48740d706fbba81661c318649c114a6998 767b899a28285e88ded2823d5dcc4bc5ef681173eb2d80f029a7b17ee4ece3b8 d1e409481a8ca846c4bc97e781eb5cb1bd5c23353a0b3977a1cbda1b1b6447d5; do
  grep -q "pinned=$pin ;;" "$here/install.sh" || fail "install.sh lacks the golangci-lint 2.15.0 pin $pin"
done
grep -q '^  golangci-lint-version:$' "$here/../action.yml" && grep -q 'default: "2.15.0"' "$here/../action.yml" || fail "action.yml does not default golangci-lint-version to 2.15.0"
grep -q 'GOLANGCI_LINT_VERSION-2.15.0}' "$here/install.sh" || fail "install.sh does not default to golangci-lint 2.15.0"
install_with VXC_ACTION_REF=v$v || fail "version from the action tag"
grep -qx "version=$v" "$tmp/runner/output" || fail "version output from the action tag"
if install_with VXC_ACTION_REF=0123456789abcdef0123456789abcdef01234567; then fail "a commit ref without a version accepted"; fi
grep -q 'set the version input' "$tmp/runner/err" || fail "commit ref message"
if install_with VXC_VERSION=$v RUNNER_OS=Windows; then fail "Windows accepted"; fi
if install_with VXC_VERSION=1.2.3; then fail "a missing release accepted"; fi
printf 'x' >>"$tmp/rel/v$v/vxc_${v}_linux_amd64.tar.gz"
if install_with VXC_VERSION=$v; then fail "an archive that does not match SHA256SUMS accepted"; fi
grep -q 'does not match' "$tmp/runner/err" || fail "checksum message"
stage "vxc_${v}_linux_amd64" "$tmp/rel/v$v" vxc vxc-typed
release "$tmp/rel/v$v" SHA256SUMS
printf 'x' >>"$tmp/grel/v$g/golangci-lint-$g-linux-amd64.tar.gz"
if install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=$g; then fail "a golangci-lint archive that does not match its checksums accepted"; fi
grep -q "golangci-lint-$g-linux-amd64.tar.gz does not match its line in golangci-lint-$g-checksums.txt" "$tmp/runner/err" || fail "golangci-lint checksum message"
: >"$tmp/grel/v$g/golangci-lint-$g-checksums.txt"
if install_with VXC_VERSION=$v GOLANGCI_LINT_VERSION=$g; then fail "a golangci-lint archive its checksums do not list accepted"; fi
grep -q "lists no golangci-lint-$g-linux-amd64.tar.gz" "$tmp/runner/err" || fail "golangci-lint unlisted message"

printf '#!/bin/sh\nprintf "%%s\\n" "$@" >"$VXC_TEST_ARGS"\n' >"$tmp/fake/vxc"
cat >"$tmp/fake/gh" <<'GH'
#!/bin/sh
printf 'diff --git a/sub/a.go b/sub/a.go\n--- a/sub/a.go\n+++ b/sub/a.go\n@@ -1,0 +2,1 @@\n+x\ndiff --git a/top.go b/top.go\n--- a/top.go\n+++ b/top.go\n@@ -1,0 +2,1 @@\n+y\n'
GH
chmod +x "$tmp/fake/vxc" "$tmp/fake/gh"
repo=$tmp/repo
mkdir -p "$repo/sub"
git -C "$repo" init -q
first=$(git -C "$repo" commit-tree -m one "$(git -C "$repo" write-tree)")
git -C "$repo" update-ref HEAD "$(git -C "$repo" commit-tree -p "$first" -m two "$(git -C "$repo" write-tree)")"

run_in() {
  local dir=$1
  shift
  mkdir -p "$tmp/runner"
  (cd "$dir" && env PATH="$tmp/fake:$PATH" RUNNER_TEMP="$tmp/runner" VXC_TEST_ARGS="$tmp/args" GITHUB_REPOSITORY=o/r \
    VXC_ARGS= VXC_ONLY_NEW=false VXC_CACHE=false VXC_CACHE_DIR="$tmp/cache" VXC_EVENT= VXC_PR= VXC_BEFORE= "$@" \
    bash "$here/run.sh" >"$tmp/runner/out")
}
args() { tr '\n' ' ' <"$tmp/args" | sed 's/ $//'; }

run_in "$repo"
[[ $(args) == "lint -format github" ]] || fail "plain run: $(args)"
run_in "$repo" VXC_CACHE=true VXC_ARGS="-full-parse ./pkg"
[[ $(args) == "lint -format github -cache-dir $tmp/cache -full-parse ./pkg" ]] || fail "cache and args: $(args)"
run_in "$repo/sub" VXC_ONLY_NEW=true VXC_EVENT=pull_request VXC_PR=7
[[ $(args) == "lint -format github -new-from-patch $tmp/runner/vxc-pull-request.patch" ]] || fail "pull request: $(args)"
grep -qx '+++ b/a.go' "$tmp/runner/vxc-pull-request.patch" || fail "patch path not relative to the working directory"
grep -q 'top.go$' "$tmp/runner/vxc-pull-request.patch" && grep -q '^+++ b/top.go' "$tmp/runner/vxc-pull-request.patch" && fail "a file outside the working directory kept as if inside it"
grep -qx '+++ /dev/null' "$tmp/runner/vxc-pull-request.patch" || fail "a file outside the working directory not dropped"
run_in "$repo" VXC_ONLY_NEW=true VXC_EVENT=pull_request VXC_PR=7
grep -qx '+++ b/sub/a.go' "$tmp/runner/vxc-pull-request.patch" || fail "patch changed at the repository root"
run_in "$repo" VXC_ONLY_NEW=true VXC_EVENT=push VXC_BEFORE="$first"
[[ $(args) == "lint -format github -new-from-rev $first" ]] || fail "push: $(args)"
run_in "$repo" VXC_ONLY_NEW=true VXC_EVENT=push VXC_BEFORE=1111111111111111111111111111111111111111
[[ $(args) == "lint -format github" ]] || fail "push with an unreachable previous commit: $(args)"
grep -q 'cannot be fetched' "$tmp/runner/out" || fail "unreachable previous commit notice"
run_in "$repo" VXC_ONLY_NEW=true VXC_EVENT=push VXC_BEFORE=0000000000000000000000000000000000000000
[[ $(args) == "lint -format github" ]] || fail "first push: $(args)"
grep -q '::notice' "$tmp/runner/out" || fail "first push notice"
run_in "$repo" VXC_ONLY_NEW=true VXC_EVENT=schedule
[[ $(args) == "lint -format github" ]] || fail "schedule: $(args)"
key_of() {
  local name=$1
  shift
  rm -rf "$tmp/ck" && mkdir -p "$tmp/ck"
  : >"$tmp/ck/output"
  env GITHUB_OUTPUT="$tmp/ck/output" RUNNER_OS=Linux RUNNER_ARCH=X64 GITHUB_RUN_ID=11 GITHUB_RUN_ATTEMPT=2 \
    VXC_VERSION=$v VXC_JOB=lint VXC_JOB_INDEX=0 VXC_WORKDIR=. VXC_CONFIG_HASH=cfgA "$@" bash "$here/cache-key.sh" || fail "cache-key.sh"
  sed -n "s/^$name=//p" "$tmp/ck/output"
}
[[ $(key_of save) == "$(key_of key)-11-2" ]] || fail "save key is the exact key plus run id and attempt"
[[ $(key_of restore) == "$(key_of key)-" ]] || fail "restore key is the exact key plus a dash"
[[ $(key_of key) == vxc-$v-Linux-X64-*-cfgA ]] || fail "key shape: $(key_of key)"
[[ $(key_of save) != "$(key_of save VXC_JOB=other)" ]] || fail "two jobs share a save key"
[[ $(key_of save) != "$(key_of save VXC_JOB_INDEX=1)" ]] || fail "two matrix legs share a save key"
[[ $(key_of save) != "$(key_of save VXC_WORKDIR=sub)" ]] || fail "two working directories share a save key"
[[ $(key_of save) == "$(key_of save)" ]] || fail "save key not stable"
[[ $(key_of restore VXC_CONFIG_HASH=cfgB) != "$(key_of key)"* ]] || fail "a restore key of another config matches the exact key"
[[ $(key_of restore VXC_CONFIG_HASH=cfgB) != $(key_of restore) ]] || fail "restore key ignores the config hash"
[[ $(key_of restore) == *-cfgA- ]] || fail "restore key does not end with the config hash"
[[ $(key_of key VXC_CONFIG_HASH=) == vxc-$v-Linux-X64-*-none ]] || fail "an empty config hash (no go.sum or config in the workspace, #673) does not give a key"
! grep -q 'vxc-\${{ steps.install.outputs.version }}-\${{ runner.os }}-\${{ runner.arch }}-$' "$here/../action.yml" || fail "action.yml keeps a bare restore-key"
grep -q 'steps.cachekey.outputs.save' "$here/../action.yml" || fail "action.yml save key does not come from cache-key.sh"
echo ok
