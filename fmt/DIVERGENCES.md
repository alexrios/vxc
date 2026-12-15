# vxfmt divergences

vxfmt's contract is byte-identical output to the standalone reference tools at the versions it pins: gofmt of Go 1.27.3, gofumpt v0.12.0, goimports of golang.org/x/tools v0.53.0 and gci v0.14.0. Where vxfmt deliberately differs from one of them, the entry says so. This file also records every known case where another tool that runs the same formatters gives different output, with its cause. Conformance is a measure: each entry says what was checked.

The conformance suite (`mise run conform`) accepts the differences listed here and no other.

## vxfmt vs standalone gci v0.14.0: standard packages come from the toolchain

| | |
|---|---|
| Decision | vxfmt decides gci's `standard` section from the toolchain's standard library: every package directory of `GOROOT/src` outside `cmd`, `internal`, `vendor` and `testdata` (`gomod.StdPackages`; the pinned x/tools table plus its symbol-less packages, such as `time/tzdata`, when GOROOT is unreadable). gci's built-in list is generated from go1.25rc1 and lacks packages added in Go 1.27, such as `crypto/mldsa`: standalone gci puts them in the `default` section, which is a gci bug, not behaviour vxfmt copies. When vxfmt reads a golangci-lint config (`vxfmt` with no vxfmt config, and `vxc lint`), the section is golangci-lint 2.15.0's own table instead (`gomod.GolangciStdPackages`, 185 packages generated from go1.27.0), so the output is that release's on every toolchain |
| Where it shows | kubernetes 43cbb94ee84: `pkg/apis/certificates/validation/validation_test.go`, `pkg/kubelet/certificate/keyalgorithm/keyalgorithm.go`, `pkg/kubelet/certificate/keyalgorithm/keyalgorithm_test.go`, `test/integration/serviceaccount/external_jwt_signer_test.go` import `crypto/mldsa`. Standalone gci v0.14.0 (and v0.13.7) moves it; vxfmt keeps it standard |
| Agreement | golangci-lint 2.15.0 fmt embeds gci's section code with a standard list generated from go1.27.0, so it also keeps `crypto/mldsa` standard: on these files vxfmt and golangci-lint fmt agree, and the kubernetes golangci-lint fmt row is equal work. Checked per formatter on the 4 files: standalone gofmt -s, gofumpt and goimports report none, standalone gci reports all 4, golangci-lint fmt with only gci reports none |
| Tests | `TestGciStandardSectionFollowsTheToolchain` (fails when gci's own list catches up, so this entry is dropped); `mise run fmt-parity` counts a file that differs from standalone gci only because it imports such a package as `divergent`, not as a difference, and the breaking suite has one (`mldsa.go`). Under a golangci-lint config: `TestGciStandardSectionIsGolangciLintsTableUnderAGolangciConfig`, the option-parity recordings `gci/case-standard-table` and `gci/case-standard-table-defaults`, and `TestGciStandardTableIsThePeers`, which fails when the committed table is not the one in golangci-lint's module |
| Differences in the set | `GOROOT/src` also holds packages behind build tags or experiments (`arena`, `crypto/boring`, `syscall/js`, `simd`, `runtime/asan`, `builtin`); all are standard under a vxfmt config. golangci-lint's go1.27.0 table lacks five of the go1.27.3 toolchain's: `builtin`, `runtime/asan`, `runtime/msan`, `simd` and `simd/archsimd`. golangci-lint 2.15.0 puts an import of one of them in the `default` section, and so does vxfmt under a golangci-lint config and under the `.vxfmt.yml` or `vxc.yml` that `vxfmt migrate` and `vxc migrate` write from one, which set `settings.gci.golangci-standard` |

## vxfmt vs standalone gci v0.14.0: a file with at most one import goes through gofmt

| | |
|---|---|
| Decision | With gci and no gofmt, gofumpt or goimports stage before it, vxfmt runs gofmt (without `-s`) on gci's result, as golangci-lint 2.15.0 fmt does (`pkg/goformatters/gci/gci.go` calls `format.Source` on every result). After one of those stages the file is already gofmt's output, so vxfmt does not print it again; seed `gci-after-gofmt-formfeed-comment` keeps the single pass and the formatter chain in step there. Standalone gci, v0.13.7 and v0.14.0 alike (`pkg/gci/gci.go` is the same file), returns a file with no import or with at most one import other than `"C"` unchanged, so `package A` newline `import"a"` stays as written; golangci-lint fmt and vxfmt print `package A`, a blank line, `import "a"` |
| Where it shows | Only a file that is not gofmt-clean and has at most one import, formatted with gci alone or gci and golines. With gofmt, gofumpt or goimports enabled the file is already gofmt-clean when gci runs, so the outputs match |
| Agreement | golangci-lint fmt with only gci: byte-identical on no import, one import, one grouped import, comments, `import "C"` with and without another import, CRLF, and code that `-s` would simplify. Five gci golden cases have at most one import and an input gofmt changes: `golden/gci/cgo-block`, `golden/gci/cgo-block-mixed`, `golden/gci/comment`, `golden/gci/comment-without-whitespace`, `golden/gci/one-import`; vxfmt prints gofmt's output for them |
| Tests | `TestGciWithoutGofmtFormatsFilesWithAtMostOneImport` (golangci-lint fmt's recorded output); `TestGciCases` expects gofmt's output for the five golden cases; `mise run fmt-parity` counts a gci file with at most one import whose vxfmt output is gofmt's as `divergent` |

## vxfmt agrees with gci and golangci-lint fmt: two sections of equal specificity drop every import

| | |
|---|---|
| Behaviour | A config in which two `prefix(...)` sections match an import equally (a duplicated prefix) makes gci's `Format` return no result and no error, and `LoadFormat` then writes an empty `import ()`. Standalone gci v0.14.0, golangci-lint 2.15.0 fmt (gci v0.13.7) and vxfmt all print that, on `-d`/`diff` and on stdin |
| Decision | vxfmt copies it, since the contract is the reference tools' bytes; do not rely on a duplicated prefix |
| Tests | `TestEqualSpecificitySectionsMatchUpstream` |

## gci localmodule: standalone gci v0.14.0 or golangci-lint 2.15.0, by the config read

| | |
|---|---|
| Behaviour | Standalone gci v0.14.0 configures `localmodule` from `go.work` in the working directory (every `use` module is local), else from `./go.mod` or `$GOMOD`, and fails when neither is there. golangci-lint 2.15.0 (gci v0.13.7) passes one module path: the module of the `go.mod` at or above the working directory, `go.work` ignored; with no `go.mod` above, `golangci-lint fmt` and `run` stop with exit 3 |
| Decision | Under a `.vxfmt.yml` or a `vxc.yml` fmt section vxfmt follows standalone gci v0.14.0. When it reads a golangci-lint config (`vxfmt` with no vxfmt config, and `vxc lint`), it follows golangci-lint: the nearest `go.mod` from the working directory (`vxc lint`: from the linted directory), and without one an error that names the missing `go.mod`, exit 2 |
| Agreement | Black-box against golangci-lint 2.15.0 fmt and run: a `go.work` root with and without its own `go.mod`, a module directory inside a workspace, a package directory below the `go.mod`; byte-identical trees and the same findings. Only the error case differs, in text and exit code (2 against 3). An invalid section (`sections: [bogus]`) or a `sections` value golangci-lint cannot load stops vxfmt with golangci-lint's text and exit 3 (`TestGciSectionsMatchGolangciLint`) |
| Tests | `TestGolangciLocalModuleIsTheGoModModuleNotTheWorkspace`, `TestGolangciLocalModuleComesFromTheGoModAboveTheWorkingDirectory`, `TestGolangciLocalModuleWithoutAGoModFails` |

## Generated files: named on the command line, or found by a walk

Peers: standalone gofmt, gofumpt, goimports and gci format a generated file they are given by name; golangci-lint fmt excludes generated files (`exclusions.generated`) when it walks, even if a path names one. vxfmt follows both: with no configuration file a named generated file is formatted, as the standalone formatters do; with a configuration file (`.golangci.yml`, `.vxfmt.yml` or a `vxc.yml` fmt section) the exclusion (`lax` by default, `strict`, `disable`) drops a generated file whether it is named or found by walking a directory, as golangci-lint fmt does. Scenario `vxfmt/generated-named`.

## golines: use the pinned version as the reference

vxfmt follows golines v0.16.0, the version golangci-lint 2.15.0 embeds. A validation sweep saw an extra blank line after a split method chain in a composite literal field when vxfmt was compared with a standalone golines v0.13.0; with v0.16.0 the difference is gone, so it comes from the older release, not from vxfmt. Compare with the pinned version only (`mise run fmt-parity`, or golangci-lint fmt with only golines). Scenarios `vxfmt/golines-chain/literal-field-chain` and `literal-field-chain-blank` (a long chain as a literal field value, with more fields, a comment and a blank line after it) are equal to golangci-lint's golines.

## golines: generated files

Peer: the standalone golines command. It skips a file whose leading comments look generated (`--ignore-generated`, on by default) and prints nothing for it. golangci-lint's golines formatter, and vxfmt, format every file they are given and leave generated files to `exclusions.generated` (`lax`, the default, `strict`, `disable`; same names and meanings in `.vxfmt.yml` and in `vxfmt migrate`). vxfmt therefore matches golangci-lint, the contract it follows, and differs from the standalone command by the command's own default, which golangci-lint also overrides. `mise run fmt-parity` runs the golines command with `--no-ignore-generated`, so the comparison is byte for byte.

Comparison note: on a generated file a plain `golines` run prints nothing and vxfmt, with `exclusions.generated: disable`, rewrites long lines; with the default `lax` vxfmt also leaves the file untouched, exit code 0 for both.


## golangci-lint 2.15.0 fmt: embedded tool versions

golangci-lint embeds goimports of x/tools v0.52.0 and gci v0.13.7; vxfmt pins x/tools v0.53.0 and gci v0.14.0, the standalone tools it is byte-identical to. The settings golangci-lint passes to gofumpt (an empty module path and the run module's Go version for every file) are no longer a difference: `vxfmt migrate` writes `settings.gofumpt.ignore-go-mod: true`, and when the config carries no `lang-version` vxfmt takes it from the run directory's `go.mod` (the `toolchain` line first, then `go`; go1.17 when there is no `go.mod`), so gofumpt gets the same options for every file. `vxfmt migrate` writes `lang-version` itself only when the config sits inside the module.

Comparison note: not observed as a byte difference on the five corpora (no file, exit code 0 on both); a reviewer sees none unless a file hits a change between the embedded and the pinned release, and the version gap is inherent to using the standalone tools as the reference.

## gofumpt-extra-rules-deprecation

Peer: golangci-lint 2.15.0 `fmt` and `run` with `formatters.settings.gofumpt.extra-rules: true`. golangci-lint prints `level=warning msg="[formatter] gofumpt: \`extra-rules\` is deprecated, please use \`extra.group-params\` and \`extra.clothe-returns\` instead."` on standard error (once for `fmt`, twice for `run`) and then formats with all three extra rules (group-params, clothe-returns, balance-calls), as gofumpt v0.12.0's `Options.ExtraRules` does. vxfmt and `vxc lint` read the same config, apply the same three rules with the same output and findings, and print no warning: `extra-rules` is a supported key of `.vxfmt.yml`, and `vxc lint` printed none either while it delegated the formatter, since it discards the standard error of a child that succeeds.

Comparison note: on the gofumpt extra-rules fixtures of `fmt/app/check_test.go` the formatted files, the findings, standard output and exit codes are the same; only the warning line on standard error differs.

## generated-lax

Peer: golangci-lint 2.15.0 fmt with goimports (`goimports-embedded`). Under `exclusions.generated: lax` (the default) golangci-lint fmt leaves a generated file alone even when the file is named on the command line. vxfmt does the same under a configuration file; the peer is compared with `-no-config -enable goimports`, a run with no configuration file, where vxfmt formats a named generated file as the standalone goimports does.

Comparison note: a named file with the `// Code generated ... DO NOT EDIT.` line and unformatted code comes back formatted from vxfmt and untouched from golangci-lint fmt.

## golangci-fmt-empty-file

Peer: golangci-lint 2.15.0 fmt with goimports (`goimports-embedded`). Standalone goimports, gofmt and vxfmt read an empty file as nothing to format and exit 0. golangci-lint fmt fails on it with `failed to parse file: expected 'package', found 'EOF'`. Under a configuration (a `.vxfmt.yml`, a `vxc.yml` fmt section or `-enable`), vxfmt follows golangci-lint fmt: on a file that does not parse, one `level=warning` line per failing formatter on standard error, the file untouched and not cached, exit 0; on a file with no package clause, the two `Error:` lines of golangci-lint and exit 3. With no configuration vxfmt keeps gofmt's exit 2. On standard input a program fragment such as `import "a"` is accepted as gofmt does, exit 0, where golangci-lint fmt exits 3 for a named file.

Comparison note: on an empty `.go` file vxfmt exits 0 with no output; golangci-lint fmt exits with an error.

## gofumpt-idempotent

| | |
|---|---|
| Decision | Only with `settings.gofumpt.fixed-point: true` (or `-gofumpt-fixed-point`): vxfmt runs gofumpt again on a result that gofumpt changed, up to three passes in all, and prints the fixed point; the standalone gofumpt v0.12.0, and vxfmt by default, print the first pass. Turn it on when a formatter rerun must change nothing (CI that checks idempotence, pre-commit hooks that loop) |
| Where it shows | Two adjacent lone `type`, `var` or `const` declarations with trailing comments (gofumpt issue 365): the first pass joins them into a group and leaves the comment column of the second one space short, and a second run fixes it. Standalone gofumpt is therefore not idempotent on that input; vxfmt is |
| Agreement | Every other scenario of the matrix prints the same bytes as gofumpt; a file gofumpt already leaves unchanged takes one pass |
| Tests | Scenario `vxfmt/gen/peers/gofumpt/type-comments-join` pins both sides; `mise run fmt-parity` compares the default with one gofumpt run, and `VX_FMT_FIXED_POINT=1 mise run fmt-parity` compares the option with gofumpt run to its fixed point |

## goimports-generic-group

| | |
|---|---|
| Decision | When goimports reads the exported names of a candidate package, vxfmt counts every spec of a grouped type declaration. goimports v0.53.0 lists the names of go/parser's file scope, and go/parser's resolver (Go 1.27.3 `src/go/parser/resolver.go` lines 465-479, the `defer r.closeScope()` at line 474; unchanged on master) closes a generic spec's type-parameter scope only after the whole group, so the specs after the first generic one land in that scope instead of the package scope. That is a go/parser bug (golang/go#83318), not behaviour vxfmt copies |
| Where it shows | A file that uses `b.B`, where package `b` declares `type ( A[T any] int; B int )`: vxfmt adds the import of `b`, goimports and golangci-lint fmt add none, because to them `b` does not export `B`. Not observed on the five corpora |
| Agreement | Every other export of a candidate package is the same: the oracle in `exports_test.go` (go/parser's file scope plus the specs of every type declaration) agrees on every `GOROOT/src` directory and fuzzes the rest |
| Tests | `TestLoadExportsDeclaresEveryGroupedTypeSpec` (fails when go/parser declares the later specs, so this entry is dropped); scenario `vxfmt/goimports/generic-group` |

## Golden cases of the formatters

`mise run conform:golden` runs every golden case the formatters ship through the vxfmt binary with the matching config and compares the bytes: the `cmd/gofmt` testdata (flags `-s`, `-r`, `-stdin` read from each file), the gofumpt scripts (`-extra`, `-lang`, `go mod edit`, `GOFUMPT_SPLIT_LONG_LINES`), the goimports and gci table tests, the golines testdata with its JSON configs, and every golden output run through vxfmt again to prove it stable. The cases are read from the toolchain and the module cache at run time, never copied. The go/printer testdata and the goimports tables have no golden that fits a command (the printer tests align with tabs and do not sort imports; goimports resolves missing imports from the module cache), so their reference is the pinned `gofmt` and `goimports` run on the same input with an empty module cache. A difference is accepted only when a line of this file names it as `golden/<peer>/<case>`; the five gci cases with at most one import are accepted today.

| | |
|---|---|
| Not compared | The gofumpt `diagnose` script: its golden embeds the build information of the gofumpt that ran it |
| Result | Zero differences on go1.27.3 and go1.27.4 toolchain data: gci 47, gofmt 80, gofumpt 64, goimports 52, golines 50 runs |

## gofmt-comment-before-brace

| | |
|---|---|
| Decision | A block comment written inside an empty result list (`func A()(` newline `/**/` newline `){}`, also on a method, a func literal and with several comments) stays on the line of the `)` in the output: `func A()/**/ {}`. gofmt 1.27.3 prints it on its own line before the `{`, `func A()` newline `/**/ {}`, a file that no parser accepts (`unexpected semicolon or newline before {`). A formatter whose output does not parse is a bug, not behaviour vxfmt copies |
| Where it shows | Only a comment between the parentheses of an empty result list; every other comment placement prints the bytes gofmt prints. Found by `FuzzPipeline` |
| Agreement | The vendored printer in `internal/goprinter` carries the same patch (`bracedCommentPrinter` in `internal/vendor`), so the plain formatter chain and the single pass agree; the condition is a comment before a `{` while the last token implies a semicolon, which source that parses never has |
| Tests | `TestCommentInEmptyResultListKeepsTheOutputParseable`; the fuzz seeds `f5cfa0836f990ba1` and `comment-in-empty-{results,method-results,literal-results}` under `testdata/fuzz/FuzzPipeline`, where every output must parse, with one exception below (drop this entry when gofmt prints a parseable file) |
| Parity-kept exception | A form feed or vertical tab inside a comment (`import (` newline `\t"" /*\f*/"0"` newline `)`) makes gofmt print a file that does not parse, and so does `golangci-lint fmt`. vxfmt prints the same bytes. `FuzzPipeline` accepts an unparseable output only when the input holds `\f` or `\v`, go/format's output for it does not parse, and vxfmt's bytes equal go/format's; seed `import-comment-formfeed-gofmt-unparseable`. With gofumpt in the chain the gofumpt binary prints its own bytes, not go/format's (it reorders imports around a comment differently), so `FuzzPipeline` there accepts an unparseable output for an input with `\f` or `\v` when it equals the plain chain's; vxfmt's bytes equal the gofumpt binary's on seeds `import-path-formfeed-after-comment` and `import-path-formfeed-sorted-after-comment` |
| Parity-kept class: unparseable reference output | Where the reference prints Go that does not parse, vxfmt prints the same bytes and `FuzzPipeline` requires exactly that, instead of requiring valid Go: gofmt (and gci, which prints through it) and the gofumpt binary print `package A` newline `var A func()(` newline `/**/A)` as `var A func()` newline `/**/ A`, which no parser accepts, and vxfmt prints those bytes (the chains that parse that output a second time, gofumpt `FixedPoint`, goimports and golines, report its parse error). Not fixed: copying the reference is the contract here; whether to print parseable Go instead is versatile-sh/vxc#871. Seed `comment-in-result-type-gofmt-unparseable` |
