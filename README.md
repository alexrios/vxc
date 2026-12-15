<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-hero-dark.svg">
    <img src="docs/assets/banner-hero-light.svg" alt="vxc: High-performance Go tools: lint and format in milliseconds. vxlint lints and vxfmt formats today." width="100%">
  </picture>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-informational" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/go-1.27-informational" alt="Go 1.27">
  <a href="https://vxc.versatile.sh"><img src="https://img.shields.io/badge/docs-vxc.versatile.sh-c6f432" alt="Docs: vxc.versatile.sh"></a>
  <a href="https://discord.gg/h92jrzRK2H"><img src="https://img.shields.io/badge/discord-join-5865F2" alt="Discord"></a>
  <a href="https://github.com/versatile-sh"><img src="https://img.shields.io/badge/github-versatile--sh-informational" alt="GitHub: versatile-sh"></a>
  <a href="https://ko-fi.com/versatile_sh"><img src="https://img.shields.io/badge/sponsor-ko--fi-ff5e5b" alt="Sponsor on Ko-fi"></a>
  <a href="https://github.com/versatile-sh/vxc/stargazers"><img src="https://img.shields.io/github/stars/versatile-sh/vxc?style=flat&label=stars" alt="GitHub stars"></a>
</p>

<p align="center">
  vxc is funded by its founders. <a href="https://ko-fi.com/versatile_sh">Sponsoring it</a>, a pull request, a star or telling us where you use it all help.
</p>

<p align="center">
  <b><a href="#install">Install</a></b> &nbsp;·&nbsp;
  <b><a href="#quick-start">Quick start</a></b> &nbsp;·&nbsp;
  <b><a href="#results">Results</a></b> &nbsp;·&nbsp;
  <a href="#how-it-works">How it works</a> &nbsp;·&nbsp;
  <a href="https://vxc.versatile.sh">Website</a> &nbsp;·&nbsp;
  <a href="docs/README.md">Docs</a>
</p>

vxc is a suite of high-performance Go tools, in the spirit of oxc: the repository is the suite and each tool is its own binary. Today it ships `vxlint`, a linter that runs a syntax rule on each file as soon as it is parsed, with no package loading and no type checking, and typed `go/analysis` analyzers on packages checked one at a time against a persistent cache. It is for teams whose linter is slow enough to be skipped before a commit.

<a id="install"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-install-dark.svg">
  <img src="docs/assets/section-install-light.svg" alt="Install" width="100%">
</picture>

`vxc` needs its typed engine `vxc-typed` next to it; options 1 and 2 also install `vxlint`, `vxfmt` and `vxtest`; the Action installs the archive of its tag and runs `vxc lint`; `go install` installs only what you name. Linux and macOS, amd64 and arm64. There is no Windows release yet.

1. One line. It downloads the release archive for your platform, checks it against the release's `SHA256SUMS`, and installs every binary into `~/.local/bin` (no sudo):

   ```sh
   curl -fsSL vxc.versatile.sh/install | sh
   ```

   Pick the directory or the version with `curl -fsSL vxc.versatile.sh/install | sh -s -- -b /usr/local/bin v0.5.0`.
