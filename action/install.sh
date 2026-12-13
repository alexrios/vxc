#!/usr/bin/env bash
set -euo pipefail
version=${VXC_VERSION:-}
if [[ -z $version ]]; then
  ref=${VXC_ACTION_REF:-}
  [[ $ref =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || { echo "::error title=vxc::set the version input: the action ref '${ref}' is not a release tag such as v0.4.0" >&2; exit 2; }
  version=${ref#v}
fi
version=${version#v}
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || { echo "::error title=vxc::version '${version}' is not X.Y.Z" >&2; exit 2; }
case ${RUNNER_OS:-$(uname -s)} in
  Linux) os=linux ;;
  macOS | Darwin) os=darwin ;;
  *) echo "::error title=vxc::no vxc release archive for ${RUNNER_OS:-$(uname -s)}; use go install vxc.versatile.sh/cmd/vxc@v${version}" >&2; exit 2 ;;
esac
case ${RUNNER_ARCH:-$(uname -m)} in
  X64 | x86_64 | amd64) arch=amd64 ;;
  ARM64 | aarch64 | arm64) arch=arm64 ;;
  *) echo "::error title=vxc::no vxc release archive for ${RUNNER_ARCH:-$(uname -m)}" >&2; exit 2 ;;
esac
base=${VXC_DOWNLOAD_BASE:-https://github.com/versatile-sh/vxc/releases/download}/v${version}
name=vxc_${version}_${os}_${arch}
work=${RUNNER_TEMP:?}/vxc-install
rm -rf "$work"
mkdir -p "$work/bin"
get() { curl -fsSL --retry 3 --proto '=https,file' -o "$work/$2" "$1/$2"; }
sha256() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1"
  else
    shasum -a 256 "$1"
  fi | cut -d' ' -f1
}
verify() {
  local sums=$1 file=$2 line
  line=$(grep -E "^[0-9a-f]{64}  ${file//./\\.}$" "$work/$sums") || { echo "::error title=vxc::$sums lists no $file" >&2; exit 1; }
  [[ $(sha256 "$work/$file") == "${line%% *}" ]] || { echo "::error title=vxc::$file does not match its line in $sums" >&2; exit 1; }
}
get "$base" "$name.tar.gz"
get "$base" SHA256SUMS
verify SHA256SUMS "$name.tar.gz"
tar -xzf "$work/$name.tar.gz" -C "$work"
for b in vxc vxc-typed; do
  [[ -x $work/$name/$b ]] || { echo "::error title=vxc::$name.tar.gz has no $b" >&2; exit 1; }
  install -m 0755 "$work/$name/$b" "$work/bin/$b"
done
golangci=${GOLANGCI_LINT_VERSION-2.15.0}
[[ ${VXC_INSTALL_ONLY:-false} != true ]] || golangci=
golangci=${golangci#v}
config=$(find "${GITHUB_WORKSPACE:-$PWD}" -name .git -prune -o -type f \( -name .golangci.yml -o -name .golangci.yaml -o -name .golangci.toml -o -name .golangci.json \) -print -quit)
if [[ -n $golangci && -z $config ]]; then
  echo "golangci-lint not installed: the workspace has no .golangci.yml, .yaml, .toml or .json, so vxc lint delegates nothing"
  golangci=
fi
if [[ -n $golangci ]]; then
  [[ $golangci =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "::error title=vxc::golangci-lint version '${golangci}' is not X.Y.Z" >&2; exit 2; }
  gbase=${GOLANGCI_LINT_DOWNLOAD_BASE:-https://github.com/golangci/golangci-lint/releases/download}/v${golangci}
  gname=golangci-lint-${golangci}-${os}-${arch}
  case $gname in
    golangci-lint-2.15.0-linux-amd64) pinned=9b7fe6a6bf6334b98decf8d86b11415ea7889afdabdd1959fdce23af2a9ebcea ;;
    golangci-lint-2.15.0-linux-arm64) pinned=b4d8f17068b35ee6060cc2f69a16fb48740d706fbba81661c318649c114a6998 ;;
    golangci-lint-2.15.0-darwin-amd64) pinned=767b899a28285e88ded2823d5dcc4bc5ef681173eb2d80f029a7b17ee4ece3b8 ;;
    golangci-lint-2.15.0-darwin-arm64) pinned=d1e409481a8ca846c4bc97e781eb5cb1bd5c23353a0b3977a1cbda1b1b6447d5 ;;
    *)
      pinned=
      echo "::warning title=vxc::golangci-lint $golangci has no SHA-256 pinned in the action, only 2.15.0 does: $gname.tar.gz is checked against its release's checksums file alone"
      ;;
  esac
  get "$gbase" "$gname.tar.gz"
  get "$gbase" "golangci-lint-${golangci}-checksums.txt"
  verify "golangci-lint-${golangci}-checksums.txt" "$gname.tar.gz"
  [[ -z $pinned || $(sha256 "$work/$gname.tar.gz") == "$pinned" ]] || { echo "::error title=vxc::$gname.tar.gz does not match the SHA-256 the action pins for it" >&2; exit 1; }
  tar -xzf "$work/$gname.tar.gz" -C "$work"
  [[ -x $work/$gname/golangci-lint ]] || { echo "::error title=vxc::$gname.tar.gz has no golangci-lint" >&2; exit 1; }
  install -m 0755 "$work/$gname/golangci-lint" "$work/bin/golangci-lint"
  echo "golangci-lint $golangci ($os/$arch) installed"
fi
echo "$work/bin" >>"${GITHUB_PATH:?}"
echo "version=$version" >>"${GITHUB_OUTPUT:?}"
echo "vxc $version ($os/$arch) installed"
