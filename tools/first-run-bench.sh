#!/usr/bin/env bash
set -euo pipefail

old=$1
new=$2
runs=${3:-5}
tool=${4:-vxtest}
case "$tool" in
  vxtest) pkg=./test/cmd/vxtest ;;
  vxlint) pkg=./lint/cmd/vxlint ;;
  vxfmt) pkg=./fmt/cmd/vxfmt ;;
  *) echo "first-run-bench: unknown tool $tool, want vxtest, vxlint or vxfmt" >&2; exit 2 ;;
esac
work=${RUNNER_TEMP:-$(mktemp -d)}/first-run-bench
rm -rf "$work"
mkdir -p "$work/corpus"

for side in old new; do
  ref=${!side}
  git worktree add -q --detach "$work/src-$side" "$ref"
  (cd "$work/src-$side" && go build -o "$work/$tool-$side" "$pkg")
  git worktree remove --force "$work/src-$side"
done

git clone -q --depth 1 --branch v0.25.0 https://github.com/golang/mod "$work/corpus/x-mod"
git clone -q --depth 1 --branch v0.7.0 https://github.com/google/go-cmp "$work/corpus/go-cmp"

export GOFLAGS=
python3 - "$work" "$runs" "$old" "$new" "$tool" <<'PY'
import os, shutil, statistics, subprocess, sys, time

work, runs, old_ref, new_ref, tool = sys.argv[1], int(sys.argv[2]), sys.argv[3], sys.argv[4], sys.argv[5]
okexit = (0,) if tool == "vxtest" else (0, 1)
sides = ["old", "new"]
rows = []


def build_flags(side):
    if tool != "vxtest":
        return []
    usage = subprocess.run([os.path.join(work, tool + "-" + side), "-h"], capture_output=True, text=True)
    return ["-build", "native"] if "-build" in usage.stdout + usage.stderr else []


flags = {side: build_flags(side) for side in sides}


def run(corpus, side):
    cache = os.path.join(work, "cache-" + side)
    shutil.rmtree(cache, ignore_errors=True)
    binary = os.path.join(work, tool + "-" + side)
    argv = {
        "vxtest": [binary, "-cache", cache, *flags[side], "-all", "-no-config", "--", "-short"],
        "vxlint": [binary, "-no-config", "-no-cache", "-rules", "no-init,forbid-call,deny-import", "."],
        "vxfmt": [binary, "-no-cache", "-l", "."],
    }[tool]
    log = os.path.join(work, "last-" + side + ".log")
    start = time.monotonic()
    with open(log, "w") as out:
        proc = subprocess.Popen(argv, cwd=os.path.join(work, "corpus", corpus), stdout=out, stderr=subprocess.STDOUT)
        _, status, usage = os.wait4(proc.pid, 0)
    wall = time.monotonic() - start
    code = os.waitstatus_to_exitcode(status)
    if code not in okexit:
        with open(log) as f:
            tail = f.read()[-4000:]
        sys.exit(f"{side} ({' '.join(argv)}) exited {code} on {corpus}:\n{tail}")
    return wall, usage.ru_utime + usage.ru_stime, usage.ru_maxrss / 1024, code


for corpus in ["x-mod", "go-cmp"]:
    for side in sides:
        run(corpus, side)
    got = {side: [] for side in sides}
    for i in range(runs):
        for side in sides if i % 2 == 0 else reversed(sides):
            got[side].append(run(corpus, side))
    for side in sides:
        wall, cpu, rss, code = zip(*got[side])
        rows.append((corpus, side, statistics.median(wall), statistics.median(cpu), statistics.median(rss), sorted(set(code))))

lines = [
    f"{tool}, first run (no result cache, warm GOCACHE), median of {runs}. old = `{old_ref}`, new = `{new_ref}`.",
    f"Build flags: old `{' '.join(flags['old']) or 'default'}`, new `{' '.join(flags['new']) or 'default'}`. Every run exited with one of {list(okexit)}.",
    "",
    "| corpus | ref | wall s | CPU s | peak RSS MB | exit codes |",
    "| --- | --- | --- | --- | --- | --- |",
]
for corpus, side, wall, cpu, rss, codes in rows:
    lines.append(f"| {corpus} | {side} | {wall:.2f} | {cpu:.2f} | {rss:.0f} | {','.join(map(str, codes))} |")
text = "\n".join(lines) + "\n"
print(text)
summary = os.environ.get("GITHUB_STEP_SUMMARY")
if summary:
    with open(summary, "a") as f:
        f.write(text)
PY
