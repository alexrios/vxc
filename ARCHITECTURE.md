# Architecture

vxc is a suite of Go tools. What this document describes for a reader today is `vxlint` (linter) and `vxfmt` (formatter). `vxlint` runs each rule with only the information that rule needs. A rule that reads syntax runs on one parsed file at a time and never waits for package loading or type checking. Measured effect: [docs/benchmarks/results.md](docs/benchmarks/results.md).

## Tiers

Every rule belongs to one tier. The engine runs a tier only when an enabled rule needs it.

| Tier | Input | Parallel unit | In this release |
|---|---|---|---|
| **S** (syntax) | One parsed file, no types | File | Yes: `port.SyntaxRule`, `service.Lint` |
| **T** (typed) | One package type-checked against the export data of its direct dependencies | Package | Yes: `lint/typed`, the go vet passes and the staticcheck checks of golangci-lint, the other typed linters it runs, and two analyzers from go-lint, with `-typed` or `typed:` in the config |

## A Tier S run

```
source.Files(root)        the go list ./... file set, in lexical order
      │                   skips nested modules, testdata, vendor, "." and "_" names
      ▼
service.Lint              W workers, each with its own token.FileSet
      │   per file:       cache.Probe (stat, index) ─► a hit replays the file's findings and stops here
      │                   Build.Load (go env tags, cgo, GOOS, GOARCH) ─► go/parser, or the shallow parse
      │                   ─► every SyntaxRule.Check ─► findings with resolved positions
      ▼
port.SortFindings         file, line, column, rule, emission order, message
```