2. Release archive, by hand: download `vxc_<version>_<os>_<arch>.tar.gz` and `SHA256SUMS` from [Releases](https://github.com/versatile-sh/vxc/releases), check the hash, and put the binaries side by side on your `PATH` ([step by step](https://vxc.versatile.sh/docs/guide/getting-started#from-a-release-archive)).
3. GitHub Actions: `uses: versatile-sh/vxc@v0.5.0` installs the archive of its tag, checked against its checksums, and, when the workspace holds a `.golangci.*` config, golangci-lint 2.15.0 for what vxc delegates to it (a linter name vxc does not know, a formatter setting vxfmt does not read), checked against the SHA-256 the action pins, and runs `vxc lint` with annotations, the cache and `only-new-issues`; `install-only: true` only puts vxc on PATH.
4. `go install` compiles from source: about 30 s on a fast 10-core machine and more on a laptop, after about 270 MB of modules to download, with a 640 MB build cache. It needs Go 1.27.3 or later (an older Go downloads that toolchain itself through `GOTOOLCHAIN=auto`):

   ```sh
   go install vxc.versatile.sh/cmd/vxc@latest vxc.versatile.sh/cmd/vxc/vxc-typed@latest
   ```

   This gives you `vxc` and `vxc-typed` only, so you run `vxc lint`. `vxlint`, `vxfmt` and `vxtest` are not installed by it: each needs its own `go install` line ([below](#quick-start)).

Every way to install, step by step: [Getting started](https://vxc.versatile.sh/docs/guide/getting-started).

The documentation, in English and Portuguese, is at [vxc.versatile.sh](https://vxc.versatile.sh).

<sub>vxc stands for versatile experience compiler. Built by [versatile.sh](https://versatile.sh).</sub>

<a id="what-it-is"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-what-it-is-dark.svg">
  <img src="docs/assets/section-what-it-is-light.svg" alt="What it is" width="100%">
</picture>

vxc is a suite of Go tools, each its own binary:

| Tool | Does | Status |
|---|---|---|
| `vxlint` | Linter | Available |
| `vxfmt` | Formatter: gofmt, gofumpt, goimports, swaggo, gci and golines in one pass, byte-identical to each ([docs/vxfmt.md](docs/vxfmt.md)) | Available |

`vxlint` runs syntax rules per file without loading packages, and with `-typed` it runs typed analyzers per package. What ships today:

| Command | Does |
|---|---|
| `vxlint` | Runs the syntax rules over a module, in parallel, and prints findings sorted by position |
| `vxlint -typed` | Runs typed analyzers (every go vet pass of golangci-lint's `govet`, the SA, S, ST and QF checks of staticcheck, native golangci-lint linters under their own names, two of go-lint) on type-checked packages, with a cache per package |
| `vxfmt` | Formats Go files with gofmt (`-s`, rewrite rules), gofumpt, goimports, swaggo, gci and golines in one pass, with a cache; `-l`, `-w`, `-d`, `-check`, standard input; `vxfmt migrate` reads golangci-lint formatter settings |

It ships the five syntax rules of [go-lint](https://github.com/versatile-sh/go-lint): `doc-comment` (a doc comment of at most two lines on exported symbols, no other comment), `adr-ref`, `clock-seam`, `env-root` and `layout`. Each is checked against `vlint -<rule>` by the parity test. Three more are the syntax-only linters of the shared golangci config, checked against `golangci-lint` by the same test: `no-init` (gochecknoinits), `forbid-call` (forbidigo) and `deny-import` (depguard). `blank-assign` is golangci-lint's `dogsled`, written from a black-box specification and checked against golangci-lint's output on its cases. `named-result` is golangci-lint's `nonamedreturns`, written from a black-box specification and checked against golangci-lint's output on its cases. `max-line-length` is golangci-lint's `lll`, written from a black-box specification and checked against golangci-lint's output on its cases. `file-header` is golangci-lint's `goheader`, written from a black-box specification and checked against golangci-lint's output on its cases. `decl-groups` is golangci-lint's `grouper`, written from a black-box specification and checked against golangci-lint's findings on its cases. Typed analyzers run with `-typed`: `copylocks`, `errorsas`, `lostcancel`, `nilness`, `printf` and `unusedresult` give the findings of `go vet` and of golangci-lint's `govet` with the same analyzers, the 160 checks of `staticcheck` (95 SA, 35 S, 18 ST and 12 QF) those of `staticcheck` and of golangci-lint's `staticcheck`, and `errstring` and `noskipenv` those of `vlint`, each checked by a parity test. All 115 golangci-lint linters run natively, including all 68 typed linters, and vxfmt includes all 6 formatters, so vxlint replaces golangci-lint for checking: on 100 public repositories no finding of an enabled linter differs ([Results](#results)). Not in this release: a fixer (`--fix`), gosec's own severity in the output ([#655](https://github.com/versatile-sh/vxc/issues/655)) and a language server for `vxc lint`. [docs/linters-coverage.md](docs/linters-coverage.md) lists every golangci-lint linter with its status.

| For | You get | Start with |
|---|---|---|
| **A team running golangci-lint** | The same findings from the `.golangci.yml` you have, every linter native | [Migrate from golangci-lint](https://vxc.versatile.sh/docs/guide/linter/migrate-from-golangci-lint) |
| **A team running go-lint** | The doc-comment check in milliseconds, before every commit | [Quick start](#quick-start) |
| **A team running gofmt and goimports** | One formatter, byte-identical to each, with a cache | [docs/vxfmt.md](docs/vxfmt.md) |

<a id="how-it-works"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-how-it-works-dark.svg">
  <img src="docs/assets/section-how-it-works-light.svg" alt="How it works" width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/diagram-architecture-dark.svg">
  <img src="docs/assets/diagram-architecture-light.svg" alt="vxc architecture. vxlint reads the Go files the go tool would build, parses each file once with vxc_parser, lazily for function bodies, runs the syntax rules on it, and merges the findings of the typed tier, which loads packages with kit/load and runs the analyzers one package at a time against a persistent cache, through levels and nolint directives into text, JSON or SARIF. vxfmt checks a stat and content cache and runs a single pass or the gofmt, gofumpt, goimports, swaggo, gci and golines chain, then writes the output. vxtest, in preview, takes the changed files from git, selects the packages whose tests they reach through the reverse import closure, schedules them longest first within a memory budget and runs go test with a result cache. All three share the parser, the loader, the worker pool and the content-addressed cache of the kit module." width="100%">
</picture>

1. The walker lists the files `go list ./...` would see: it stops at nested modules and skips `testdata`, `vendor` and hidden folders.
2. A pool of workers, one per core, loads each file under the build constraints of the current platform and parses it once.
3. Every syntax rule runs on that tree. A rule never sees types, so nothing is compiled.
4. Findings are sorted by file, line and column, so the output is the same on every run.

Details: [ARCHITECTURE.md](ARCHITECTURE.md).

<a id="results"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-results-dark.svg">
  <img src="docs/assets/section-results-light.svg" alt="Results" width="100%">
</picture>

On the same pinned commits of 100 public Go repositories, 62 with a `.golangci.yml` and 38 on golangci-lint's default linters, against golangci-lint 2.15.0 ([run 49431022517](https://github.com/versatile-labs/acceptance/actions/runs/49431022517), 2026-12-15, vxc `f8b51309`):

| vxc path | Same findings and exit code | Differs only on a package that does not load | Same failure on both tools | Different |
|---|---:|---:|---:|---:|
| Reads the config as it is | 91 | 8 | 1 | 0 |
| After `vxc migrate` | 90 | 9 | 1 | 0 |

No finding of an enabled linter differs. Where a package does not load at the pinned commit (a `//go:embed` pattern of a build output, a generated package that is not committed, a cgo header the runner lacks), the two tools report different typecheck findings; on 6 of the 8 vxlint reports one that golangci-lint does not. Among the 62 repositories with a config, 57 are identical when vxlint reads it as it is. Every repository and its findings: [accept/results/2026-12-15-gha/report.md](accept/results/2026-12-15-gha/report.md).

The same rule with the same findings, at four cores:

| prometheus, 751 files | vxlint | vlint, warm cache | vlint, cold cache |
|---|---|---|---|
| Wall time | 0.152 s | 2.33 s | 220 s |
| Peak memory | 33 MB | 871 MB | 2,989 MB |
| Findings | 15,381 | 15,381 | 15,381 |

`vlint` is the linter Versatile runs today (go-lint v0.3.1); `vlint -doccomment` runs only the doc-comment rule, the same rule vxlint runs here, so the findings match and the ratio compares equal work. That is 15x faster warm and about 1,500x cold. Method, every table and the caveats: [docs/benchmarks/results.md](docs/benchmarks/results.md). Open [the benchmarks page](https://vxc.versatile.sh/docs/guide/linter/benchmarks) in a browser for the sortable tables.

<!-- generated: verdicts.mjs floor -->
vxc's target: at least 10x against every peer in every scenario, on wall time, CPU time, peak memory and, where recorded, instructions. Only records of the current binary count: 0 scenario metrics met, 0 below 10x (none), 91 stale (recorded on an older binary or peer, re-measuring) across 9 pairs and 87 unmeasured across 11 pairs; [every row with its gap](docs/benchmarks/results.md#the-10x-floor).
<!-- /generated -->

<a id="quick-start"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-quick-start-dark.svg">
  <img src="docs/assets/section-quick-start-light.svg" alt="Quick start" width="100%">
</picture>

Install `vxc` (see [Install](#install)), then:

```sh
cd your-module
vxc migrate          # from a .golangci.yml: the vxc.yml it would write, and what it does not carry
vxc lint
```

Supported platforms: Linux and macOS, on amd64 and arm64, from the release archives. Windows builds (`mise run build:cross` compiles every module of `go.work` for it; the benchmark module `bench` does not build there) but is untested and not part of the releases or the Action: no behaviour there is checked, and the typed engine's daemon and process cleanup do nothing special on it. vxc is built and tested with Go 1.27.3; repositories with the go1.27.4 toolchain were also exercised, and older Go versions are not yet compared.

Each tool also installs as its own binary. This `vxlint` links the typed engine. For the fastest start when most runs need only the syntax rules, install the syntax-only `vxlint` and the typed engine it starts next to it, `vxlint-typed`; the findings are the same ([Where the typed engine runs](docs/configuration.md#where-the-typed-engine-runs)):

```sh
go install github.com/versatile-sh/vxc/lint/cmd/vxlint@latest
go install github.com/versatile-sh/vxc/lint/cmd/lean/vxlint@latest github.com/versatile-sh/vxc/lint/cmd/vxlint-typed@latest
```

On cobra it ends with one line per finding (576 of them) and a summary on standard error:

```text
args.go:22:6: exported PositionalArgs has no doc comment
files=36 excluded=1 bytes=511547 findings=576 errors=0 warnings=0
```

The exit status is 0 with no error findings, 1 with at least one, and 2 when a flag, the config file or a file is bad; it also gives golangci-lint's 3 for a bad `.golangci.yml`, 4 on `-timeout`, 5 when there is no Go file to lint and 7 for a `revive` setting golangci-lint refuses ([exit codes](docs/configuration.md#output-and-exit-codes)). A finding at `warn` level is printed but does not fail the run.

<a id="usage"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-usage-dark.svg">
  <img src="docs/assets/section-usage-light.svg" alt="Usage" width="100%">
</picture>

```sh
vxlint -count .                            # totals only
vxlint -rules none -typed all .            # only the typed analyzers, cached per package
vxlint migrate -write .                    # write .vxlint.yml from a golangci-lint, revive or staticcheck config
vxlint -workers 4 .                       # fix the core budget
vxfmt -l .                                 # list files vxfmt would change
vxfmt -w .                                 # format in place
vxfmt migrate                              # read golangci-lint formatter settings
```

Write a rule: [docs/rules/authoring.md](docs/rules/authoring.md). Reproduce the numbers: [docs/benchmarks/methodology.md](docs/benchmarks/methodology.md).

<a id="configuration"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-configuration-dark.svg">
  <img src="docs/assets/section-configuration-light.svg" alt="Configuration" width="100%">
</picture>

| Flag or variable | Default | What it does |
|---|---|---|
| `-workers` | `GOMAXPROCS` | Parallel workers |
| `-full-parse` | off | Build every function body into the tree, even when no rule reads it. A syntax error inside a body is reported either way, so the flag is kept for compatibility |
| `-max-same-issues`, `-max-issues-per-linter` | the config, else no cap | Keep at most this many findings with the same text, or per linter, as golangci-lint does; `0` keeps every one; beats the same keys of a read golangci-lint config |
| `-uniq-by-line` | on | Keep one finding per file and line, as golangci-lint does (the rule that sorts first wins); `-uniq-by-line=false`, or `uniq-by-line: false` in `.vxlint.yml`, reports every finding |
| `-config`, `-no-config` | the `lint:` section of the nearest `vxc.yml`, else the nearest `.vxlint.yml`, up to the module root, else a `.golangci.yml` | Use a given config file (a `vxc.yml` reads its `lint:` section), or ignore every one (`vxlint` then runs golangci-lint's default set, `vxfmt` plain gofmt) |
| `-explain-config` | off | Print the config file the run uses, and any it ignores |
| `-tags` | `build-tags` of the config file, else the `-tags` of `GOFLAGS` | Comma-separated build tags the files and the typed analyzers are selected under; `-build-tags` is golangci-lint's name for it |
| `-timeout` | none | Fail the run with exit status 4 when it takes longer than this, as golangci-lint does |
| `-max-warnings` | `-1`, never | Fail the run, exit 1, when there are more warnings than this |
| `-new`, `-new-from-rev`, `-new-from-merge-base`, `-new-from-patch`, `-whole-files` | off | Report only the findings on lines a change adds, or with `-whole-files` anywhere in a changed file ([New code only](docs/configuration.md#new-code-only)); use one of the first four |
| `-rules` | the enabled rules | Run exactly these rules, or `none`; beats the config file |
| `-typed` | the `typed` list of the config file | Typed analyzers or groups to run, `all` or `none` |
| `-cache-dir`, `-no-cache` | `vxc` in the user cache directory | Where the cache of both tiers lives (`lint/`, `typed/`), or run without it |
| `-delegate` | on | When vxlint runs a `.golangci.yml` directly, run golangci-lint for the enabled linters vxlint has nothing for and merge their findings; `-delegate=false` skips them |
| `-physical-positions` | off | Report a finding where the file holds it, not at the position a `//line` directive names; golangci-lint reports the directive position, which is the default here |
| `-fail-unreadable` | off | Exit 2 on a Go file without read permission. By default vxlint silently skips the file. |
| `-ignore-nolint` | off | Report what `//nolint` directives would silence, to compare with `go vet` or `staticcheck`, which do not read them |
| `-timings` | off | Print the calls and the time of each syntax rule and phase (load, parse, bodies) to stderr, to see where a run spends its time; use it with `-no-cache`, since files replayed from the cache run no rule |
| `-remote-cache` | none | A shared typed cache behind the local one: `http(s)://host/prefix` (`vxlint cache-server`, token in `VXC_CACHE_TOKEN`) or `s3://bucket/prefix`; only trusted runs should write it ([threat model](docs/configuration.md#where-the-typed-engine-runs)) |
| `-remote-cache-readonly`, `VXC_CACHE_READONLY` | off | Read the remote cache and never write it, for pull-request runs |
| `-typed-engine`, `VXLINT_TYPED_ENGINE` | `auto` | Configurable, also `typed-engine` in `.vxlint.yml`: where the typed analyzers run, `auto`, `inprocess`, `subprocess`, `daemon` or `off`; `auto` is `inprocess` in a binary that links the typed engine and `subprocess` in the syntax-only one ([Where the typed engine runs](docs/configuration.md#where-the-typed-engine-runs)) |
| `-typed-executable`, `VXLINT_TYPED_EXECUTABLE` | this binary, else `vxlint-typed` next to it, else on `PATH` | Configurable, also `typed-executable` in `.vxlint.yml`: the typed engine that `subprocess` and `daemon` start |
| `-daemon` | off | The same as `-typed-engine daemon`: a background daemon keeps the typed cache in memory; `vxlint daemon -stop` stops it |
| `-loader` | `kit` | How the typed tier lists packages: `kit` (vxc's own loader, with a `go list` fallback) or `go-list` |
| `-typed-off` | none | Engine levers to switch off for measurement; findings do not change |
| `-format` | `text` | `text`, `json`, `sarif` (2.1.0) or `github` (Actions annotations) |
| `GOOS`, `GOARCH`, `GOFLAGS=-tags=...` | the host | The build constraints `lint` honours, read by `go/build` |

A `.vxlint.yml` sets each rule, or a whole category of rules, to `off`, `warn` or `error`, the options of a rule, per-file overrides of levels and options, shared settings and excluded files, can `extends` other files and the `vxc:recommended` preset, and is validated strictly: an unknown key or rule is an error with its line number. A `//nolint:rule` comment silences a finding with the semantics of golangci-lint, and the golangci linter names `gochecknoinits`, `forbidigo` and `depguard` are accepted.

```yaml
extends: [vxc:recommended]
categories:
  restriction: warn
rules:
  doc-comment: warn
  nolint-unused: warn
options:
  forbid-call:
    exclude-dirs: [app, cmd, tools]
overrides:
  - files: ["internal/legacy/**"]
    rules: {doc-comment: off}
  - files: ["tools/**"]
    options:
      forbid-call: {exclude-dirs: [tools]}
exclude: ["*.pb.go"]
```

One `vxc.yml` can hold the config of `vxlint` and `vxfmt`, a section per tool (`lint:`, `fmt:`), each with exactly the keys of the tool's own file; `.vxlint.yml` and `.vxfmt.yml` keep working, and `vxc migrate -write` joins them (or a `.golangci.yml`) into one file. Unknown keys fail with the closest key (`did you mean "rules"?`).

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/versatile-sh/vxc/main/docs/vxc.schema.json
lint:
  rules: {layout: warn}
fmt:
  enable: [gofmt, goimports]
```

Every key, option, default and the precedence of flags, environment and files: [docs/configuration.md](docs/configuration.md), with JSON Schemas for editors in [docs/vxc.schema.json](docs/vxc.schema.json) and [docs/vxlint.schema.json](docs/vxlint.schema.json).

<a id="development-and-tests"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-development-and-tests-dark.svg">
  <img src="docs/assets/section-development-and-tests-light.svg" alt="Development and tests" width="100%">
</picture>

```sh
mise install && lefthook install
mise run check                                   # lint, race tests, fuzz, conformance, Rust probe, README lint, docs site, Semgrep
mise run conform                                 # every tool against its peers: at least 100 equal scenarios each
go test -race ./kit/... ./lint/... ./test/...     # the tests alone, from the workspace root (bench: cd bench && go test -race ./...)
VX_PARITY_DIR=/path/to/module mise run parity   # same findings as vlint on a real module
```

The tests cover the rule with want-annotated fixtures and a fuzz target, the walker and build constraints, identical output across every worker count under the race detector, the measurement runner, and the command line. Requirements and code rules: [CONTRIBUTING.md](CONTRIBUTING.md).

<a id="security"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-security-dark.svg">
  <img src="docs/assets/section-security-light.svg" alt="Security" width="100%">
</picture>

`vxlint` only reads files. `vxfmt` rewrites a file only when you pass `-w`. To report a vulnerability, see [SECURITY.md](SECURITY.md).

<a id="contributing"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-contributing-dark.svg">
  <img src="docs/assets/section-contributing-light.svg" alt="Contributing" width="100%">
</picture>

See [CONTRIBUTING.md](CONTRIBUTING.md). How it is built: [ARCHITECTURE.md](ARCHITECTURE.md). Changes: [CHANGELOG.md](CHANGELOG.md).

<a id="sponsors"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-sponsors-dark.svg">
  <img src="docs/assets/section-sponsors-light.svg" alt="Sponsored by" width="100%">
</picture>

<table align="center">
  <tr>
    <td align="center" width="140"><a href="https://github.com/versatile-sh/vxc/issues/new?title=Sponsor"><strong>?</strong><br><sub>your logo here</sub></a></td>
    <td align="center" width="140"><a href="https://github.com/versatile-sh/vxc/issues/new?title=Sponsor"><strong>?</strong><br><sub>your logo here</sub></a></td>
    <td align="center" width="140"><a href="https://github.com/versatile-sh/vxc/issues/new?title=Sponsor"><strong>?</strong><br><sub>your logo here</sub></a></td>
    <td align="center" width="140"><a href="https://github.com/versatile-sh/vxc/issues/new?title=Sponsor"><strong>?</strong><br><sub>your logo here</sub></a></td>
    <td align="center" width="140"><a href="https://github.com/versatile-sh/vxc/issues/new?title=Sponsor"><strong>?</strong><br><sub>your logo here</sub></a></td>
  </tr>
</table>

vxc has no sponsors yet. It is built in the open and stays MIT. If your team runs Go in CI and wants faster lint, format and test runs, sponsoring pays for the maintenance and the benchmark hardware, and puts your logo here. [Open an issue titled "Sponsor"](https://github.com/versatile-sh/vxc/issues/new?title=Sponsor) to talk.

<a id="license"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-license-dark.svg">
  <img src="docs/assets/section-license-light.svg" alt="License" width="100%">
</picture>

MIT. The doc-comment rule and its fixtures are adapted from go-lint, also MIT; see [NOTICE](NOTICE). See [LICENSE](LICENSE). Every dependency linked into the binaries is permissively licensed, and `mise run licence` keeps it so.
