#!/usr/bin/env bash
set -euo pipefail
digest() { if command -v sha256sum >/dev/null 2>&1; then sha256sum; else shasum -a 256; fi; }
scope=$(printf '%s\n%s\n%s' "${VXC_JOB:-}" "${VXC_JOB_INDEX:-}" "${VXC_WORKDIR:-.}" | digest | cut -c1-12)
prefix="vxc-${VXC_VERSION:?}-${RUNNER_OS:?}-${RUNNER_ARCH:?}-${scope}-${VXC_CONFIG_HASH:?}"
{
  echo "key=$prefix"
  echo "restore=$prefix-"
  echo "save=$prefix-${GITHUB_RUN_ID:?}-${GITHUB_RUN_ATTEMPT:?}"
} >>"${GITHUB_OUTPUT:?}"
