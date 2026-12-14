# vxlint divergences

Every difference between `vxlint` and a peer that the conformance suites (`mise run conform`) accept. A scenario that shows one names its id after `diverge:`; the runner fails when the id is not listed here or when the scenario no longer differs.

## type-errors

Syntax-only mode (no `-typed`) never type-checks. A file that parses but does not type-check (an undefined name, a wrong argument count) is linted as usual. golangci-lint loads types for the linters that need them, `forbidigo` with `analyze-types` and `depguard`, and then reports only `typecheck` findings for the whole run, exit 1. With `-typed` vxlint reports the same errors as `typecheck` findings, same text and position (scenario `type-error-typed`). `gochecknoinits` needs no types, and on such a file golangci-lint and `vxlint` agree.

Comparison note: on a non-compiling package without `-typed`, vxlint reports its syntax findings and golangci-lint exits 1 with only `typecheck`; add `-typed` to compare.

## parse-error-finding

Status: proposed, pending a decision.

A file that does not parse is a `typecheck` finding in `vxlint`, on stdout with exit 1, and the run reports nothing else, as golangci-lint 2.15.0 does. vlint fails the load instead: the parse error on stderr and an exit other than its findings code. Scenario `syntax-error-vlint` pins both classes.

## rule-name-directive

Status: accepted: a vxc feature on top of behaviour that is otherwise identical.

Under a native config (`vxc.yml`, `.vxlint.yml`), a `//nolint` directive in `vxlint` accepts the golangci-lint linter names (`gochecknoinits`, `forbidigo`, `depguard`), so existing directives keep working, and also the vxlint rule ids (`no-init`, `forbid-call`, `deny-import`, `import-policy`); `//nolint:depguard` silences both `deny-import` and `import-policy`. When a `.golangci.yml` drives the run there is no divergence: a vxlint id is an unknown linter name, as in golangci-lint 2.15.0, so `//nolint:no-init` keeps the finding, nolintlint does not report it as unused, and the `Found unknown linters in //nolint directives` warning names it (`TestGolangciNolintNamesMatchThePeer`).

## long-patch-line

The new-code flags (`-new-from-rev`, `-new-from-patch` and the others) read a patch line of any length. golangci-lint's filter, golangci/revgrep v0.8.0, reads the patch with a 4,096-byte line buffer and skips the pieces of a longer line, so an added line of 4,096 bytes or more is not new for it and its findings are dropped. `vxlint` counts that line as new. `mise run parity-diff` skips such files and prints how many it skipped (8 file diffs in prometheus's last 300 non-merge commits).

## unreadable-file

In `matrix/unreadable-file`, the user can read `a.go` but cannot open `b.go`. By default `vxlint` skips `b.go` and exits 0. With an empty issue cache, golangci-lint 2.15.0 reports `a.go:1: : open b.go: permission denied` as a `typecheck` finding and exits 1.

`go list` reports the open error and leaves `b.go` out of the compiled and ignored files. golangci-lint hashes those files but omits the load error. A clean result cached for the same package with only `a.go` therefore makes it skip analysis and exit 0. Both unreadable-file scenarios give golangci-lint a fresh cache so the result is independent of run order.

## fail-unreadable