- **One parse per file**, shared by every rule. A rule gets `port.File` (the tree, the source bytes, whether it is a test file, its path, its package import path, its module-relative directory and the module path) and a `port.Report` callback.
- **Two speeds.** When every rule is a `port.BodyRule`, `lint/golang/shallow` parses the file with vxc_parser (`parser/`), which builds the declarations, imports and comments and leaves every function body, function literals included, as its matched braces; the converter hands the rules the go/ast tree with the file's real offsets, lines and columns, and empty bodies. A file goes to `go/parser`'s full parse when a rule needs a body for it: `clock-seam`, `env-root` and `forbid-call` only for a body that names one of their qualified functions, `adr-ref` only for a body with "adr" in a string literal. It also goes there when vxc_parser rejects the file (a lexical error, unbalanced brackets, a syntax error outside the bodies), for a rule that does not declare its needs, or, when a `Filter` is set, for a file its `FilterBodies` names (the `//nolint` reader needs the bodies of files that mention `nolint`). Findings are identical to the full parse (`TestShallowTreeMatchesFullTree`, and the five corpora under the `parity` tag). Every body no rule reads is still checked once, by `syntax.Parser.Recognize`: go/parser's grammar run over the scanner's tokens with no nodes and no allocation, which answers yes only when go/parser would report no error; a body it does not prove valid goes to `go/parser`, so a syntax error inside it is reported with `go/parser`'s first error; `-full-parse` (or `full-parse: true`) is kept for compatibility: it parses every body into vxc_parser's node store instead of only checking it, so the file is still parsed once (`TestParseAllBodiesFindsWhatGoParserFinds` holds it to `go/parser`'s findings).
- **Findings carry resolved `token.Position` values**, so they outlive the worker's file set. Each file's findings are appended under one lock, once.
- **Build constraints** are decided by `source.Build` from the file name and the leading `//go:build` lines, under the tags, cgo setting, GOOS and GOARCH that `go env` reports. A parity test compares the resulting file set with `go list -json ./...`.
- **Overlap.** The CLI starts the typed run before the syntax tier lints and joins it afterwards (oxlint does the same with tsgolint), so wall time is about the longer of the two instead of their sum. Peak memory is about both added together. Output, `//nolint` filtering and the order of messages are unchanged.
- **Errors are data.** A file that cannot be read is listed in `Result.Errors`, printed, and makes the command exit 2. A file that does not parse or type-checks is a `typecheck` finding instead: the run prints those findings and exits 1, as golangci-lint does.
- **Policy runs after the rules.** With a `Filter`, the engine hands each file's findings to `app`'s filter, which drops those of an `off` rule, sets the severity of the rest from the config and the file, applies `//nolint` and appends unused-directive findings. A rule never learns about levels or directives.
- **Results are cached per file.** With `Options.Cache`, `kit/cache` (`Files`) keys each file's filtered findings by the XXH3-128 hash of its bytes, its path, a salt for the run (schema, the hash of the `vxlint` executable, build context, `-full-parse`, the running rules, module, config folder, settings, working directory) and the file's effective configuration from `app` (the level of each running rule and of `nolint-unused`, the options after the overrides that match it). An index per root and salt maps device, inode, size, modification time and change time to the content hash, so an unchanged file is not read; it is trusted only when the file had not changed in the two seconds before the index was written, when the stat taken from the open file before and after its bytes were read agree, and never on file systems whose change time follows the modification time (FUSE, SquashFS, EROFS, ISO 9660); a stat mismatch rehashes the bytes. Values live inline in the index and nowhere else: a per-file entry in a shared store cost more to write than to lint the file again, so a file that changed, or a config seen before, is linted again. Package-scoped findings are cached with the file that reported them and `OncePerPackage` runs on the merged set, so a sibling added or removed changes the result as without the cache. Every file is written by rename, a corrupt file is a miss, and an unwritable cache folder runs without the cache. Proven byte-identical on the five corpora (`TestCachedRunsOnTheCorporaMatchTheUncachedRun`, `parity` tag); details in [docs/configuration.md](docs/configuration.md#result-cache). The `typecheck` pass of `lint/app` keeps its own index in the same store, under the schema `vxlint-parse-1` and the executable's hash: for each Go file, its syntax errors and whether it needs the compiler (a function without a body or a gc-only directive), so a rerun parses no unchanged file and an edit parses only the edited one; `Run.Retain` keeps the records of files a narrower run did not read. This index does not hold findings, so it stays on when `linters.exclusions.warn-unused` turns the result cache off; only `-no-cache` turns it off.
- **Output is deterministic.** Findings are sorted, so the same input gives the same output on any worker count.

## A Tier T run

```
Loader.Load(dir, ./...)    go env + go list -e -deps -test, or the cached listing (CachedList)
      │                    test variants are their own nodes; p is analysed through p [p.test] when that exists
      ▼
graph                      one node per package; mode per node:
      │                      full   root package: the enabled analyzers that can report there, plus the fact analyzers
      │                      facts  dependency, when an enabled analyzer needs facts (printf, ctrlflow): bodies checked
      │                      sig    dependency otherwise: IgnoreFuncBodies, export data only
      ▼
schedule                   W workers take ready nodes, longest path to the end of the graph first
      │   per node:        key = H(env, analyzer set, mode, files, the out hash of each direct dependency)
      │                    hit  ─► out hash, findings; export data and facts read only when a dependent needs them
      │                    miss ─► parse, go/types with an importer that reads the dependencies' export data,
      │                            analyzers, shallow export data, facts (objectpath + gob), out hash, store
      ▼
findings of the full nodes, deduplicated across test variants, then the config levels and //nolint
```

- **One unit per package.** A node is keyed, checked and stored on its own: its dependencies reach it only as export data, as `go vet` units do. The export data is shallow, the format gopls uses (`lint/typed/internal/gcshallow`, generated from x/tools by `tools/vendor-gcshallow.sh`): a package writes its own declarations and names those of other packages, so an entry does not grow with what the package imports, and a check reads the entries of its whole dependency closure, each decoded once. This is what lets one node come from the cache and its neighbour be re-checked in the same run, and what a daemon and a remote cache reuse.
- **One decode per package per run.** The run keeps one `*types.Package` per node (by ID, so a test variant never gets the plain package's types) and one `FileSet`, as gopls' import cache does. A dependency is decoded once (a per-node `sync.Once`, so independent decodes run in parallel), the first time a check imports it, after its own dependencies, so a deep read only fills that package and never writes into one another check may be reading; its export bytes are dropped afterwards. `-typed-off shared-imports` decodes into a fresh map per node instead.
- **Analyzers in parallel.** The analyzers of one package run concurrently, each waiting only for the analyzers it requires; findings are merged in the analyzer order, so the output is the sequential one.
- **Facts by name.** A fact is stored as (analyzer, package path, `objectpath`, fact type, gob bytes). A node sees the facts of every package in its transitive dependencies, decoded once per package. With shared imports a dependency's object facts are indexed once and handed to every importer as a shallow copy of the decoded fact, so an analyzer never changes a fact it imported (none does; upstream's gob decode gave each importer its own copy).
- **Bodies on demand.** Before the run, every package is scanned for its declarations and the names each one uses (cached by content); from the identifiers of the root packages, the names reachable through those declarations are closed over. A standard-library or module-cache package checked for facts keeps only the function bodies whose name (and receiver type) is reachable, and so does any other dependency no run reports on (a vendored package, a package of a workspace module), whose scan and key follow its file contents; generic functions and cgo packages keep every body. The kept bodies are parsed lazily with vxc's own parser and converted to go/ast. A dependency where no analyzer reports gets IR without debug information, and without the bodies of functions whose signature admits no IR fact (`tools/staticcheck-ir-skip-bodies.patch`). On prometheus with `-typed staticcheck -no-cache` at 4 cores, this and the parallel decode and analyzers take a cold run from 332 to 223 G instructions and 22.7 to 9.6 s, with the same findings. The kept set is part of the package's key, so a later run that names a skipped function checks that package again with its body.
- **Keys are content, never time.** A file of the main module, a workspace module, a replaced directory or `vendor/` is keyed by the SHA-256 of its bytes; a file under `GOMODCACHE` by its module path and version; a standard-library file by the Go version and `GOROOT`. Every key also holds `GOOS`, `GOARCH`, `CGO_ENABLED`, `GOFLAGS`, `GOEXPERIMENT`, the build tags, the analyzer set, the node's mode and a build id of vxlint (module versions and VCS revision, or the SHA-256 of the binary for a modified build).
- **Early cutoff.** A dependency enters its dependents' keys through its out hash: SHA-256 of its API fingerprint (every package-level object, unexported ones included, with its type, underlying type, methods and constant value, without positions), its facts and its own dependencies' out hashes. A body edit that keeps the API and the facts leaves the out hash, so the dependents hit. Folding the dependencies' out hashes in makes a change reach packages two imports away that never import the changed one.
- **Memory.** A worker takes a cache miss only while the packages being checked hold less source than the budget, a 1024th of the soft memory limit and at least `DefaultBudget` (4 MiB); a package is charged the bytes left after body skipping, a signature-only package a quarter, and a larger package runs alone. Packages start by the longest chain of dependents, weighted by source bytes, so the largest start first. A package keeps its syntax, `types.Info` and analysis results only while it is checked; afterwards only its export data (until its last dependent is done), its encoded facts and its findings remain. The typed run keeps `GOGC` at 100: `typedMinPercent` and `typedMaxPercent` are both 100, so `memory.Tune` never raises the target and no garbage is kept toward a heap goal; `GOGC` or a `memory:` section fixes it instead.
- **Pre-filter.** An analyzer may declare the imports it needs to report anything (`errorsas`: errors, `lostcancel`: context, `noskipenv`: testing). A root that imports none of them for every enabled analyzer is checked as a dependency (signature only, or facts), never for findings. Unknown analyzers declare nothing and always run.
- **Ported checks.** The commands use the analyzers in `lint/typed/native`. Only tests load upstream analyzers through the registry in `lint/typed/internal/oracletest`. The tests in `lint/typed/native/oracle` compare diagnostics, positions, fixes, settings and cross-package facts. The oracle runs each pair on the same pass and checks recorded diagnostics against upstream test data. The `parity` tag adds the corpora and Go source tree. The `exhaustive` tag disables pre-filters to catch missed findings. Checks that need staticcheck's IR use `lint/typed/native/ir`. The `internal/callcheck` package shares one walk over call instructions across checks. Tests reject production analyzers that build upstream IR. The `oracle/irdump` tests compare both builders byte for byte and use deliberate mutations to verify that the comparison catches differences.
- **Errors are data.** A cgo package the cgo preprocessor cannot build (root packages with cgo files are checked from the files `go list -compiled` returns, as `go vet` does) is listed in `Result.Errors` and makes the command exit 2. A `go list` error, a type error or a syntax error in a root package and an import cycle are `typecheck` findings and exit 1, as golangci-lint reports them. Their text is the compiler's, read from `go list -export`: when the run already names a failing package (a type error or a failed cgo preprocessing of the engine, a load error of the plain listing), `lint/app` exports only the packages at or below its import height, where the reported failure is, and exports every package when it names none, when the listing has an import cycle, a load error without a position or one that the narrower listing words differently, or when no failure is found at or below that height. An analyzer that panics or fails on a package is listed there too, with the panic's stack, and makes the command exit 3, as golangci-lint's `Running error` does; the other analyzers' findings and facts of that package are kept, and the package is not cached. Facts of a cached package that do not decode are a cache miss when their part is missing or unreadable and a failed run when their stream is. A type error in a dependency only stops its fact analyzers. A cache that cannot be written is a warning, never a failed run.
- **Facts of the IR.** The ported checks that read facts computed from other packages' IR (SA4023 from nilness, SA4017, SA4018 and S1011 from purity, SA5012 from its even-length parameters) read them from vxc's own fact analyzers (`lint/typed/native/facts`, `lint/typed/native/sa5012`): each package exports one page with its answers by object path, and a consumer reads a package's page when first asked about one of its objects and compares the resolved object by pointer, as upstream's facts do. A dependency runs only those analyzers and builds only vxc's IR, with the bodies of the functions that cannot carry a fact skipped. The oracle compares these facts with upstream's in both directions, what each side lists per package and what each answers per object.
- **Suggested fixes.** When `-fix` or `vxc fix` enables `CollectFixes`, root packages validate `analysis.Diagnostic.SuggestedFixes` against physical source offsets (skipping cgo preprocessed files, generated files, `GOROOT`, `GOMODCACHE` and `vendor/`) and store them in the `H(node key, "fixes")` sidecar alongside `port.Finding` without changing `port.Finding`'s comparability. `lint/app` preserves `(Finding -> []SuggestedFix)` through policy filtering (`kit/nolint`'s `SuppressMask`, exclusions, `levels`, generated-file and `-new` filters) before deduplication caps, then applies non-conflicting fixes per `SuggestedFix` via `lint/internal/fixapply` (zero-init-alloc mirror of `diff.Merge`, free-name unused-import cleanup, `kit/diff.Unified`, and SHA-256-checked, symlink-rejecting in-place writes with gofmt-style backup-and-restore in `kit/atomicfile`), followed by `fmt/app.FormatFix` (using the same checked writes) when formatters are configured. `lint/typed/native/fixsuite` defines the 26-analyzer Go 1.27 `go fix` suite shared by `vxc fix` and `vxc-typed`'s `unitchecker` driver (`go fix -fixtool`).

### The cache

`kit/cache` holds both tiers' caches under one root, `vxc` in the user cache directory or `-cache-dir`: a content-addressed `Store` (`Get`, `Put` by a SHA-256 `Key`) with `Dir` (one file per entry, written by rename, in `typed/`) and `Memory` for the Tier T packages, and `Files` (in `lint/`) for the per-file results of Tier S with its stat index and LRU trim. An entry never changes once written, so concurrent runs, checkouts of the same module and machines can share a store without invalidation. The Tier T store has two tiers: `typed-deps/` (`Options.DepStore`) for the packages of GOROOT, the module cache and the module's `vendor/` folder (vendored packages keyed by their file contents), and `typed/` for the project's own packages and listings. `vxlint cache clean -results` empties `lint/` and `typed/` and keeps `typed-deps/` and `load/`, the analogue of a warm Go build cache with the linter's results cleaned. `-no-cache` and `cache: false` turn every tier off; `vxlint cache stats [-format json]` and `vxlint cache clean` cover them all.

| Entry | Key | Holds |
|---|---|---|
| Package | the node key | out hash, findings (absolute file, line, column, offset, analyzer, message), whether dependency errors stopped its facts; a varint binary codec, so a hit decodes without gob's per-stream type compilation |
| Export data | H(node key, "export") | `gcexportdata` bytes of the package |
| Facts | H(node key, "facts") | the facts of the package, when it has any: a sorted head (analyzer, object path, fact type) per fact and the fact values in one gob stream in that order |
| Fixes | H(node key, "fixes") | sidecar varint payload (schema `vxlint-typed-14`, `flagFixes`) holding validated `port.FindingFix`es, per-dir `PkgNames` and baseline `FileHashes`; written and read only when `CollectFixes` is on, so read-only runs pay zero cost and keep 100% cache hits on `typed-deps/`, export data and facts |
| Run | H(env, build, settings, analyzers, levers, dir, patterns, and per package its listing fields and file sums) | the findings and stats of the last complete run, answered before the graph is built; not used when a package has cgo files, lacks file sums or the listing has an error |
| Listing roots | H(env, dir, patterns, go.mod, go.sum, go.work, go.work.sum) | the mutable module roots of the last listing |
| Listing | H(roots key, the header of every `.go` file (build lines, package clause, cgo preamble, imports; the whole file when it imports `embed` or does not parse) and every `go.mod`, `go.sum` and `modules.txt` under those roots) | the decoded `go list` packages; a listing with a package error is never stored. A body edit keeps the listing, so an edit loop lists nothing. Each file's SHA-256 and header hash are kept under its stat in the `lint/` index, so an unchanged file is neither read nor parsed |

The format is shaped for the next two steps:

- **Placement** (built). `typed-engine` chooses where the typed part of a run goes: in process, to a `typed-worker` subprocess (the same JSON request and reply over standard input and output), to the daemon, or nowhere; `auto` is in process when the binary links `lint/app/typedhost` and a subprocess of `vxlint-typed` when it does not. An engine of another release refuses the request.
- **Daemon** (first step built). `vxlint -typed-engine daemon` (or `-daemon`) sends the typed part of a run (the root, the analyzers, the levers, the loader, the build tags and the client's environment) over a Unix socket to `vxlint daemon`, one per vxlint build under `vxc/daemon` in the user cache directory, started on first use and stopped after 15 minutes idle or by `vxlint daemon -stop`. The daemon answers with the findings and errors; the client runs the syntax rules, the config levels, `//nolint` and the output itself. Today the daemon keeps the cache entries in memory (`cache.Layered`: memory first, the directory behind it), so a run reads no entry from disk and pays no process start for the engine, and it keeps each package's decoded types (`typed.Universe`) for the next request while the package's whole import closure is unchanged (its node key and its dependencies' closure keys), and its decoded facts while its node key is unchanged, so an edit decodes only the packages above it; the rest of this note is the next step. A resident process keeps the graph, the decoded facts and each node's `*types.Package` and syntax in memory, watches the files of the mutable roots and, on an edit, recomputes the key of the changed package only. It re-checks the node and walks dependents while the out hash changes, exactly as a run does, so its answers equal a cold run's. The store stays the source of truth: the daemon writes the same entries, so a later CLI run or a restarted daemon starts warm. Files are hashed, never compared by mtime.
- **Remote cache** (built). `-remote-cache URL` puts a shared store behind the local one (`cache.Layered{Fast: Dir, Slow: remote}`): `http(s)://host/prefix` speaks GET and PUT of the key in hexadecimal (`vxlint cache-server -dir` serves one), and `s3://bucket/prefix` signs the same requests with AWS Signature Version 4 for S3 and compatible stores. Every remote value carries a SHA-256 that the writer computed and a mismatch is a miss (`cache.Verified`); that detects corruption in storage or transit only, since a client that writes can store any bytes with a matching hash; the first remote error turns the remote off for the rest of the run with a warning (`cache.Tolerant`), so it never fails a lint. Because every key is a hash of content and every entry is immutable, a remote store is another `Store`: HTTP or S3-compatible `GET`/`PUT` by key, read-through to the local `Dir`, written back after a miss. The key and the stored hash say that an entry was not corrupted, not who wrote it: the writer computes both, and a run takes the findings of an entry as they are, so an entry with no findings written by a malicious client hides real ones on every runner. Trust therefore rests on who may write: `vxlint cache-server` requires the bearer token of `VXC_CACHE_TOKEN` on every GET and PUT when it is set (`cache.Authorized`, compared in constant time), serves plain HTTP (TLS comes from a reverse proxy) and, without a token, listens only on a loopback address unless `-insecure` is given; `-remote-cache-readonly` or `VXC_CACHE_READONLY` wraps the remote in `cache.ReadOnly`, so pull-request runs read and only trusted main-branch runs write; S3 sends and signs `AWS_SESSION_TOKEN` as `x-amz-security-token` for temporary credentials. Keys hold absolute paths of the main module (findings name them), so CI runners must check out at the same path to share package entries; dependency entries under `GOMODCACHE` and `GOROOT` are shared across paths when those are the same.

### Loader

`typed.Loader` (`Load(ctx, dir, patterns) → Env, []*Package`) is the only place the engine learns the package graph. `KitLoad`, the default, lists with `kit/load`, vxc's own loader, after one `go env`, and falls back to `go list` in GOPATH mode, for the `all`, `std` and `cmd` patterns and whenever a package fails, so errors keep the go command's wording; `GoList` runs `go env` and `go list -e -deps -test -json` (`-loader go-list`). `CachedList` wraps either with the listing entries above, so a warm run with no change outside function bodies and declarations runs `go env` only. A test compares the two listings package by package on a fixture and, under the `parity` tag, on a corpus.

## A vxfmt run

```
walk.Files(paths)          golangci-lint fmt's selection; exclusions.paths, then exclusions.generated
      │
      ▼
kit/engine Pool            W workers, one file each at a time
      │   per file:        cache by stat, then by content hash ─► skip
      │                    format.Pipeline.File:
      │                      single pass: one parse; gci layout check, goimports fix and order check on the tree;
      │                                   gofumpt rules or -s; one print; equal to the input ─► done
      │                      else: gofmt ─► gofumpt ─► goimports ─► gci, each exactly as its command
      ▼
results in walk order      -l, -w, -d, -check or the formatted source; the cache is saved
```

- **Byte-identical by construction.** The chain path runs the reference code itself: `cmd/gofmt` and `x/tools/internal/imports` vendored at their pinned versions by `fmt/internal/vendor`, gofumpt and gci as module dependencies. The single pass only ever answers "unchanged"; its checks are conservative (a comment inside an import block, two import declarations, an unsorted run all send the file to the chain), and `FuzzPipeline` checks it against the chain.
- **No go command.** `gomod` reads go.work, go.mod, `vendor/` and the module cache paths from disk; goimports gets a `Source` that resolves package names and missing imports from the main modules, the build list or `vendor/`, and GOROOT, with a package index persisted per immutable root (module cache, GOROOT) under the user cache directory.
- **The cache** is a map from path to size, modification time and content key in one file per namespace (vxfmt version, pins, Go release, config, project); entries that depended on sibling files carry a stamp of their directory.

## vxc_parser

The `parser` module is vxc's own Go parser. Phases 1 and 2 of its plan are built: the whole grammar, with go/parser's errors and error recovery, function bodies lazy by default and parsed on demand, and a version pass; `vxlint`'s shallow path runs on it through the go/ast converter.

```
parser/scan          tokens as flat arrays (kind, start, end), line directives
      │
parser/syntax        bracket matching and comment groups in one pass over the tokens, then a recursive descent that
      │              follows go/parser's decisions, errors and recovery; with Lazy bodies (the default) a function
      │              body is its matched braces until ParseBody, with All every body is parsed
      ▼
parser/ast           the node store: Kind, Tok (main token), A, B, Parent per node, lists in Extra, names interned
      │              per file, comment groups, line starts; no pointers, buffers reused by the next Parse
      ▼
parser/goast         Convert: the go/ast tree go/parser builds with ParseComments and SkipObjectResolution,
                     with a token.File carrying the same lines and line directives; lazy bodies have no statements
parser/semantic      scopes, symbols and what each identifier refers to in its file, as go/parser's object
                     resolution computes them, in arrays indexed by node id
parser/version       the version pass: the gates that need no types (type alias, generic type alias, type
                     parameters, generic methods, Go 1.13 number literals) with go/types' messages and positions
```

- **One schema.** `parser/internal/schema` lists every node kind, its main token and its fields, and how each maps to go/ast. It generates the kinds, constructors, accessors and setters, the child visitor (`Children`, used by `Walk` and `SetParents`) and the converter (`mise run parser-gen`). The generated files are checked in, and a test fails when they differ from a fresh generation.
- **Errors like go/parser.** A broken file gets the same tree (`BadExpr`, `BadStmt`, `BadDecl`, made-up `_` names) and the same error list: the same messages at the same offsets, the same synchronisation points, the same bailout after ten errors with the line table go/scanner had read by then. Lexical errors interleave as go/scanner reports them because the scanner records which token each one belongs to.
- **Differential oracle.** `parser/internal/differ` parses a file with both parsers and compares the trees field by field, every position as offset, line, column and file (with and without line directives), and the error lists. `Compare` parses every body and requires equal trees and errors, broken files included; `CompareLazy` keeps bodies lazy; `CompareOnDemand` parses every lazy body with `ParseBody`; `CompareVersions` type-checks the file with go/types at go1.13, 1.18, 1.21, 1.22 and 1.27 and requires the version pass to report the same gated errors. `mise run parity-parser` runs it on `GOROOT/src`, `GOROOT/test`, the five corpora and, with `VX_PARSER_MODCACHE`, the module cache; `FuzzParse` runs the first three on arbitrary input.
- **Resolution.** `parser/semantic` walks the store as go/parser's resolver walks go/ast: the same scopes (including the scope a type parameter list leaves open to the following specs of its declaration), the same objects for labels, receiver type parameters and range variables, and the same unresolved identifiers, which a rule reads to tell a package name from a local one. `CompareResolution` checks every identifier's object, kind, declaration and data and the unresolved list against go/parser without `SkipObjectResolution`.
- **Gate table.** A test extracts every version gate from the go/types sources and fails when one appears that neither the version pass nor its list of type-checker gates names.
- **Phases.** Next, vxlint's syntax rules on the store (phase 3).

## Code layout

One Go workspace (`go.work`) with six modules; dependencies point inward: `lint` and `bench` import `parser`, `bench` imports `lint`, never the reverse; `test` imports only `kit`; `kit/load` reads file headers with `parser/scan`, the one place `kit` imports `parser`. Each module keeps the port, core, service, app and cmd layers it needs.

| Module | Folder | Role | Imports |
|---|---|---|---|
| `kit` | `kit/port/` | Contract: `Finding`, `File`, `Report`, `SyntaxRule`, `Clock` | standard library only |
| | `kit/cache/` | Both tiers' caches: the content-addressed `Store`, `Dir`, `Memory` (Tier T) and `Files` with its stat index and LRU trim (Tier S) | `kit/port`, `github.com/zeebo/xxh3` |
| | `kit/engine/` | Worker pool, finding order and the once-per-package rule; no language knowledge | `port` |
| | `kit/config/` | Configuration file parsing, strict validation with lines, rule levels per file | `nolint`, `go.yaml.in/yaml/v3` |
| | `kit/nolint/` | Pure: `//nolint` directive placement, suppression and unused detection | `port`, standard library |
| | `kit/peers/` | Pins every peer vxc is compared with in `peers.toml` (and what golangci-lint embeds); `Verify` fails when the installed peer differs. Read by conformance and the parity tests | standard library |
| | `kit/output/` | Pure: text, JSON, SARIF 2.1.0 and GitHub annotation output | `port`, standard library |
| | `kit/load/` | Package loader: what `go list -e -deps [-test]` lists, without the go command (see below) | `parser/scan`, `golang.org/x/mod`, standard library |
| | `kit/inittrace/` | Test support: the package-init allocations of a test binary from `GODEBUG=inittrace=1`, for the start-up budget of each tool | standard library |
| `lint` | `lint/golang/` | Go front end: file walk, build-constraint load, module paths | standard library |
| | `lint/golang/scan/` | Former path of the scanner, aliasing `parser/scan` until its callers move | `parser/scan` |
| | `lint/golang/shallow/` | Per-file choice between vxc_parser with lazy bodies and `go/parser`'s full parse, from the rules' body needs | `parser`, `kit/port` |
| | `lint/rules/<rule>/` | The rules, one folder each: pure, no I/O | `kit/port`, `lint/rules/internal` |
| | `lint/rules/internal/` | Where a package sits in its module and where a rule's names are used | standard library |
| | `lint/rules/` | The rule registry (`Build`, `Default`) and the `.vxlint.yml` options and schema | the rules, `kit/config` |
| | `lint/service/` | One run: parse, rule dispatch, an optional `Filter` and result cache per file | `kit/engine`, `lint/golang`, `kit/cache` |
| | `lint/typed/` | The Tier T engine: loader, package graph, schedule, export data, facts, cache keys, the analyzer registry | `kit/cache`, `kit/port`, `golang.org/x/tools` v0.52.0 in both workspaces to match golangci-lint 2.15.0 (standalone modules require v0.53.0) and `honnef.co/go/tools` v0.8.2 |
| | `lint/typed/errstring/`, `lint/typed/noskipenv/` | The two typed analyzers of `vlint`, ported from go-lint (MIT) | `golang.org/x/tools/go/analysis` |
| | `lint/typed/native/` | The staticcheck checks ported into vxc, one package per check, each reporting what the hosted analyzer of the same name reports; `internal/check` holds what they share; `ir` is staticcheck's IR as vxc code; `internal/xtools` and `internal/analysisutil` are copies of the x/tools internals and of gostaticanalysis' helpers that the ports share, kept equal to their upstream by `internal/fidelity`; the differential oracle and its test data | `golang.org/x/tools/go/analysis`, and staticcheck in the tests |
| | `lint/typedapi/` | The light contract of the typed engine: the analyzer catalog and the flags of each govet pass (kept equal to the registry by tests), the request and outcome a subprocess and the daemon exchange as JSON, the build identity | `kit/port` |
| | `lint/app/` | Composition root: flags, config discovery, the typed engine placement (`typed-engine`), the findings filter (levels, nolint); it imports `lint/typedapi`, never `lint/typed` | everything in `kit` and `lint` except `lint/typed` |
| | `lint/app/typedhost/` | The typed engine linked into a binary: one request in process, or the daemon's socket loop | `lint/typed`, `lint/typedapi`, `kit/cache` |
| | `lint/cmd/vxlint/`, `lint/cmd/vxlint-typed/` | Thin mains that link the typed engine: the full linter, and the engine a syntax-only vxlint starts | `lint/app`, `lint/app/typedhost` |
| | `lint/cmd/lean/vxlint/` | Thin main of the syntax-only vxlint: links none of `lint/typed`, staticcheck or the x/tools passes | `lint/app` |
| | `lint/internal/breaking/` | Table-driven scenarios that run the built `vxlint` on broken inputs and environments and assert exit code, stderr and findings | `lint/app` |
| | `lint/internal/timing/` | Calls and time per rule and per phase for `-timings`, one table per worker merged at the end; a tier adds its own kinds and names | none |
| | `lint/internal/bite/` | Bite check, behind the `bite` tag: alters each rule and fails when its golden tests still pass | none |
| | `lint/internal/paritytest/` | Differential test against the reference linters on real modules, behind the `parity` build tag | everything |
| `parser` | `parser/scan/` | A Go scanner that writes a flat token stream into reused buffers and keeps line directives; its per-token loop is one call-free Go loop for every architecture (8-byte word tests, keywords by a masked word compare), diffed against a frozen copy of the previous loop (`ref_test.go`); proven against `go/scanner` by the `parity` tag and a fuzz test | standard library |
| | `parser/ast/` | The node store, its generated kinds, accessors and visitor, `Walk`, `Each`, the per-file name table | `parser/scan` |
| | `parser/syntax/` | The parser: the whole grammar, comment groups, go/parser's errors and recovery, lazy bodies and `ParseBody` | `parser/ast`, `parser/goast`, `parser/scan` |
| | `parser/version/` | The version pass and its gate table | `parser/ast`, `go/version` |
| | `parser/semantic/` | Scopes, symbols and identifier resolution over the store | `parser/ast`, `parser/scan` |
| | `parser/goast/` | The go/ast converter, generated per node kind | `parser/ast`, `go/ast`, `go/token` |
| | `parser/internal/schema/` | The node schema and its generator | standard library |
| | `parser/internal/differ/` | The differential comparison with go/parser and go/types, and `FuzzParse` | everything in `parser`, `go/parser`, `go/types` |
| `bench` | `bench/probe/` | Adapter: `packages.Load` phases, the daemon recheck and the `kit/load` run | `kit/port`, `kit/load`, `golang.org/x/tools/go/packages` |
| | `bench/measure/` | Adapter: child wall, CPU and peak RSS from `wait4`; suite files; history rows | `kit/port` |
| | `github.com/versatile-sh/bench-engine/core/stats` | Statistics for a comparison and a mutation run: bootstrap ratio interval, Mann-Whitney, Wilson, McNemar (imported, not part of this repository) | standard library only |
| | `bench/mutate/` | Pure mutators, one strategy per rule: where a known violation can be injected and which line a tool must report | standard library only |
| | `bench/conformance/` | txtar scenarios run on each vxc tool and its peers, compared after documented normalisers, with each module's `DIVERGENCES.md`; the generators of the scenarios are its tests | `kit/load`, `parser`, the tool binaries and the peers |
| | `bench/suites/` | Benchmark suite files for the Go and TypeScript comparisons | none |
| | `bench/app/` | Composition root: the benchmark runner, compare, mutate and probes | everything |
| | `bench/cmd/vxbench/` | Thin main | `bench/app` |
| | `tools/rust/treesitter-probe/` | Cargo crate for the parser comparison | tree-sitter, rayon |
| `fmt` | `fmt/format/` | One file through the enabled formatters: the single pass, else the chain | `gomod`, `fmt/internal/*`, gofumpt, gci |
| | `fmt/gomod/` | Module context from disk: main modules, build list, vendoring, each file's go.mod, goimports' `Source` and the package index | `fmt/internal/goimports`, `golang.org/x/mod` |
| | `fmt/config/` | `.vxfmt.yml`: strict parsing, defaults, the cache hash | `go.yaml.in/yaml/v3` |
| | `fmt/walk/` | File selection and generated-file matching | standard library |
| | `fmt/cache/` | Files known formatted, by stat and content key | standard library |
| | `fmt/migrate/` | golangci-lint formatter settings to `.vxfmt.yml` | `config`, yaml, toml |
| | `fmt/internal/gofmt/`, `goimports/`, `stdlib/`, `diff/` | Generated from GOROOT and x/tools by `fmt/internal/vendor`, plus a hand-written file that exposes each as a library | standard library, `astutil` |
| | `fmt/internal/paritytest/` | Differential test against the reference binaries, behind the `parity` tag, with the breaking suite in `testdata/breaking` | everything |
| | `fmt/app/`, `fmt/cmd/vxfmt/` | Composition root (flags, environment, config, workers, output modes) and the thin main | everything in `fmt`, `kit/engine` |
| `test` | `test/selection/` | Pure: the trigger class of each changed file, its owning package, the reverse-dependency closure through test imports and the subprocess rule | `kit/load` |
| | `test/gitdiff/` | Adapter: the changed files since a revision or a merge base, from `git diff --name-status --no-renames -z` and `git ls-files --others` | `test/selection` |
| | `test/app/` | Composition root: flags, `go env -json`, `kit/load`, the summary, `go test` with the passthrough flags; the `replay` tag replays etcd and prometheus faults and commits | everything in `test`, `kit/load` |
| | `test/resultcache/` | Adapter: the result cache on `kit/cache`: source keys of test binaries, test-log inputs hashed by content | `kit/cache`, `kit/load` |
| | `test/spawntrace/` | Adapter: runs a command under a ptrace and seccomp tracer (Linux amd64, arm64) and lists the files it and every process it starts open, stat or execute, which the result cache keys a spawner on | none |
| | `test/cost/` | The cost book (seconds and peak memory per package, per repository), the scheduler (longest first, within the workers and a memory budget) and the shard split (longest first to the least loaded shard) | standard library |
| | `test/cacheprog/` | `GOCACHEPROG` server: get, put and close over JSON, bodies as files in a local `kit/cache.Dir`, a remote `kit/cache` Store read on a local miss and written behind each put; `bundle.go` packs a directory into the standard library bundle and installs one only after checking each body against its hash | `kit/cache` |
| | `test/cmd/vxtest/` | Thin main | `test/app` |

## Package loading

`kit/load` lists the packages that patterns match and everything they import, with the fields of `go list -e -deps -test -json` that a typed tier reads: import path, name, directory, `GoFiles`, `CgoFiles`, `TestGoFiles`, `XTestGoFiles`, `EmbedFiles`, resolved `Imports`, module, `ForTest`, `DepOnly`, `Standard` and the error. It runs no go command; the caller passes the settings in `load.Config`, built from `go env -json` by `load.FromGoEnv`, so the package reads no environment.

```
load.Load(cfg, "./...")
  modules     go.work or go.mod (golang.org/x/mod/modfile), replace and exclude, vendor/modules.txt;
              versions: the root requirements of a pruned module, else the pruned module graph read from
              GOMODCACHE/cache/download/*/@v/*.mod, as cmd/go's readModGraph does
  match       directory patterns walk the tree: skip testdata, "." and "_" names, nested modules, below vendor
  per package GOROOT (with GOROOT/src/vendor for standard importers), the main modules, then vendor/ or the module
              cache; each directory's files are read by a header scanner on parser/scan that decides build
              constraints, package names, imports and embed patterns as go/build does and declines whatever it cannot
              prove (cgo, C and Fortran sources, syntax errors, a directory with no buildable file), which go/build.ImportDir
              reads under explicit GOOS, GOARCH, tags, cgo and go1.N release tags; embed patterns resolved like cmd/go;
              packages load in parallel as their importers find them
  checks      internal/ visibility, import cycles, case-insensitive import path and file name collisions
  tests       "p [p.test]", "p_test [p.test]", "p.test" and the dependencies recompiled for the test, as cmd/go
```

- **Implicit dependencies.** `Imported` holds what the build links: the resolved imports plus `unsafe`, `runtime/cgo` and `syscall` for a cgo package and `runtime` for a main package, as in `cmd/go`; `Imports` keeps the source list with `"C"`. A cgo package is flagged in `Package.Cgo` and needs no `go list` fallback for listing.
- **Errors are data.** An unreadable `go.mod` or `go.work`, or no module at all, fails the load. A missing module (`module x@v is not in the module cache`), a replacement directory that does not exist, an import no module provides, an ambiguous import, a cycle, an internal import and a collision become the package's `Err`, as with `go list -e`. Nothing is fetched.
- **Cache.** With `Config.CacheDir`, the result of reading a directory under `GOROOT/src` or `GOMODCACHE` (immutable trees) is stored under a key of the directory and the build settings and read back on the next load. Main module and `vendor/` directories are always read.
- **Parity.** `mise run parity-load` compares the result with `go list -e -deps -test -json ./...` on cobra, etcd, prometheus, hugo and kubernetes, for the default build, `GOOS=windows` and `-tags=withdeploy,providerless,integration`, with and without the cache: the same package set and, per package, the same name, directory, file lists, imports, module, `ForTest`, `DepOnly`, `Standard` and error presence. The `GoFiles` of a `p.test` package are not compared: `go list` names a generated file in its build cache.
- **Not supported.** The patterns `all`, `std`, `cmd` and `...` wildcards other than a trailing `/...`; `-buildmode`, `-race`, `-cover`, `-linkshared` and `-ldflags=-linkmode=external`, which add implicit dependencies; `exclude` redirection to the next version (an excluded requirement is dropped); the `ignore` directive of `go.mod`; GOPATH mode; overlays.

Nothing outside `app/`, `cmd/` and tests reads the wall clock: `app/` passes `time.Now`. The generated lint configuration lives in `.config/lint/`.
