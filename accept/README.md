# Acceptance harness

This directory checks one claim on real code: on a repository's own `.golangci.yml`, vxc reports what golangci-lint 2.15.0 reports and formats files the way the formatters that config enables do. Where vxc differs, the harness says where and gives a class for each difference.

Everything a reader needs to check a run is committed here. Third-party code is not: the repositories are cloned from GitHub at pinned commits when the harness runs.

| File | What it holds |
| --- | --- |
| [`repos.jsonl`](repos.jsonl) | The pinned repositories, one JSON object per line: commit, stars when picked, SPDX licence, config path and version, Go version of `go.mod`, the lint and format commands their CI runs (best effort, with a permalink to the CI line) and why each was picked |
| [`causes.jsonl`](causes.jsonl) | Known causes of differences, one per line, each with the issue that tracks it. The report groups the differences of the run by them; a cause changes a verdict only when its line has `"accepted": true` |
| [`known-differences.jsonl`](known-differences.jsonl) | Accepted divergences, one per line. Each line has a reason and a link to the [`lint/DIVERGENCES.md`](../lint/DIVERGENCES.md) section that explains it. Each section it links names the cause |
| [`schema/`](schema) | JSON Schemas (draft 2020-12) of every file the harness reads or writes: `repos`, `known-differences`, `causes`, `side`, `comparison`, `summary`, the vxtest bench `vxtest-bench.results` and `vxtest-bench.runs`, and the shared `common` definitions; `go test ./app/accept` in `bench` checks each committed `*-vxtest-bench` result against them |
| `results/<date>/` | `summary.json` (see `schema/summary.schema.json`) and `report.md` of one run over every repository. This directory is the source of every run; [`docs/benchmarks/acceptance/`](../docs/benchmarks/acceptance/README.md) keeps only the copies the site cites |

## The three sides

Each repository runs three times, from the same commit. Each run uses its own copy-on-write copy of the clone, so none of them changes the clone:

| Side (`ACCEPT_SIDE`) | Runs |
| --- | --- |
| `golangci` (base) | `golangci-lint run -c <config> ./...` and `golangci-lint fmt -c <config>` with the repository's config. For a v1 config, `golangci-lint migrate --skip-validation` runs first, as anyone moving to golangci-lint 2.15.0 must do |
| `vxc-readthrough` | `vxlint -format json .` with the repository's `.golangci.yml` as it is (a v1 config is not converted). vxlint hands the linters it does not have to golangci-lint, the pinned one, and adds their findings to its own |
| `vxc-migrate` (alias `vxc`) | `vxc migrate -write .`, then `vxlint -config vxc.yml -delegate=false` and `vxfmt -config vxc.yml -w .`. The notes of `vxlint migrate -format json` and `vxfmt migrate -format json` are recorded too |

A repository with no golangci-lint config at its root has `config` and `configVersion` set to `none`. golangci-lint then runs with `--no-config`, its default set (errcheck, govet, ineffassign, staticcheck, unused) and gofmt for `fmt`; `vxc migrate` has nothing to migrate, so the vxc sides pass `-no-config` to `vxlint` and `vxfmt` to use their defaults without searching for config files (`vxlint -delegate=false` on `vxc-migrate`). The side outputs list this under `overrides`. A repository whose module is not at the root names it in `dir`: every step runs there and every path is relative to it. A repository the harness cannot run at all keeps its line with an `exclude` reason, and the run lists it under `excluded`.

The vxc sides find the config by discovery at the root, so the harness refuses a `config` that is not at the root or that another config file would shadow in golangci-lint's lookup order (`.golangci.yml`, `.yaml`, `.toml`, `.json`).

Each side writes the same normalized shape (`schema/side.schema.json`):

- the findings, each with its file path relative to the repository root, line, column, golangci-lint linter name, the check inside the linter (`SA1019`, `var-naming`) and the message;
- the exit codes;
- the files the formatters change, each with the sha256 of its new content, and the hash of the whole diff;
- the exact commands, the tool versions with the sha256 of each binary and the Go version that built it, and the wall time, CPU time and peak memory of each step.

