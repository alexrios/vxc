# Changelog

All notable changes are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

### Added

- The GitHub Action has an `install-only` input: `true` puts vxc on PATH and stops, with no golangci-lint, no lint run and no cache, for jobs that run `vxc fmt` themselves.

### Fixed

- The GitHub Action saves one cache per job, matrix leg and working directory instead of one per workflow run, so a second action step or a concurrent matrix leg no longer fails to reserve the key and restores its own cache.
- The GitHub Action no longer restores a cache built for another go.sum or lint config: the bare restore-key is gone, and a restore reaches only an earlier run with the same config hash.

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

[Unreleased]: https://github.com/versatile-sh/vxc/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/versatile-sh/vxc/compare/v0.1.0...v0.4.0
[0.1.0]: https://github.com/versatile-sh/vxc/releases/tag/v0.1.0
