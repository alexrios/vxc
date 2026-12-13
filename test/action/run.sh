#!/usr/bin/env bash
set -euo pipefail
notice() {
  echo "::notice title=vxtest::$1"
  echo "> $1" >>"${GITHUB_STEP_SUMMARY:?}"
}
read -r -a packages <<<"${VXTEST_PACKAGES:-}"
read -r -a extra <<<"${VXTEST_ARGS:-}"
select=(-all)
if [[ ${VXTEST_EVENT:-} == schedule ]]; then
  select=(-all -no-cache)
  withcount=()
  seen=0
  for arg in ${extra[@]+"${extra[@]}"}; do
    withcount+=("$arg")
    if [[ $arg == -- && $seen -eq 0 ]]; then
      seen=1
      withcount+=(-count=1)
    fi
  done
  ((seen)) || withcount+=(-- -count=1)
  extra=("${withcount[@]}")
  notice "scheduled run: every test of every package runs with plain go test, no result cache and no selection"
elif [[ ${VXTEST_EVENT:-} == pull_request ]]; then
  base=${VXTEST_BASE:-}
  if [[ -z $base ]]; then
    notice "the pull request has no base commit, so every package runs"
  elif git cat-file -e "$base^{commit}" 2>/dev/null || git fetch -q --depth=1 origin "$base" 2>/dev/null; then
    select=(-base "$base")
  else
    notice "the base commit $base cannot be fetched, so every package runs"
  fi
fi
shard=()
if [[ -n ${VXTEST_SHARD:-} || -n ${VXTEST_SHARDS:-} ]]; then
  [[ -n ${VXTEST_SHARD:-} && -n ${VXTEST_SHARDS:-} ]] || { echo "::error title=vxtest::shard and shards go together: set both" >&2; exit 2; }
  shard=(-shard "$VXTEST_SHARD/$VXTEST_SHARDS")
fi
remote=()
[[ -z ${VXTEST_REMOTE:-} ]] || remote=(-remote "$VXTEST_REMOTE")
junit=${RUNNER_TEMP:?}/vxtest-junit.xml
echo "junit=$junit" >>"$GITHUB_OUTPUT"
{
  echo "### vxtest selection"
  echo '```'
  vxtest "${select[@]}" ${shard[@]+"${shard[@]}"} ${remote[@]+"${remote[@]}"} -dry-run -explain ${packages[@]+"${packages[@]}"} ${extra[@]+"${extra[@]}"}
  echo '```'
} >>"$GITHUB_STEP_SUMMARY"
vxtest "${select[@]}" ${shard[@]+"${shard[@]}"} ${remote[@]+"${remote[@]}"} -split "${VXTEST_SPLIT:-0}" -junit "$junit" ${packages[@]+"${packages[@]}"} ${extra[@]+"${extra[@]}"}