With `-fail-unreadable`, `vxlint` reports the open error and exits 2. Scenario `matrix/unreadable-file-strict` pins this option against the same `typecheck` finding and exit 1 described under [unreadable-file](#unreadable-file).

## patch-path-forms

`-new-from-patch` reads the paths of a patch the way `git apply` does: a path with no `a/` or `b/` prefix (a plain `diff -u` of two files) and a path followed by a tab and a timestamp (the header of GNU `diff -u`) both name the file. golangci-lint's filter, golangci/revgrep v0.8.0, does not match either form to a file, so its findings on the added lines are dropped and it exits 0. `vxlint` counts the added lines as new and reports them. Scenarios `new-code/no-prefix` and `new-code/tab-after-path`.

## folder-names

A folder whose name is not a valid import path element, such as `a b` or `café`, makes `go list` report a malformed import path, and golangci-lint ends with that error and reports nothing. `vxlint` reads the files of the folder and reports their findings. Scenarios `forbid-call/space-in-dir` and `forbid-call/unicode-package-dir`.

## physical-positions

Status: an explicit option, off by default. By default `vxlint` reports the position a `//line` directive names, as golangci-lint does. With `-physical-positions` it reports the position in the file it read, so an editor jumps to the code that is wrong; the finding and its text are the same. Scenario `forbid-call/line-directive-physical`; the default is pinned by `forbid-call/line-directive` and `deny-import/log-line-directive`.

## staticcheck-init-docs

Status: no difference in findings; recorded because vxlint builds staticcheck from a patched copy.

Builds from this repository use `tools/staticcheck`, staticcheck v0.8.2 with `tools/staticcheck-init-docs.patch`: each analyzer's documentation is built at startup with two shared string replacers instead of four new ones, and without the Markdown form. `analysis.Analyzer.Doc` stays byte-identical (`TestStaticcheckDocsAreTheCompiledDocs` in `lint/typed` compares it with `Doc.Compile().String()` for every SA check), so messages, positions and the SA findings are the same as upstream staticcheck's. The tree is its own module, `github.com/versatile-sh/vxc/tools/staticcheck`, tagged with the other modules, so a `go install` of a released module builds the same code as a build from this repository.

`tools/staticcheck-unused-encoder.patch` is the second change of that copy: `unused` keeps one `objectpath.Encoder` per package graph, so the sorted scope of a large package is built once instead of once per exported object (dominikh/go-tools#1839 measured 338 s down to 5.6 s on one 2,300-file package). Which objects are unused, and every message, are unchanged.

`tools/staticcheck-typeutil-single-term.patch`, `tools/staticcheck-ir-compact-graph.patch` and `tools/staticcheck-ir-lazy-imports.patch` make the IR builder cheaper: a type that is neither a type parameter nor an interface skips term-set normalization, an IR function is marked as a compactly numbered graph, and the members of a package loaded from export data are created on first use instead of all at once. The IR, the facts and every finding are unchanged; a cold `-typed staticcheck` run on prometheus executes about 4% fewer instructions and allocates about 10% less.

`tools/staticcheck-ir-skip-bodies.patch` adds `ir.SkipBodies`, a per-package hook. vxc sets it only for a package where no analyzer reports and every IR consumer is one of `fact_purity`, `nilness` (facts) and `SA5012`: the IR is built without debug information, which none of them reads, and a function whose signature admits none of their facts (no pointer-like result, no slice parameter, and no result or a parameter that is not basic) is built without its body. The facts of every package are byte-identical with and without the hook on cobra, etcd, prometheus and hugo.
## forbid-aliased-import

`forbid-call` resolves a selector's package through the file's imports, so `fmt2.Printf` after `import fmt2 "fmt"` is matched by the pattern `fmt\.Print.*`. golangci-lint's forbidigo, with `analyze-types` off (its default), matches the source text `fmt2.Printf` and does not report it; its own testdata says so (`forbidigo_example.go`). `vxlint` reports the call.

## printf-wrapper-wrapping-verb

golangci-lint 2.15.0 reports `does not support error-wrapping directive %w` on a call to a printf wrapper that forwards to both `fmt.Errorf` and `fmt.Sprintf`; the `printf` pass vxlint runs has x/tools' fix for it and accepts `%w` there (x/tools testdata `issue77638`). `vxlint` is the one that follows the pass's own testdata.


## generated-modes

A `.vxlint.yml` or `vxc.yml` without the `generated` key: vxlint's native rules treat a generated file as golangci-lint's `strict` mode does (go/ast's marker gets no finding), and the typed analyzers report every file. With `generated` (which `vxlint migrate` and `vxc migrate` write from the golangci-lint mode) the mode applies as it does for a `.golangci.yml` read directly; `lint/app` `TestAMigratedConfigKeepsTheGeneratedModeOfGolangciLint` checks that run against golangci-lint 2.15.0. A `.golangci.yml` read directly applies its `exclusions.generated` mode (`lax`, `strict` or `disable`) to the native rules and to the typed analyzers, as golangci-lint 2.15.0 does (its default when unset is `strict`); a linter vxlint delegates to golangci-lint follows the configured mode too. Scenarios `peers/exclusions/generated-lax-comment-lax`, `peers/exclusions/generated-marker-disable` and `vxlint/gen/generated-mode/*`; `lint/app` `TestGeneratedModesMatchGolangciLint` checks the read-through run.

## hosted-syntax-linters-need-types

Status: no difference for a repository whose code compiles. `revive` and `whitespace` read syntax only in golangci-lint 2.15.0, so they report on a package that does not type-check, for example one that imports a module that is not downloaded. The hosted versions run inside the typed engine, which needs the package to type-check, and report nothing on a package that does not. On golangci-lint's own `revive.go` testdata, which imports the missing `golang.org/x/xerrors`, golangci-lint reports 3 findings and vxlint none. The rules that need types (`unhandled-error`, `string-of-int`, `time-equal`, `unexported-return`, `atomic`, `context-keys-type`, `time-naming`, `epoch-naming`) run whenever the typed engine gives type info for the package, with no import heuristic, as golangci-lint 2.15.0 does; a package without type info skips them.

## misspell-fix

golangci-lint 2.15.0 attaches a text edit to every `misspell` finding, so `golangci-lint run --fix` rewrites `recieve` to `receive` in place. The `misspell` linter of `vxlint` (hosted and native) reports the same finding, text and position, without the edit; `vxlint` has no fix flag, so the typo is only reported, never rewritten.

## issues-fix

With `issues.fix: true`, golangci-lint 2.15.0 applies the suggested fixes and the formatters to the files, and drops from its output every finding it fixed. `vxlint` never rewrites a file: it says `issues.fix is not applied` on standard error and reports every finding, the ones golangci-lint would have fixed included, as golangci-lint does with `issues.fix: false`. The copy of the config it hands to a delegated golangci-lint drops `issues.fix` too, so no linter or formatter run for it rewrites a file either. To apply the fixes, run `golangci-lint run --fix` or `vxfmt -w` yourself.

## zxcvbn-lazy-init

Status: no difference in findings; recorded because vxlint builds the G101 rule of gosec from a patched copy of zxcvbn-go.

Builds from this repository vendor `github.com/ccojocar/zxcvbn-go` v1.0.4 (MIT) under `lint/host/internal/upstream/ccojocar/zxcvbn-go` with `tools/zxcvbn-lazy-init.patch`: the frequency lists, the keyboard graphs and the keypad figures of the entropy calculator are built on first use instead of at init, and the matchers load once through `sync.OnceFunc`. `PasswordStrength` returns the same entropy, score, crack time and matches, except for the order of equal-scoring matches, which the upstream copy already varies between runs because it ranges over Go maps. Covered by `TestPasswordStrengthEntropyUnchangedOnConcurrentFirstUse` and by `TestStartupInitWorkStaysInBudget`.
## syntax-error-load-failure

A file that does not parse ends the whole run, as golangci-lint 2.15.0 does: vxlint prints the parse error as a `typecheck` finding, runs no rule anywhere and exits 1, the same lines and exit status golangci-lint gives. vlint treats the same file as a load failure: it prints the error on stderr and exits with an error, so its observation is the error class where vxlint's is findings. vxlint follows golangci-lint here, the peer whose behaviour its output and exit codes track; vlint is the one that differs. Conformance scenario: `syntax-error-vlint`.

## fileheader-22-value-cycle

Status: documented in the goheader golden test (`lint/app/fileheader_golden_test.go`), tracked separately and a separate change.

Two `values` that refer to each other are a configuration error naming the cycle: vxlint exits 3 with `values refer to themselves: A -> B -> A`. golangci-lint 2.15.0 overflows the stack while expanding them and the Go runtime exits 2. The spec case `22-value-cycle` pins the exit of each side.

## importpolicy-67-cfg-v1-config

Status: documented in the depguard golden test (`lint/app/importpolicy_golden_test.go`), tracked separately.

golangci-lint 2.15.0 rejects a version 1 configuration (`linters-settings.depguard`) with exit 3. vxlint reads it, so the findings print and the exit is 1.

## importpolicy-97-host-loader-error

Status: documented in the depguard golden test (`lint/app/importpolicy_golden_test.go`), tracked separately.

An import the loader rejects (an internal package of the standard library) is not noticed by vxlint. golangci-lint prints a `typecheck` issue for the package instead, and the depguard findings of the other files are not reported by it.

## html-output-format

Status: not rendered in v1. `output.formats.html` (and `-format html`) is not produced: golangci-lint's html template is GPL-3.0 and is not copied. A config that enables it still runs, and the migrate notes list it as unsupported. The other seven formats (text, json, tab, checkstyle, code-climate, junit-xml, sarif, teamcity) are rendered byte-identical to golangci-lint 2.15.0 (scenarios `output-format-*`).

## hosted-linter-severity

Status: open for the hosted `gosec` and `revive`; the severity rules of a golangci-lint config are applied as golangci-lint 2.15.0 applies them (`TestReadThroughSeverityMatchesGolangciLint`).

golangci-lint keeps the severity `gosec` and `revive` give each issue (`medium`, `warning`) when no severity rule or `severity.default` sets one, or when the rule or default is `@linter`. vxlint keeps it for the linters it delegates to golangci-lint, but the hosted `gosec` and `revive` give none, so their findings carry an empty severity there (`"Severity": ""` in json, the printer's default in checkstyle, sarif, code-climate and teamcity).

## gosec-lazy-secret-patterns

Status: no difference in findings; recorded because vxlint builds the G101 rule of gosec from a patched copy of gosec.

Builds from this repository apply `tools/gosec-lazy-secret-patterns.patch` to the vendored `github.com/securego/gosec/v2` v2.29.0 under `lint/host/internal/upstream/securego/gosec`: the 34 secret patterns of `rules/hardcoded_credentials.go` are compiled on the first G101 check (`sync.OnceValue`) instead of at init. The patterns, their names and their order are the upstream ones, so the same string matches the same pattern first. Covered by the G101 cases of the gosec tests and by `TestStartupInitWorkStaysInBudget`.

## native-port-warning-format

Status: no difference in findings; the warning line differs in format.

The `makezero` and `spancheck` ports warn about an unusable option or an unresolved object on stderr through a package writer (`warnings`, `os.Stderr` by default, as in `exhaustive`) instead of slog's default logger. The text is unchanged and each line now starts with the linter name: `makezero: <text>` and `spancheck: <text>`, with no date and no `WARN` level. The `spancheck` regex-flag warning prints its former slog attributes as `regex=<value> err=<value>` at the end of the line.

## typecheck-package-race

Status: accepted on 2026-11-28. A nondeterminism of the baseline: golangci-lint 2.15.0 gives different outputs for the same input, and vxlint gives one of them, always.

When several packages fail to load, golangci-lint 2.15.0 reports only the packages whose analysis fails before the first failure cancels the run. In `pkg/goanalysis/runner.go` (`runner.analyze`), every initial package starts in its own goroutine over the `loadingPackages` map, under a semaphore of `GOMAXPROCS` slots. `loadingPackage.analyzeRecursive` in `pkg/goanalysis/runner_loadingpackage.go` waits for all imports, again in a goroutine per entry of the `imports` map. `loadingPackage.analyze` then runs the package's actions. An ill-typed package's action returns `analysis skipped: IllTypedError` (`runner_checker.go`), the `errgroup` returns it, and `analyze` calls the run-wide `cancel()`. Every package not analyzed yet returns at `<-ctx.Done()` without an error, before it takes a slot or before its actions run, so its type errors are never reported. Which packages finish first depends on goroutine scheduling and on Go's random map iteration order, so it changes from run to run. With `-j 1` or `GOMAXPROCS=1`, one slot means exactly one failing package is reported: the first to take the slot, random among tied packages (imp4) and the shallow one when it is ready long before the others (t4). The code is unchanged on golangci-lint's `main` as of 2026-11-28, and no upstream issue reports it.

Measured over 30 runs each (`golangci-lint run --allow-parallel-runners ./...`, a fresh `GOLANGCI_LINT_CACHE` per run, govet only, 32 CPUs; fixtures of a separate change):

| Fixture | Default | 8 runs at once (`xargs -P 8`) | `-j 1` or `GOMAXPROCS=1` |
| --- | --- | --- | --- |
| t4 (`p1` imports only leaves, `p2` a chain of four) | `p1` 28, `p1`+`p2` 2 (a second series: `p1` 27, `p2` 2, both 1) | `p1` 29, `p2` 1 | `p1` 30 |
| imp4 (`a`, `c`, `e` tied) | all four lines 23, then four other sets (7) | all four 13, then four other sets (17) | `a` 19, `c` 11 (`-j 1`: `c` 18, `a` 12) |

`vxlint` reports a fixed answer: the failing packages with the lowest import height in the go/packages import graph (the longest chain of imports down to a package with none, standard library included, cycle edges dropped as go/packages drops them), and every failing package tied at that height. That is the set golangci-lint reports when the packages of one height finish together, its most frequent output on the a separate change fixtures with the default concurrency. A golangci-lint run that lost a tie, ran with one slot, or let a deeper package finish first, reports a subset or a different package. Pinned by the tests of `lint/app/illtyped_run_test.go`. Only that height is reported, so `go list -export` compiles the packages at or below the height of a failure the run already knows (a type error or a cgo failure of the typed engine, a load error of the plain listing) and no package above it; it compiles every package when the run knows none, when the listing has an import cycle or a load error without a position, when a load error reads differently in the narrower listing, or when no package fails at or below that height (`lint/app/narrowexport_test.go`).

Once a root fails to type-check, the typed engine stops running analyzers (`Options.SkipOnIllTyped`), because that finding replaces every other finding of the run; it still type-checks the remaining packages, which the selection above needs, and writes none of the skipped analysis to the cache. If the peer `go list` does not confirm the failure, `lint/app` runs the whole command again with the full analysis. An analyzer crash in a healthy package of such a run no longer reaches the exit status.

On a large repository the order follows golangci-lint's work, not the import height, and it can be the same in every run. golangci-lint analyzes a package that has tests through its test variant, which type-checks the test files too, and loads the package itself only as a dependency of its importers; that dependency never cancels the run. So when the failing package has large test files, an importer that reaches it through the plain package fails first and is the one reported, although it sits higher in the import graph. Measured on the acceptance run of 2026-11-28 (golangci-lint 2.15.0, at least 5 runs each): yetone/magpie reports `main` 7 runs out of 7, where vxlint reports `internal/gui`; binwiederhier/ntfy `test` 7 out of 7 (vxlint: `server`); goharbor/harbor `testing/server/v2.0/handler` 7 out of 7 (vxlint: it and `server/v2.0/handler`); milvus-io/milvus `internal/storage/localmigrate` 5 out of 5, which the height rule matches. Packages that finish together are reported at random: fatedier/frp (`web/frpc` 4, `web/frps` 2, both 1 of 7), MHSanaei/3x-ui (`internal/web` 5, with `main` 2 of 7), netbirdio/netbird (`client/ui` 4, `client/ui/services` 3 of 7), netdata/netdata (`odbcwrapper` 3, `odbcbridge` 2 of 5), cockroachdb/cockroach (`cloudpb` 3, `optional` 2 of 5), photoprism/photoprism (`internal/thumb` on `govips/v2/vips`, `internal/ai/tensorflow` on `graft/tensorflow`; same sha in all runs): golangci-lint printed govips in 2 runs (the sweeps of 2026-11-28 and 2026-11-29) and the graft/tensorflow set in 4 local runs on main, 4 of 4, where vxlint printed that set in 3 runs of 3 on main; the cgo text names another source file from run to run, see `typecheck-cgo-output`. Measured on the acceptance run of 2026-12-01 (6 runs of golangci-lint, a fresh cache each, with the runner's missing `gl` pkg-config library reproduced): ehang-io/nps fails in `gui/npc` (fyne needs `gl`) and in `cmd/npc` (the cgo `sdk.go` and `npc.go` both declare `main`); golangci-lint reported `gui/npc` 3 times, `cmd/npc` once and both twice, vxlint `cmd/npc` in 3 runs of 3, and golangci-lint run on `./cmd/npc/` alone prints vxlint's finding byte for byte. podman-container-tools/podman fails in `libpod/driver` and `libpod/layers` on `go.podman.io/storage` (no `btrfs/version.h`), tied at one height: vxlint reports both, golangci-lint printed `libpod/layers` in the run before and `libpod/driver` in that of 2026-12-01. vxlint keeps the lowest-height rule: an estimate of golangci-lint's work matched the stable cases but needed fitted constants and moved milvus and cockroach away from golangci-lint, so it was rejected. `accept/known-differences.jsonl` lists each of these repositories, limited to `typecheck` and the messages of the packages involved.

## typecheck-cgo-output

Status: a nondeterminism of the go toolchain, not of vxlint; seen by the acceptance harness on photoprism/photoprism and sipeed/picoclaw.

When a dependency's cgo fails (a missing C header), the `typecheck` message nests the compiler output of `go list -export`, and that output names a different source file of the package from run to run, sometimes with the error of more than one file: `go list -export` on `github.com/wamuir/graft/tensorflow` printed `version.go` 4 times and `status.go` 2 times in 6 runs. golangci-lint and vxlint each run `go list`, so the nested text differs while the finding, its position and the rest of the message are the same. `accept/known-differences.jsonl` lists these messages for the two repositories, limited to the `message` class.

## golangci-release-export-data

Status: reference-binary toolchain skew, not a vxlint divergence.

The upstream release binary of golangci-lint 2.15.0 is built with go1.27.0. Its importer reads export data up to version 4, and go1.27.3, the toolchain of the acceptance run, writes version 5 ([go.dev/issue/81188](https://go.dev/issue/81188)). revive's type check fails on every package, revive recovers from it, and every type-aware revive rule (`unhandled-error`, `epoch-naming`, `time-naming`, `time-equal`, `unexported-return`, `var-declaration` among them) reports nothing, with no error and exit 0. On k3s-io/k3s the release binary reports no `unhandled-error` finding; golangci-lint 2.15.0 built with go1.27.3 reports 148, exactly the findings vxlint reports. The acceptance harness (`accept/`) therefore builds golangci-lint 2.15.0 from its module with the toolchain of the run (`go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0`, the module sum checked) and records, for every tool, the Go version that built it. golangci-lint's own cache keys its results on its version, not on the Go that built it, so a cache filled by the release binary hands its empty revive results to the rebuilt one: on k3s the rebuilt binary on such a cache reported 140, on a fresh cache 148. The harness keeps a golangci-lint cache per binary for that reason.

## golangci-release-stdlib-version

Status: reference-binary toolchain skew, not a vxlint divergence.

golangci-lint 2.15.0 types the standard library, and a package outside any module, at `runtime.Version()` of its own binary (`goutil.CleanRuntimeVersion` in `pkg/goanalysis/runner_loadingpackage.go`), not at the version of the toolchain it runs. vxlint uses the version of the active toolchain, `go env GOVERSION` of the module with `GOTOOLCHAIN` honoured, which is what golangci-lint reports when it is built with that toolchain, as the acceptance harness builds it ([`golangci-release-export-data`](#golangci-release-export-data)). A golangci-lint built with an older Go, such as the upstream release binary built with go1.27.0, gives older-stdlib results under a newer toolchain: govet `inline` names `declared using go1.27.0` where vxlint names the toolchain's go1.27.3, and staticcheck SA1019 decides on the deprecations of the older release. When the toolchain is newer than the go/types of the vxlint binary, vxlint uses the Go that built it instead.

## acceptance-small-causes

Status: open bugs, each in one or two repositories, listed so that the acceptance run keeps showing what is left.

The acceptance harness (`accept/`) found findings that vxlint reports and golangci-lint 2.15.0 does not (revive `epoch-naming` and `time-equal`; staticcheck `ST1016`; modernize `newexpr` and `reflecttypefor`), and findings it misses (staticcheck `ST1023`, `misspell` on the migrate path). Each one is a single-cause entry of `accept/known-differences.jsonl` limited to its repository, linter and message, with an issue that tracks the fix: a separate change, a separate change, a separate change and a separate change to a separate change. Remove an entry when its issue closes. A cause that reaches three repositories does not belong here. Revive `time-naming`, `unexported-return` and `var-declaration`, `epoch-naming` on k3s-io/k3s, and nolintlint on unused `//nolint:revive` were not vxlint differences: they came from the release binary of [`golangci-release-export-data`](#golangci-release-export-data) and went away with the rebuilt reference.

## revive-rule-order

Status: a nondeterminism of the baseline, not of vxlint; seen by the acceptance harness on Tencent/WeKnora.

When two revive rules report on one line, golangci-lint's `uniq-by-line` keeps the first issue revive emits, and that order changes from run to run. revive v1.17.1 builds its rule list in `config.GetLintingRules` by ranging over `config.Rules`, a Go map, so the rule order is random in each process. `lint.File.lint` applies the rules in that order and sends their failures in turn, golangci-lint's revive wrapper turns them into issues in that order, and no processor sorts them before `uniq_by_line`. On WeKnora, 27 lines hold both `exported` (column 1) and `unused-parameter`. Four runs of golangci-lint on `./internal/im/dingtalk/` with fresh caches kept `exported` twice and `unused-parameter` twice. vxlint always keeps `exported`, one of the two outputs. The run of the same day on vxc 497e946e shows a third rule: `receiver-naming` (column 1) and `unused-parameter` on Tencent/WeKnora `internal/types/mcp.go:238`, where golangci-lint kept `unused-parameter` and vxlint `receiver-naming`; eleven of fourteen fresh-cache runs of golangci-lint 2.15.0 on a method with both kept `receiver-naming`, three kept `unused-parameter`. There is no fixed order for vxlint to follow. The acceptance run of 2026-12-01 shows it on the same sha (c3786353): golangci-lint kept `unused-parameter` on 28 lines in run 46683695705 (28 `missing-finding` against 28 `extra-finding`, on both vxc paths) and `exported` on all of them in run 46648212785, where both paths were identical. `accept/known-differences.jsonl` lists Tencent/WeKnora as known under the class `rule`, which pairs only a golangci-lint finding and a vxlint finding of revive on the same file and line as `exported` on one side and `unused-parameter` on the other, or `receiver-naming` against either; a line that only one side reports, or a pair of another linter, stays `different`. Acceptance run 47475409247 (vxaccept-3e5a24ca) shows a fourth rule: on an exported ALL_CAPS const (`internal/application/service/agent_service.go:37`, `internal/types/chat_manage.go:397`) golangci-lint kept `var-naming` and vxlint `exported`, at the same column, so the harness pairs them as class `message`; a second line lists Tencent/WeKnora as known under `message` for exactly the golangci-lint text `var-naming: don't use ALL_CAPS in Go names; use CamelCase`, and any other message difference stays `different`.

## staticcheck-same-line-ties

Status: golangci-lint's own non-determinism; no code change. Two `SA4005` findings on one line (`i.start, i.stop = start, stop` in a value receiver) print as `start` or `stop` by run: golangci-lint 2.15.0 printed `start` in 9 of 10 runs and `stop` in 1 of 10 on the same fixture, and vxc does the same split, because both range over a map of written fields (`sa4005`) and `uniq-by-line` keeps the first finding of a line. Seaweedfs's `weed/filer/interval_list_test.go:303` shows the pair, one tool printing each. Compare the sets of lines, not the one kept per line.


## tagliatelle-wsl-v5-same-line-ties

Status: golangci-lint's own non-determinism; no code change. When two findings of one linter share a line, `uniq-by-line` keeps the first one, and that order changes from run to run in golangci-lint 2.15.0. tagliatelle v0.8.0 ranges over its rules map, so a field tagged `json:"a_b" yaml:"a_b"` reports `json(camel)` or `yaml(camel)` by run; wsl v5.9.0 collects its issues in a `map[token.Pos]issue`, so two findings on one line print in either order. On k6 `api/v1/status.go:24:15`, golangci-lint kept `yaml(camel)` once and `json(camel)` nine times in twelve runs. vxlint reports tagliatelle's extended rules first and then the simple ones, each in key order, and keeps one of the possible outputs every time. vxlint's wsl_v5 port (`lint/typed/native/wslv5`, a separate change) reports a file's issues in position order, so it always keeps the finding with the lowest column; on the upstream test data of wsl with `default: all`, three golangci-lint runs gave three outputs with the same set of lines, and vxlint matched each line's kept finding to one of them. With `uniq-by-line: false` the output is byte-identical. Compare the set of lines, not the finding kept per line.

## zerologlint-same-text-cap

Status: golangci-lint's own non-determinism; no code change.

Every zerologlint finding has the same text, `must be dispatched by Msg or Send method`, so the default `issues.max-same-issues: 3` keeps three of them. github.com/ykadowak/zerologlint v0.1.5 reports a package's undispatched events by ranging over a Go map, and golangci-lint 2.15.0 applies `max-same-issues` before it sorts, so when one package holds more than three, which three survive changes from run to run: on a package with six events at lines 6 to 11, ten golangci-lint runs with fresh caches kept lines 6, 7, 8 six times, 6, 7, 11 twice and 8, 9, 10 twice. The vxc port reports a package's events sorted by position, so vxlint keeps 6, 7, 8 in every run, golangci-lint's most frequent answer. With `max-same-issues: 0` both report every event and agree byte for byte (`lint/app/testdata/identity/zerologlint.txtar`). Compare the uncapped sets.

## analyzer-failure-format

Status: no difference in findings or exit code; the stderr text of a failed analyzer differs.

When a native analyzer fails on a package (it returns an error or panics), `vxlint` and golangci-lint 2.15.0 both print no findings and exit 3. `vxlint` writes `<package>: <analyzer>: <error>` and `1 analyzers failed`; golangci-lint writes its runner log lines (`level=warning msg="[runner] Can't run linter goanalysis_metalinter: ..."` and `level=error msg="Running error: ..."`, with a `[runner] Panic:` line for a panic). The error text itself is the same. Seen with `musttag` when a `functions` entry has an `arg-pos` at or past the arguments of a call (`Func.ArgPos cannot be N: <func> accepts only M argument(s)`) or a negative one (`runtime error: index out of range [-1]`): cases 13, 14, 25, 26 and 32 of `lint/typed/native/musttag/testdata/spec`.

## golangci-version-twins

Status: random in golangci-lint; pinned.

viper 1.12 folds the keys of a golangci-lint config to lower case in map-iteration order. With one lowercase `version` and one other spelling (`Version`, `VERSION`), the other spelling always wins, and vxlint and vxfmt read the version the same way. With two spellings and no lowercase one that disagree (`Version: "1"` and `VERSION: "2"`), golangci-lint 2.15.0 takes either value from run to run. It decodes the whole file as version 2 before it checks the version, so a value it refuses stops it every time, and vxlint and vxfmt refuse it with the same message. When every value decodes, golangci-lint loads the file as version 2 in most runs and refuses `unsupported version of the configuration: "1"` in the others; vxlint and vxfmt read it as version 2 every time. Guard: `lint/cmd/vxlint/testdata/loaderrors-pinned.json`.

## golangci-empty-literal-collision

Status: deterministic on both sides, an exotic case; pinned.

When a literal empty mapping collides with a nested leaf, such as `linters.settings.dupl.threshold: 5` next to `dupl.threshold: {}` under `settings`, viper 1.12 takes the key path from the nested leaf and its value from the longest literal prefix, the empty mapping, so golangci-lint 2.15.0 refuses the config every time (`expected type 'int', got unconvertible type 'map[string]interface {}', value: 'map[]'`, exit 3). vxlint drops the empty mapping and loads `threshold: 5`. The same holds through a YAML merge key and through a TOML quoted dotted key next to a table. Guard: `lint/cmd/vxlint/testdata/loaderrors-pinned.json`.

## golangci-mixed-key-mapping

Status: deterministic on both sides, an exotic case already on the main branch before a separate change; pinned.

viper 1.12 casts a YAML mapping with a key that is not a string, such as `settings: {17: ignored, dupl.threshold: 5}`, to a mapping of string keys, so golangci-lint 2.15.0 loads it and names the setting when its value is wrong. vxlint refuses it with `settings must be a mapping`, exit 3. Guard: `lint/cmd/vxlint/testdata/loaderrors-pinned.json`.

## golangci-case-twins-without-lowercase

Status: random in golangci-lint; pinned.

Two spellings of one settings key in other cases and no lowercase one, such as `Dupl: {threshold: 5}` and `DUPL: {threshold: nope}`, are folded by viper 1.12 in random order: golangci-lint 2.15.0 refused `nope` in 36 of 40 runs and loaded `threshold: 5` in 4. vxlint keeps the spelling last in byte order, `Dupl`, every time. With a lowercase twin, the other spelling wins on both sides. Guard: `lint/cmd/vxlint/testdata/loaderrors-pinned.json`.

## golangci-scalar-and-dotted-key

Status: random in golangci-lint; pinned.

A scalar and a dotted key under it, such as `dupl: 5` and `dupl.threshold: 9` under `linters.settings`, are merged by viper 1.12 in random order: golangci-lint 2.15.0 loaded the nested value in 19 of 30 runs and refused the scalar (`'linters.settings.dupl' expected a map, got 'int'`) in 11. vxlint lets the longer key win every time, the common outcome. Guard: `lint/cmd/vxlint/testdata/loaderrors-pinned.json`.

## golangci-toml-dotted-key-table

Status: deterministic on both sides, an exotic case; pinned.

golangci-lint 2.15.0 parses TOML with pelletier/go-toml v2, which refuses a table header over a table that a dotted key already created (`dupl.threshold = 80` under `[linters.settings]`, then `[linters.settings.dupl]`): `toml: table dupl already exists as defined by a dotted key`, exit 3. vxlint and vxfmt parse TOML with BurntSushi/toml, which merges the two, and load the file. A header for another table, such as `[linters.settings.lll]`, loads on both sides. Guard: `lint/cmd/vxlint/testdata/loaderrors-pinned.json`.

## golangci-v1-schema

Status: deterministic on both sides; pinned.

`golangci-lint migrate` 2.15.0 checks a version 1 config against golangci-lint's v1 JSON Schema after decoding it. The schema refuses any root key it does not list, and its names are case-sensitive, so `LINTERS-SETTINGS`, alone or next to `linters-settings`, stops it with `jsonschema: "" does not validate with "/additionalProperties": additional properties 'LINTERS-SETTINGS' not allowed` and `the configuration contains invalid elements`, exit 3. vxlint does not run that schema: it folds the spelling as viper does and loads the file. The same holds for `version: null` (or an empty `version:`): the schema refuses the `version` key and any v2 key next to it, `golangci-lint migrate --skip-validation` reads the file as version 1, and so does vxlint; golangci-lint run, on the file as it is, refuses `unsupported version of the configuration: ""`. Guard: `lint/cmd/vxlint/testdata/loaderrors-pinned.json`.

## golangci-toml-time-precision

Status: deterministic on both sides, an exotic case; pinned.

golangci-lint 2.15.0 prints a TOML local date-time in a decoding message with its fraction as each literal spells it: `dupl.threshold = 2020-01-01T03:00:00.050` and `lll.line-length = 2020-01-02T03:00:00.05` print `.050` and `.05`. vxlint and vxfmt keep one precision per clock value, read from the raw text, so both print `.050`; a comment that spells the clock, or a `.0` literal, also changes it. The refusal, the exit code and the order of the messages are the same. Guard: `lint/cmd/vxlint/testdata/loaderrors-pinned.json`.

## golangci-v1-dotted-root-key

Status: deterministic on both sides, an exotic case; pinned.

A version 1 config with a literal dotted root key, such as `run.tests: nope`, is refused by `golangci-lint migrate` 2.15.0 through its v1 JSON Schema; `golangci-lint migrate --skip-validation` accepts it and the migrated file runs clean. vxlint, vxfmt and `vxc migrate` decode the dotted key as viper does for version 2 and refuse it with the boolean decode error, exit 3. The guard pins the `--skip-validation` path. Guard: `lint/cmd/vxlint/testdata/loaderrors-pinned.json`.

## golangci-cli-paths

A path argument is always walked recursively: `vxlint ./pkg` lints `pkg` and its sub-folders, where `golangci-lint run ./pkg` lints only the package in `pkg` and `./pkg/...` the whole tree. Several path arguments are linted in one run: one that holds the others stands for all (`./... ./cmd/...` is `.`), and paths that are not one tree, such as `./cmd/... ./pkg/...`, load their common folder once and report only the findings under the named folders. Pinned by `lint/app/golangcicli_test.go` `TestSeveralTreesAreLintedInOneRun`.

## cli-usage-errors

Status: by design; vxlint's command line is its own.

An unknown flag and a path that does not exist exit 2 in vxlint, the status of every usage error of its `flag`-based command line, with the flag package's message or `stat <path>: no such file or directory` on stderr. golangci-lint 2.15.0 exits 3 on an unknown flag (cobra's `Error: unknown flag`), and on a path that does not exist it logs `typechecking error: ...`, prints `0 issues.` and exits 7. The flags of the two tools differ in name and syntax, so a command line written for one is not valid for the other; both statuses fail a CI step. Guard: `lint/app` `TestExitStatusMatchesGolangciLint`.

## native-rules-load-errors

Status: open; not a regression.

A run that loads no package, because its analyzers all read syntax only (`gochecknoinits` alone in a `.golangci.yml`) or because it runs vxlint's own rules under a `.vxlint.yml` or `vxc.yml`, does not see a load error that `go list` reports: two package names in one directory or a `C source files not allowed` package exit 0, and a malformed `//go:build` line next to a valid file exits 2. golangci-lint 2.15.0 reports each as a `typecheck` finding and exits 1. A run with a typed analyzer matches golangci-lint (`lint/app` `TestExitStatusMatchesGolangciLint`).

## line-range-sources

Status: matched for every linter golangci-lint 2.15.0 gives a line range; two edge cases left.

golangci-lint shows the source lines of an issue's `LineRange` (every line, and no caret when there is more than one) and sets that range only for `dupl`, `gosec` (an issue on a node of several lines) and `revive` (every failure, to its end line; `exported` ends on its start line; a failure with no end line, such as `file-length-limit`, shows no source line). Every other linter, native ports and analyzers alike, shows its one line and a caret, as vxlint does. vxlint carries the same range for the hosted `dupl`, `gosec` and `revive` and for the issues a delegated golangci-lint reports, and prints it in text, json (`LineRange`, `SourceLines`) and junit-xml (`Details`) byte for byte. Guard: `lint/app` `TestMultiLineFindingsMatchGolangciLint`, recorded from golangci-lint 2.15.0. Left: a delegated issue whose `LineRange.From` is 0 prints its own line, as golangci-lint does, but the json report omits that `LineRange`; and a finding at line 0 prints `file:col` in the text header where golangci-lint prints `file:0:col`. Neither linter covered here reports either.
