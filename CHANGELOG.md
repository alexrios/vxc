# Changelog

All notable changes are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

## [0.5.1] - 2026-12-15

### Fixed

- The GitHub Action loads again: in v0.5.0 the description of `install-only` was not valid YAML, so every job that used the action failed in "Set up job".

## [0.5.0] - 2026-12-15

### Added

- A one-line installer, `curl -fsSL vxc.versatile.sh/install | sh`, downloads the release archive for the platform, checks it against the release's `SHA256SUMS` and installs `vxc`, `vxc-typed`, `vxlint`, `vxfmt` and `vxtest` into `~/.local/bin`.
- `vxc lint` takes several directories or package patterns in one run, checks golines itself through vxfmt, and loads the dependencies that did not change from go's export data instead of type-checking their source.
- When it reads a golangci-lint config, vxlint reports conflicting testifylint settings, empty importas packages, unknown goheader names and invalid rewrite rules, and suggests replacement settings for gomodguard and wsl.
- A new syntax rule, `silent-skip` (category `suspicious`, on by default), reports `t.Skip()` and `t.SkipNow()` called with no reason in `_test.go` files.
- The GitHub Action has an `install-only` input that puts vxc on PATH and stops, for jobs that run `vxc fmt` or another command themselves, and saves one cache per job, matrix leg and working directory.
- vxtest, in preview, takes `go test`'s flags and package patterns as they are and runs only the packages a change can affect. A result cache replays a package whose test binary did not change, and up to four linked test binaries per package are kept, so a revert or a branch switch links nothing.
- vxtest's opt-in engines: `-build native` or `scheduled` builds and links test binaries itself, including `-cover`, `-coverpkg`, `-race`, `-tags`, `-bench`, `-fuzz` and the profile flags (the default stays `-build go`, with a fallback to `go test -c` per package); `--granularity test` or `auto` narrows a package to the tests a change reaches (the default stays `package`); `-split N` or `auto` runs a long package as several processes.
- vxtest runs vet on the vxlint binary when one that speaks its vet protocol is next to vxtest or on `PATH` (`-vet-engine auto`, the new default; `-vet-engine go` keeps go's vet). It shares a remote cache with a standard-library bundle, writes JUnit, OTLP and versioned JSON outputs, and reports a package without test files that fails to build or load as `go test` does. A GitHub Action, `versatile-sh/vxc/test/action`, replaces `go test ./...` in one step.
- vxtest's flags, exit codes and output schemas follow the promise of its Compatibility page; preview means its speed and behaviour still change. On GitHub-hosted runners it shows no gain over `go test` on small repositories and can be slower after an edit (#653), and on Linux a test that starts a setuid helper such as `fusermount3` runs twice on its first run.
- vxaudit, in the new `audit` module and not in the release archives, checks Go test suites for tests that cannot fail: a static pass for test smells and a mutation pass (`-mutate`) for functions no test checks, with its settings in `.vxaudit.yaml` (see `audit/README.md`).
- Not in this release: a fixer (`golangci-lint run --fix`, #654), the severity gosec gives each finding when no severity rule sets one (#655), and a language server for `vxc lint`.

### Changed

- vxlint runs every linter of golangci-lint 2.15.0 natively: 115 linter names (47 syntax, 68 typed, the deprecated `gomodguard`, `exhaustruct` and `wsl` beside their successors), among them all 46 govet passes, the 160 staticcheck checks, the 105 rules of revive, the 108 checkers of gocritic, and gosec, ginkgolinter and testifylint. No upstream analyzer runs inside vxlint any more; parity tests still compare each linter with its upstream, and the option tests compare 95 govet and 416 staticcheck settings with golangci-lint 2.15.0. With `-delegate` on, golangci-lint still runs beside vxlint for what vxlint does not run: a linter name it does not know, a formatter setting vxfmt does not read, a few `wsl_v5` and `exhaustruct_v5` settings, and a custom plugin (`linters.settings.custom`), which needs a golangci-lint built with `golangci-lint custom`.
- The `-typed-off` levers `native` and `native:<check>` are removed, since there is no hosted analyzer left to switch to; either value is now a usage error.
- On the same pinned commits of 100 public Go repositories (62 with a `.golangci.yml`, 38 on golangci-lint's default linters), vxlint gives the same findings and exit codes as golangci-lint 2.15.0 on 91 when it reads the config as it is (57 of the 62 with a config), and on 90 after `vxc migrate`. No finding of an enabled linter differs. On 8 others (9 after `vxc migrate`) the two tools report different typecheck findings for a package that does not load at that commit (a `//go:embed` pattern of a build output, a generated package that is not committed, a cgo header the runner lacks); on 6 of them vxlint reports one that golangci-lint does not. On 1, mudler/LocalAI, both tools fail the same way. The data is in `accept/results/2026-12-15-gha/`.

### Fixed

- vxfmt aligns Swagger annotations as swaggo does (and `vxc migrate` carries swaggo into the `fmt` section), uses the golines v0.16.0 shortener, and no longer differs from golangci-lint 2.15.0 on two golines shapes (an `&&` chain in a call argument, a method chain led by a long raw string).
- vxfmt leaves a file named on the command line alone when a configuration excludes it (`exclusions.paths` or `exclusions.generated`), as golangci-lint 2.15.0 fmt does, and prints it unchanged without `-l`, `-w` or `-d`; with no configuration file it formats the file, as gofmt does.
- vxlint keeps gocritic's emission order when `uniq-by-line`, `max-same-issues` and `max-issues-per-linter` choose which findings survive, and matches more of golangci-lint's setup warnings.
- The GitHub Action no longer restores a cache built for another `go.sum` or lint config, and a second action step or a concurrent matrix leg no longer fails to reserve its cache key.


## [0.4.0] - 2026-12-10

### Added

- vxc is a suite of Go tools in one binary, `vxc`, with `vxc lint`, `vxc fmt` and `vxc migrate`. The linter and the formatter also ship as their own binaries, vxlint and vxfmt. This is the first release with download archives for the GitHub Action.
- `vxc lint` reads a `.golangci.yml` as it is and reports what golangci-lint 2.15.0 reports. It runs syntax rules per file as soon as each file is parsed, with no package loading. With `-typed` it also runs analyzers on type-checked packages, one package at a time, with a cache per package. That covers every go vet pass of golangci-lint's `govet`, the 160 checks of staticcheck, and the golangci-lint linters under their own names: of 115 linters, 57 run on vxc's own code, 57 run the upstream analyzer unmodified and 1 is partial. When a config enables a linter vxc lacks, vxc runs golangci-lint for it and merges its findings. Output is `text`, `json`, `sarif` or `github`; `-new-from-rev` and the other new-code filters, `//nolint`, exclusions and the issue caps work as in golangci-lint. A daemon and a shared remote cache (HTTP or S3) keep the typed cache warm across runs.
- `vxc fmt` runs gofmt (`-s`, `-r`), gofumpt, goimports, gci and golines in one pass over each file, byte-identical to each tool run in golangci-lint's order, with a cache; `-l`, `-w`, `-d`, `-check` and standard input.
- `vxc migrate` proposes one `vxc.yml`, written with `-write`, from a `.golangci.yml`, `.vxlint.yml` or `.vxfmt.yml`, and reports what it carries in full, in part or not at all.
- The modules `lint`, `kit`, `fmt` and `parser` retract v0.2.0 and v0.3.0: tags of an earlier history of this repository, published before v0.1.0, which `go install …@latest` picked. That is also why the version goes from 0.1.0 to 0.4.0.
- The documentation site has a playground at `/playground`: paste Go code, see the diff vxfmt would apply, and list the findings of the syntax rules of vxlint with line and column. Both run as WebAssembly in the browser, so no code is uploaded; rules that need a module, a configuration file or type information run only in the command.
- Install with `go install vxc.versatile.sh/cmd/vxc@v0.4.0 vxc.versatile.sh/cmd/vxc/vxc-typed@v0.4.0` (Go 1.27.3 or later).
- Not in this release: a fixer, a language server for `vxc lint` (vxfmt has one) and the `swaggo` formatter.

### Changed

- `vxc migrate` prints a short summary instead of the full report: the files it read, the golangci-lint release vxc matches (2.15.0) and, when the one installed is another, that its findings differ from that release's, what it carries and what it does not, and the next commands. `vxc migrate -v` prints the full report. The proposed `vxc.yml` goes to standard output when that is not a terminal, or with `-v`.
- The site and the benchmark pages show the 2026-12-08 runs on 100 public Go repositories against golangci-lint 2.15.0: of the 67 where both tools gave the same findings, vxlint was faster on 52 beyond the noise band, with empty caches (median 6.80x) and after a one-file edit (median 2.57x), and slower on none. The parity run has 90 repositories identical and 10 known through their config, none different. The data is in `docs/benchmarks/acceptance/2026-12-08/` and `accept/results/2026-12-08-gha/`.

## [0.1.0] - 2026-12-08

### Added

- First public tag of vxc. It has no download archives, and `go install …@latest` of some modules still picked older tags; 0.4.0 fixes both.

[Unreleased]: https://github.com/versatile-sh/vxc/compare/v0.5.1...HEAD
[0.5.1]: https://github.com/versatile-sh/vxc/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/versatile-sh/vxc/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/versatile-sh/vxc/compare/v0.1.0...v0.4.0
[0.1.0]: https://github.com/versatile-sh/vxc/releases/tag/v0.1.0
