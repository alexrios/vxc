# vxaudit

vxaudit checks Go test suites for tests that cannot fail, and for functions that tests run but never check. It has two passes:

- A static pass reads the test files and reports test smells (VXA001 to VXA006).
- A mutation pass (`-mutate`) replaces each function body with a zero-value return and reports the mutants that no test kills. It also reports functions whose mutant survives (VXA100), tests that add no kill (VXA101), and, with `-prune`, a smaller suite that kills the same mutants.

The gate is set by a policy file, a baseline, or flags. The exit code tells CI whether the suite passes.

## Requirements

- Go, with the toolchain that builds the packages under test.
- Packages must build and their tests must run locally.

## Quick start

Build the command from a checkout of this module:

```sh
go build -o vxaudit ./cmd/vxaudit
```

Run the static pass on the module in the working directory:

```sh
./vxaudit ./...
```

Run the mutation pass and fail when any mutant survives:

```sh
./vxaudit -mutate -max-survived 0 ./...
```

Write a JSON report and render it later:

```sh
./vxaudit -mutate -o report.json ./...
./vxaudit merge -format md report.json
```

## Command line

Usage: `vxaudit [flags] [packages]`. The packages are Go package patterns; the default is `./...`. Packages are read relative to the working directory.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-mutate` | false | Run the mutation pass. |
| `-matrix` | false | Mutation pass in matrix mode: each covering test runs alone against each mutant, so the kills of every test are known. Needed for VXA101 candidates. `-prune` turns it on. |
| `-select` | `cover` | Tests run per mutant: `cover` runs only the tests whose coverage reaches the function; `all` runs every test of the package. |
| `-j` | min(4, GOMAXPROCS) | Parallel mutant jobs; `-j 1` is the serial path. |
| `-timeout-factor` | 3 | A mutant's timeout is this multiple of the baseline run time of its tests. |
| `-min-timeout` | 10s | Lower bound of a mutant's timeout. |
| `-o` | `-` | Output file; `-` writes to standard output. |
| `-format` | see below | `pretty`, `md`, `ai`, `json`, `text`, `sarif` or `agent`. `text` is an alias of `pretty`. |
| `-keep` | false | Keep the temporary mutant trees instead of deleting them. |
| `-since` | empty | Mutate only functions whose lines changed since this git revision. Works with `-mutate`. |
| `-cache` | the user cache directory, `vxaudit` subdirectory | Mutant result cache directory. Empty disables the cache. |
| `-fail-under` | 0 | Exit 1 when the mutation score (killed / (killed + survived)) is below this value, from 0 to 1. Needs `-mutate`. |
| `-max-survived` | -1 | Exit 1 when more mutants survive than this. -1 disables the check. Needs `-mutate`. |
| `-allow-partial` | false | Exit 0 even when a package's tests could not be built or run, or mutants have no verdict. By default such a run exits 1 and lists the packages. Needs `-mutate`. |
| `-prune` | false | Prove the smallest suite that kills every mutant the full suite kills. Needs `-mutate`. Implies `-matrix`. |
| `-oracle` | 0 | Re-check this many mutant verdicts with an independent build. 0 disables it. Needs `-mutate`. |
| `-usd-per-minute` | 0.008 | CI price in USD per minute, used for the cost estimate. |
| `-runs-per-month` | 1000 | CI runs of this suite per month, used for the cost estimate. |
| `-config` | `.vxaudit.yaml`, `.vxaudit.yml` or `.vxaudit.json` in the working directory | Config file: the run settings, the gate and a level. A missing file means none. `-policy` is the same flag. See [Config file](#config-file). |
| `-level` | `standard` | Aggressiveness preset: `quick`, `standard` or `thorough`. See [Config file](#config-file). |
| `-exclude` | empty | Path glob of files left out of mutation and of static findings, relative to the module root. Repeatable. |
| `-print-config` | false | Print the effective run settings and gate with the source of each value, and exit. `vxaudit config [flags]` does the same. |
| `-baseline` | empty | Baseline file of accepted debt. A missing file means no baseline. |
| `-update-baseline` | false | Write the baseline. Creates it when missing; when it exists, removes the entries that no longer apply and never adds one. Needs `-baseline`. |
| `-shard` | empty | Analyze only shard `i/n` of the packages, for example `2/5`. |
| `-owners` | true | Assign CODEOWNERS owners to findings and mutants. |
| `-deterministic` | false | Zero the timing and cache fields so two runs on the same inputs produce identical output. |

Flag validation fails with exit code 2 when a value is out of range, when `-prune`, `-oracle`, `-fail-under` or `-max-survived` is used without `-mutate`, or when `-update-baseline` is used without `-baseline`.

### Output formats

- `pretty`: a text summary for a terminal. Colour is used only when standard output is a terminal and `NO_COLOR` is not set. Gate reasons are written to standard error.
- `md`: Markdown.
- `ai`: a compact line-based format for language models. Each line has `k=` (kind), `f=` (file and line), `t=` (test), `fn=` (function), `g=` (gain in ms) and `p=` (prompt).
- `json`: the full report. This is the default when `-o` names a file.
- `sarif`: SARIF 2.1.0. Findings map to their rule ids; VXA100 and VXA101 are reported too.
- `agent`: an ordered list of tasks, each with kind, rule, file, test, why, prompt, evidence and expected gain.

Default format: `pretty` on standard output, `json` when `-o` names a file.

## Subcommands

### `vxaudit ci`

Runs the test step of a CI job in one pass: it plans the tests a diff can affect, builds their test binaries once, runs them, mutates the changed functions and writes one report.

```sh
vxaudit ci -base origin/main -fail-under 0.8 -emit junit=ci.xml -emit sarif=ci.sarif -emit md=ci.md
```

- **Plan.** Changed packages and every package that imports them are selected. With an impact map (`vxaudit select -record -o <cache>/map.json`) only the tests that cover the change run. A change that cannot be attributed (`go.mod`, a file outside every package) runs the whole suite, and so does a suite where selection cannot pay.
- **Build.** The test binaries of the selected packages are built in one batch and stored under the cache directory by content address, so a later run with unchanged sources skips the link. Keep `-cache` (default: the user cache directory) between runs.
- **Run.** Selected packages run in parallel. A failed test is retried `-retries` times (default 1); a test that fails and then passes is reported as flaky and does not fail the pass. The vet checks `go test` runs first run too (`-vet=false` turns them off).
- **Mutation.** When the diff touches Go code and the tests pass, only the changed functions are mutated, against the tests that cover them (`-mutate=false` skips it). Every `vxaudit` mutation flag applies.
- **Gates.** A failing test or package, a mutation score below `-fail-under`, a new test that covers mutated code and kills none of its mutants (VXA403) and a test slower than `-test-budget` times its stored baseline (VXA404, baseline written by `-update-times`) are reported; the exit code is 1 when a test fails or the policy fails.
- **Report.** One result is written to `-o` as `-format` and to every `-emit FORMAT=FILE`.

`-replay N` measures the wall of the pass against `go test ./...` over the last N Go commits and lists every failure `go test` reports that the pass missed (`MISS`: its outcome changed with the commit) and every steady failure the pass never ran (`UNSEEN`).

- **Shard.** `-shard i/N` runs shard i of N machines. Selected tests are placed one by one, longest first, on the lightest shard by the time recorded in `-shard-history FILE` (a run history file every shard must read), the cache baseline and package walls; a whole package stays in one piece and a test with no record counts as the mean of the known ones. Mutation is split by package the same way. Each shard report carries a digest of the planned units; `vxaudit merge` refuses shards that planned different work, miss a shard or repeat one, and its output equals the unsharded run.

`vxaudit merge` of shard reports applies the policy gate like an unsharded run: `-fail-under`, `-max-survived`, `-config` (or `-policy`), `-baseline`, `-allow-partial`, `-emit FORMAT=FILE`, and a failed test fails it. When any shard has a failing test the merged report drops the mutation and sets `mutation_blocked`, as an unsharded run skips mutation after a failure. `-history FILE` adds the time of every merged test to a run history file, which the next `-shard-history` splits by.

The GitHub Action takes `shard: i/N` and the action in `action/merge` joins the shards; `action/examples/sharded.yml` shows a four-shard matrix with the merge job, the run history travelling in the CI cache.

The composite GitHub Action in `action/action.yml` runs the pass with cache save and restore, a pull request comment and optional code scanning upload.

### `vxaudit merge`

Merges JSON reports from several runs, for example one per shard, into one report and renders it.

```sh
vxaudit merge [-o file] [-format fmt] [-usd-per-minute x] [-runs-per-month n] report.json...
```

At least one report file is required. Exit code 0 on success, 2 on error.

### `vxaudit mcp`

Serves the Model Context Protocol over standard input and output (newline-delimited JSON-RPC). It takes no arguments. The tools are:

- `analyze`: run vxaudit on Go packages and return the `ai` report. Arguments: `patterns`, `dir`, `mutate`, `prune`, `since`, `oracle`.
- `report`: render a saved JSON report. Arguments: `path`, `format` (`ai`, `md`, `agent`, `json`).
- `explain`: explain a rule and how to fix it. Argument: `rule`.
- `next_task`: return the highest-gain task of a saved report. Arguments: `path`, `skip`.

### `vxaudit attest`

Signs a report into an evidence bundle and verifies it. The bundle holds the report, its SHA-256, the commit and whether the checkout had uncommitted changes, and an ed25519 signature.

```sh
vxaudit attest keygen [-out dir]
vxaudit attest sign -report report.json -out bundle.json [-key vxaudit.key] [-repo .]
vxaudit attest verify [-pub vxaudit.pub] [-commit sha] bundle.json
```

- `keygen` writes `vxaudit.key` (mode 0600) and `vxaudit.pub` to the directory given by `-out`.
- `sign` reads the commit and the `origin` URL (without credentials) from the checkout named by `-repo`.
- `verify` checks the report hash and the signature. With `-commit`, it also checks that the bundle describes that commit. Flags may come before or after the bundle file.

### `vxaudit verify`

Same as `vxaudit attest verify`.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | The run passed the gate, or a subcommand succeeded. |
| 1 | The gate failed (analyze), or `attest verify` found a mismatch. |
| 2 | Usage or configuration error, or any other error. |

The gate fails when at least one reason is set: a failing finding, a score below `min_score`, more survivors than `max_survived`, or, with a baseline, a new failing finding or more new survivors than `max_new_survived`. An expired waiver adds a VXA900 finding, which fails the gate under the same `fail_on` rule as any other finding. Each reason is printed; with `pretty` they go to standard error.

## Static smells

| Rule | Name | Severity | Meaning |
| --- | --- | --- | --- |
| VXA001 | no-assertion | error | The test makes no assertion. |
| VXA002 | tautological-assertion | error | An assertion compares a value with itself. |
| VXA003 | sleep-in-test | warning | The test sleeps for a fixed time. |
| VXA004 | missing-helper | warning | A test helper fails the test without calling `t.Helper`. |
| VXA005 | empty-test | error | The test has no body. |
| VXA006 | fatal-in-goroutine | error | `t.Fatal`, `FailNow`, `Skip` or similar is called from a goroutine other than the test's. |
| VXA009 | order-dependent-test | warning | With `-prune`: the test passes in the full suite but fails once the tests it relies on are removed, or alone. The prune keeps those providers. |

`vxaudit mcp` tool `explain` gives the same text for each rule.

## Mutation results

Each function with a body and a zero-value return is mutated, except `init`, `main` in package `main` and generated files: its body starts with a zero-value return, guarded by a runtime check of the active mutant. A package is built once with all of its mutants, and each mutant is chosen at run time through the `VXAUDIT_MUTANT` environment variable. In the default `cover` selection, only the tests that cover a function are run against its mutant, and the cheapest test (by baseline wall time) runs first. A mutant can have these statuses: `killed`, `survived`, `timed_out`, `not_covered` (no test reaches it), `compile_error` and `skipped`.

- VXA100, pseudo-tested function: the mutant survives, so the covering tests pass without the body. It is reported as an error with the function, the covering tests and a fix prompt. Survivors count toward the gate through `max_survived`, `min_score` and `max_new_survived`, not through `fail_on`.
- VXA101, redundant test: a test whose every kill another test also makes, or that kills nothing, reported as a deletion candidate with its wall time per run. Without `-prune`, it is computed in matrix mode; with `-prune`, only the tests that the proof removes are reported. It is a warning and does not fail the gate.
- Prune (`-prune`): finds a small set of tests that kills every mutant killed by the full suite, then runs the kept tests against those mutants. If a mutant is no longer killed, the missing killers are added and the check repeats, up to three rounds. The prune is reported as proven only when every mutant is still killed and the kept tests pass. Candidates come from a proven prune only.

## Config file

`.vxaudit.yaml` (or `.vxaudit.yml`) in the working directory, or the file named by `-config`, holds the run settings, the gate and a level. The older `.vxaudit.json` is still read and holds the gate keys only. When two of the three files exist, vxaudit exits 2 and names them. A file named `.vxprove.json` is read only when none of them exists, with a deprecation note on stderr.

```yaml
run:
  level: quick
  operators: extreme,cond,boundary,arith,logic,incdec
  since: origin/main
  exclude:
    - "**/*_gen.go"
    - internal/legacy/**
  arid: true
  budget: 5m
  jobs: 4
  timeout_factor: 10
  min_timeout: 500ms
  max_timeout: 2m
  verdict: exact
  confirm_survivors: true
  cache: .cache/vxaudit
min_score: 0.8
max_survived: 40
max_new_survived: 0
fail_on: [error, VXA003]
ignore:
  - rule: VXA005
    path: internal/legacy/**
    reason: generated fixtures, removed in the next release
    expires: 2027-03-31
  - path: pkg/calc/calc.go
    line: 12
    operator: arith
    reason: equivalent mutant
```

An unknown key, at the top level or under `run`, is an error with its line number, and so is a value of the wrong type. The YAML subset is the one the peer configs use: mappings, lists (block or `[a, b]`), quoted or plain scalars and `#` comments; anchors, tags and multi-line scalars are refused.

### Run keys

Each `run:` key sets the flag of the same meaning. A test fails when a flag that is not a `run:` key is neither listed as an exclusion nor mapped.

| Key | Flag | Value |
| --- | --- | --- |
| `level` | `-level` | `quick`, `standard` or `thorough` |
| `operators` | `-operators` | comma-separated classes, or `all` |
| `since` | `-since` | git revision |
| `only` | `-only` | list of `file:line:column:operator` |
| `exclude` | `-exclude` | list of path globs |
| `arid` | `-arid` | `true` or `false` |
| `budget` | `-budget` | duration such as `5m`, `0` for none |
| `jobs` | `-j` | integer, `0` for auto |
| `timeout_factor` | `-timeout-factor` | number above 0 |
| `min_timeout` | `-min-timeout` | duration |
| `max_timeout` | `-max-timeout` | duration, `0` for none |
| `verdict` | `-verdict` | `exact` or `votes` |
| `confirm_survivors` | `-confirm-survivors` | `true` or `false` |
| `cache` | `-cache` | directory, empty to disable |

`operators` and `budget` act only with `-mutate`; without it the file or preset value is shown by `vxaudit config` as not applied, and is no error.

### Precedence

An explicit flag beats the file, the file beats the level preset, and the preset beats the built-in default. `-thorough` is a flag: the settings it names win over the file. The gate keys keep their existing rule: `-fail-under` and `-max-survived` can only tighten `min_score` and `max_survived`.

`vxaudit config [flags]` (or `-print-config`) prints the effective values and where each one came from:

```text
config file: .vxaudit.yaml
run:
  level      quick         .vxaudit.yaml:2
  operators  extreme,cond  level quick
  jobs       5             flag -j
  cache      <home>/.cache/vxaudit  default
gate:
  min_score  0.8           .vxaudit.yaml:20
```

### Levels

| Level | Sets |
| --- | --- |
| `quick` | `since` to the base ref when one exists (`origin/$GITHUB_BASE_REF`, else `origin/main`, else `origin/master`; none means the whole code), `operators` to `extreme,cond,boundary,arith,logic,incdec`, `budget` to `2m`, `arid` to `true` |
| `standard` | nothing: the built-in defaults; a `-mutate` run left without a `budget` still gets `10m` once it plans more than 5000 mutants, with a progress line saying so (`-budget 0` keeps it unbounded) |
| `thorough` | `operators` to `all`, `budget` to `0` (none), `confirm_survivors` to `true` |

`-mutate` prints a progress line on stderr every 10 seconds (`-progress`, `0` to disable, `-q` disables it): the phase (rewrite, build and baseline, mutants, verify), its count, the mutants planned and the time elapsed. Under a budget, preparing the packages' tests may take at most half of it; packages not prepared by then are skipped and the report is partial.

`quick` compares with the base ref; when no `.go` file differs from it, one line on stderr names the ref and says to run `-level standard` for the whole tree.

A level changes only the knobs of its row, so every other setting stays at its default. A level does not turn mutation on; pass `-mutate` as before.

### Migrating

`vxaudit migrate` writes `.vxaudit.yaml` by default, keeping the `run:` section and the gate keys already in it. `vxaudit migrate -o policy.json` writes JSON. A Gorgon `suppress:` list becomes `ignore` waivers with `line`, `column` and `operator`, and the Gorgon compat mode applies it with the peer's rules.

## Policy file

The gate keys below are read from the config file at the top level of `.vxaudit.yaml` or in `.vxaudit.json`, with the same meaning in both. Unknown keys are an error.

```json
{
  "min_score": 0.8,
  "max_survived": 40,
  "max_new_survived": 0,
  "fail_on": ["error", "VXA003"],
  "ignore": [
    {
      "rule": "VXA005",
      "path": "internal/legacy/**",
      "reason": "generated fixtures, removed in the next release",
      "expires": "2027-03-31"
    }
  ],
  "include": "../org-policy.json",
  "include_sha256": "<sha256 of ../org-policy.json>"
}
```

Keys:

- `min_score`: lowest mutation score, from 0 to 1. Checked only without a baseline, and only when some mutant was judged.
- `max_survived`: most survived mutants allowed. Checked only without a baseline. Must not be negative.
- `max_new_survived`: most survived mutants that are not in the baseline. Checked only with a baseline.
- `fail_on`: rule ids or severities (`error`, `warning`, `info`) whose findings fail the gate, compared case-insensitively. When empty, findings of severity `error` fail the gate.
- `ignore`: waivers. Each needs at least one of `rule`, `path`, `test` or `key`. `path` is a glob: a pattern without `/` matches the file's base name, and a pattern with `/` matches path segments, with `**` for any number of segments. `expires` is a `YYYY-MM-DD` date. After it, the waiver stops applying and the run reports VXA900 (expired-waiver) as an error. A waiver with `rule` or `test` never silences a mutant; a waiver with only `path` or `key` can silence a mutant.
- `ignore` waivers may also carry `line`, `column` and `operator` (an operator class such as `arith`); they then silence only that mutant of that path, and never a finding.
- `include`: a shared policy file, relative to this file or absolute. Its `include_sha256` is checked when set. An included file is YAML when its name ends in `.yaml` or `.yml`, and has no `run:` section. Includes cannot include another file. The combined policy takes the stricter `min_score` and `max_survived`, the stricter `max_new_survived`, the union of `fail_on`, and the waivers of both files.

## Baseline and ratchet

A baseline records accepted debt: the keys of the survived mutants and the fingerprints of the findings. A finding's fingerprint is its rule, file, test and an 8-byte hash of its evidence; line numbers are not part of it. Rule ids written as `VXPnnn` in a baseline, a waiver or `fail_on` or in a saved report are read as `VXAnnn`.

```sh
vxaudit -mutate -baseline .vxaudit-baseline.json -update-baseline ./...
vxaudit -mutate -baseline .vxaudit-baseline.json ./...
```

With a baseline, only new findings and new survivors fail the gate. `min_score` and `max_survived` are not checked. The ratchet is `-update-baseline`: it drops the entries that no longer occur and writes the file atomically; it never adds an entry to an existing baseline. Use `-update-baseline` to create a baseline when it is missing.

## How results are proven

- Truth corpus gate: `internal/truth` holds a hand-labelled Go corpus (`internal/truth/testdata/corpus`, labels in `internal/truth/testdata/labels.json`). `TestGate` runs the static and mutation passes on it and scores them against the labels. It fails when an error-severity rule has precision below 1, when any rule has recall below 0.9, when a function's verdict differs from its label, or when a mutant has no label. The test is skipped under `-short`.
- Independent oracle (`-oracle N`): N verdicts are sampled, half killed and half survived where possible, in a fixed order by mutant key. Each sampled mutant is built as plain source, with its body replaced by a zero return and not through the shared runtime switch, and run with `go test -overlay` against its covering tests. A mutant that does not build in one form is tried in the other. The report gives the number checked, agreeing and disagreeing, and the mismatches.
- Flaky guard: a baseline test that fails and then passes on one of two reruns is counted as flaky. A surviving mutant is re-run; it counts as killed only when two runs kill it. A mutant killed once and passing on the second run has status `skipped` and is counted as flaky, not as killed.
- Prune verification: a prune is proven only after the kept tests are run against every mutant the full suite kills, and the kept tests pass. Otherwise its candidates are not reported.
- Deterministic mode (`-deterministic`): zeroes the timing, cache and CPU fields of the report, so two runs on the same inputs and the same code give identical bytes.
- Cache: with `-mutate`, results are stored per package under a digest of the Go version, the package's files and its module. A full cache hit skips the build and the runs. The cache is not used by `-prune`. Use `-cache ""` to disable it.
- Diff mode (`-since REV`): only functions whose lines changed, and tests in changed test files, are mutated. Untracked Go files count as fully changed.
- Scale probe (`-scale`, opt-in, off by default): experimental, strict recall 1/23 on real bugs (2/23 counting one renamed fix), a fix that makes the proven finding disappear; 4 more cases prove a real quadratic that the fix leaves in place. It finds quadratic loops, repeated work and state that grows quadratically over repeated calls (VXA210-VXA218) by timing candidates at four to seven input sizes, and reports only what it measured: a fitted exponent of at least 1.8 whose 95% confidence interval excludes 1.3. VXA217 scales one captured argument (one struct field at a time) so a product of two independent collections is never reported; VXA218 calls the function n times with distinct arguments on the state captured from the package tests. Each candidate is probed with seeds captured from the tests that reach it, a package run is bounded to 15 minutes of probing, and `-scale-only RE` and `-scale-list` narrow or preview the candidates. It misses most real bugs: the input shapes that trigger them cannot be grown from the test seeds, so do not rely on it as a claim.