Two settings are changed on every side so the comparison sees every finding:

- golangci-lint runs with `--max-issues-per-linter=0 --max-same-issues=0`;
- in the copy the vxc sides use, the caps in the config (`issues.*` in `.golangci.yml`, `max-*` in `vxc.yml`) are set to 0. With no config (`none`), vxlint applies the default caps of golangci-lint, so it runs with `-max-issues-per-linter=0 -max-same-issues=0`.

Every such change is listed under `overrides`. When `vxc migrate` writes no caps at all, that is listed too, because golangci-lint caps at 3 and 50 by default and vxlint does not cap.

## Reading a verdict

The comparison and summary include `typecheckFindings` per side, a subset of `findings`. An `identical` verdict can mean the tools reported the same load error. Do not use a comparison for timing when either side reports a typecheck finding. Historical summaries without this counter do not prove it was zero.

For each repository, each vxc side is compared with `golangci` (`schema/comparison.schema.json`). The verdict is `identical` with no difference at all, `known` when the only differences are `known` ones (a line of `known-differences.jsonl`, or a cause line of `causes.jsonl` marked `accepted`), and `different` otherwise. An accepted cause is the environment's or the tree's, never a vxc defect: the same failure on both sides (same failing steps, same exit statuses, so nothing completed to compare), a typecheck finding for a package the runner cannot load (cgo header, pkg-config library), and linters v1 configs never had (`wsl_v5`, `exhaustruct_v5`, unported linters of `vxc migrate`). A side that fails alone, other exit statuses, or any other finding stays `different`. The harness first sets aside the findings that are equal in file, line, column, linter and message. It then sorts what is left into one class each:

| Class | Meaning |
| --- | --- |
| `known` | Matched by a line of `known-differences.jsonl` |
| `missing-linter` | vxc-migrate only: reported by golangci-lint only, by a linter that vxc migrate did not port. On vxc-readthrough, which delegates such linters, the same finding is a `missing-finding` |
| `ignored-config-key` | vxc-migrate only: from a linter that vxc migrate ported without some of its settings (status `partial`, or a `settings.<linter>` key it did not carry). Treat it as the likely cause, not as proof |
| `generated-file` | In a file with a generated-code marker before its `package` clause, the lax rule of golangci-lint |
| `exclusion-preset` | Reported by vxc only. An exclusion preset of the config that golangci-lint ran (`comments`, `std-error-handling`, `common-false-positives`, `legacy`) drops it |
| `depguard-default` | Reported by golangci-lint only, from depguard's default `Main` list, which golangci-lint applies when the config has no depguard rules |
| `position` | Same file, linter and message, at another line or column |
| `message` | Same position and linter, with another message |
| `rule` | Same file and line, reported by revive on both sides as `exported`, `unused-parameter` and `receiver-naming` (`lint/DIVERGENCES.md#revive-rule-order`); different unless `known-differences.jsonl` lists it |
| `extra-finding` | Reported by vxc only, with no cause above |
| `missing-finding` | Reported by golangci-lint only, with no cause above |
| `formatter` | A file that one side's formatters change and the other's do not, or change differently. For `vxc-readthrough`, which has no formatter step, the formatter findings of the two lint runs are compared instead |
| `exit-code` | The lint or fmt exit codes differ, or a side failed: a step that did not run, a migrate or fmt step with a non-zero exit, a lint exit above 1, a missing JSON output, or caps that could not be removed. A failed side is never `identical`, even when both sides fail the same way; that case is `known` through the accepted cause `same-failure`. The detail has the first error |

`summary.json` also has `headline`, the verdicts per vxc path with known ones and failed comparisons counted apart from identical and different ones (`vxaccept all` exits 0 when none is different), and `causes`: every difference that is not `known`, grouped by the first line of `causes.jsonl` that matches it (path, class, linter and a regular expression over the message, or over the detail of a formatter or exit-code difference), or by class, linter and check when none does (an id starting `auto/`), ranked by the number of repositories it hits. Each entry of `repos` carries its `breakdown`: every difference of that comparison counted by cause, class, linter and check, known ones included, so the ranking can be summed again from `summary.json` alone (a test does it for every committed summary).

`gaps` lists what the migrate commands report they did not carry over: unsupported linters, unsupported keys, partial settings, caps not written, and formatters that move from lint to `fmt:`.

## Rerunning

You need [mise](https://mise.jdx.dev), git and network access to GitHub and the Go module proxy. mise installs the pinned Go. The harness builds golangci-lint 2.15.0 itself, with that Go: it checks the sum of `github.com/golangci/golangci-lint/v2@v2.15.0` from `go mod download` against the one it pins, then runs `go install -trimpath github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0` into `$ACCEPT_CACHE/golangci-bin/<version>-<go>/`. The upstream release binary is not used: it is built with an older Go whose importer cannot read the export data of the run's toolchain, and revive's type-aware rules then report nothing ([`golangci-release-export-data`](../lint/DIVERGENCES.md#golangci-release-export-data)). `ACCEPT_GOLANGCI` names another golangci-lint binary instead; the harness still refuses any version other than 2.15.0 and prints a warning when that binary was built with another Go than the run. Every tool in the side outputs and in `summary.json` carries `go`, the Go version that built it, so a skew shows.

```sh
mise run accept                                    # every repository; writes accept/results/<today>/
mise run accept -- -only prometheus/prometheus     # some of them
mise run accept:one -- prometheus/prometheus       # three sides and two comparisons, printed as one line each
ACCEPT_SIDE=golangci mise run accept:side -- prometheus/prometheus
ACCEPT_SIDE=vxc-migrate mise run accept:side -- prometheus/prometheus
mise run accept:compare -- golangci.json vxc-migrate.json
```

`vxaccept inputs [-root dir] <owner/name>` prints the JSON `inputs` object that `vxaccept side` would record for `ACCEPT_SIDE`. For example, run `ACCEPT_SIDE=golangci vxaccept inputs prometheus/prometheus` to check a stored golangci-lint result before rerunning it. Planning can clone the repository, build tools and probe the environment. It skips migration, linting and formatting and writes no side output. An empty `digest` rules out reuse.

The `digest` is an HMAC keyed by a per-cache salt, so you can compare digests only within one `ACCEPT_CACHE`. When comparing inputs across caches, omit both `digest` and `harness`, as the acceptance reuse key does.

The cache is `ACCEPT_CACHE`, by default `vxc-accept` under the user cache directory, for example `~/.cache/vxc-accept` on Linux. It holds:

- `repos/<owner>__<name>`: the clones, shallow, at the pinned commit, reused while they are clean;
- `work/`: the copies the sides run in;
- `golangci-cache/<binary>/<side>`: a golangci-lint cache for each golangci-lint binary (the first 12 hex digits of its sha256) and each side, so the base and the delegated run do not share one, and so a run never reads results another build of 2.15.0 cached: golangci-lint's cache key holds its version, not the Go that built it;
- `golangci-bin/<version>-<go>/`: the golangci-lint the harness built, reused while it was built with the Go of the run;
- `bin/<commit>`: the vxc tools, built with `-trimpath -buildvcs=false` from the current checkout, or from the checkout `ACCEPT_VXC` names (so a change to the harness does not change the tools under test); a clean commit whose tools are already there is not built again. With `ACCEPT_VXC_BIN` set to a directory of prebuilt `vxc`, `vxlint` and `vxfmt` and `ACCEPT_VXC_COMMIT` to the commit they were built from, nothing is built and no vxc checkout is needed: `-root` can be any folder holding this `accept/` directory;
- `tmp/<owner>__<name>`: the `TMPDIR` of every step of that repository, so runs of different repositories in parallel do not share golangci-lint's lock file;
- `out/<owner>__<name>/`: the side outputs (`<side>.json`) and the comparisons (`comparison-<side>.json`), every difference included;
- `logs/`: the stdout and stderr of every step.

Every step runs with an environment the harness builds from scratch; nothing is inherited. It holds `PATH` (for `vxc-readthrough` first a private directory whose `golangci-lint` is the pinned binary, so vxlint delegates to it, then the toolchain's `GOROOT/bin`, then the host directories of the C compilers, of the assembler and linker the C compiler runs, and of `git`, which golangci-lint runs for `new-from-*` and `relative-path-mode: gitroot`), `HOME` and `TMPDIR` (scratch directories under the cache), `GOCACHE`, `GOMODCACHE`, `GOPATH`, `GOPROXY` and `GOSUMDB` (as the host's `go env` resolves them), `GOENV=off`, `GOTOOLCHAIN=local`, `GOWORK=off`, `GOFLAGS` (the `accept/repos.jsonl` value, with the config's `run.modules-download-mode` appended as a last `-mod` for `vxc-migrate`, as golangci-lint passes it), `CGO_ENABLED`, `CC` and `CXX` (as the host's `go env` resolves them, so cgo files are linted as users lint them), `GOMAXPROCS=4` (the width of a measurement lane, never the harness's CPU affinity; `accept/repos.jsonl` may set another value), `GOLANGCI_LINT_CACHE` for the sides that run golangci-lint, then the `accept/repos.jsonl` env, which may not set `PATH`, `HOME`, `TMPDIR` or `GOENV`. A value that holds credentials (URL userinfo, or a name with TOKEN, SECRET, PASSWORD or similar) reaches the process as it is, but every side output, comparison and log stores only its salted fingerprint.

`-reuse` reads a side output left by an earlier run only if that run did not fail and the digest of its recorded `inputs` equals the digest of the current ones. The digest is an HMAC, keyed with a salt kept in the cache, of the raw inputs: the repository, commit, directory, config path, version and bytes, the side, the sha256 of the vxaccept binary and the step time limit, tool versions and hashes, the whole env of each step, and, per step, `go env -json` run with that env in its module directory and the sha256 of the `go` launcher, the selected toolchain's `GOROOT/bin/go`, `GOROOT/go.env` and `compile`, the `CC`, `CXX`, `as`, `ld` and `git` the step PATH resolves (the `CGO_*` flags are in `go env`), and, for `vxc-readthrough`, the delegated `golangci-lint`. System headers and libraries that cgo reads are not hashed. When an input cannot be identified or resolves outside the pinned tree (a failed probe, files in the clone outside its commit, a tracked symlink, a `replace` directory, a `go.work` or its `use` entries, a plugin or a goheader `template-path` that resolves outside the clone, with `${config-path}` and `${base-path}` replaced as golangci-lint does for the config's `run.relative-path-mode`, a `template-path` with any other `${...}`, a gocritic `ruleguard` `rules` pattern, expanded the same way, that names or globs a file outside the clone, or a plugin that cannot be read), the side is not reused and the log says why. With `-reuse-failed` it also replays a failed side of the same inputs, logged as a replay, to assemble a summary without running that side again. `accept:side` exits 1 when its side failed.

`vxaccept all -replay` (and `vxaccept one -replay`) assembles a run from the side outputs already in `out/<owner>__<name>/`, as they are, failed ones included: it never resolves inputs, clones, builds or runs a tool, so it needs no clone, no toolchain and no tool on `PATH`. It stops with exit 2 on a missing output, an unreadable one, or one whose side, repository or commit is not the one `accept/repos.jsonl` pins. This is how a CI aggregate builds one summary from outputs that per-repository jobs produced on other machines, whose inputs digests it cannot reproduce. `-replay` excludes `-reuse` and `-reuse-failed`.

Timings are one run each, with whatever caches the machine already has. Read them as orders of magnitude, not as a benchmark.

## Adding repositories

Add a line to `repos.jsonl` with every field of `schema/repos.schema.json`, pinned to a full commit. Then run `mise run accept` and commit the new `results/<date>/`. A difference goes into `known-differences.jsonl` only once `lint/DIVERGENCES.md` explains it.
