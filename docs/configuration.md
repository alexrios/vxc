# Configuration

With no configuration (no `lint:` section of a `vxc.yml`, no `.vxlint.yml`, no `.golangci.yml` and no `-rules`), `vxlint` runs what `golangci-lint run` runs with no config: the default set (`errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`), with golangci-lint's default exclusions and exit status. Its own rules never run unasked: they run through a `.vxlint.yml` or the `lint:` section of a `vxc.yml` (an empty one, `rules: {}`, is enough) or `-rules`. With such a file, every rule is on at `error`, with the shared defaults, except `nolint-unused`, `max-line-length`, `blank-assign`, `named-result`, `import-policy`, `file-header`, `decl-groups` and the `perf` rules, which a file or `-rules` turns on. A `.vxlint.yml` changes the level of a rule or of a whole category, its options, the level and the options per file, shared settings, and the files that are skipped, and it can extend other files.

## Where the file is

`vxlint [dir]` looks for the `lint:` section of a `vxc.yml` (see [One file for the suite](#one-file-for-the-suite-vxcyml)), then for `.vxlint.yml` or `.vxlint.yaml`, in `dir` and then in each parent folder up to and including the module root (the folder of the nearest `go.mod`), and uses the first one it finds. `-config path` uses that file and skips the search. `-no-config` ignores any file and runs golangci-lint's default set, as `golangci-lint run --no-config` does. Giving both is an error. `dir` may also be written as a package pattern, `./...` or `dir/...`; the walk is always recursive. golangci-lint command lines such as `vxlint run ./...` work too: see "Coming from golangci-lint". A file named `.gvlint.yml` is still read when a folder has no `.vxlint.yml`, with a deprecation warning on stderr.

With no `.vxlint.yml` (and no `-config`, `-no-config`, `-rules` or `-typed`: those name what runs), vxlint runs a golangci-lint config directly: it reads the `.golangci.yml`, `.yaml`, `.toml` or `.json` that `vxlint migrate` would read (see [Migrating](#migrating)) and runs exactly what that translation enables, so a project needs no new file. With no golangci-lint config either, it runs golangci-lint's default set, as `golangci-lint run` does. `-config .golangci.yml` does the same for a named file. A `.vxlint.yml` wins when both exist. A key that golangci-lint's schema does not know, at any level of the file, is ignored without a message, as `golangci-lint run` ignores it (only `golangci-lint config verify` rejects it, and vxlint does not reproduce that command; a `.vxlint.yml` still rejects an unknown key). The linters and settings the config enables that vxlint does not run in full are listed on standard error as `vxlint: running <file>; not covered in full: ...`; every golangci-lint linter's status is in [linters-coverage.md](linters-coverage.md).

A linter the config enables that vxlint has nothing for is delegated: vxlint runs `golangci-lint run` on the same folder, in parallel with its own work, with a copy of the config whose linter list is narrowed to those linters (settings, exclusions, `issues` and the `formatters:` section stay as written, except `issues.fix`, which the copy drops so golangci-lint never rewrites a file; the copy sits next to the config for the run and is removed after it), and merges the findings into its output under the golangci-lint linter name, so the config loses no coverage. The formatters of a version 2 config are delegated the same way, except `gci`, `gofmt`, `gofumpt`, `goimports` and `golines` under `vxc lint`, which run natively through vxfmt (one `File is not properly formatted` per file and formatter, placed where golangci-lint places it, after `nolint`, exclusions, `uniq-by-line` and the one-per-file cap of its formatters) and start no `golangci-lint` for them; a config that enables only these formatters starts none at all. When vxfmt cannot reproduce one of them exactly, every enabled formatter stays delegated together, so the child sees the whole set as golangci-lint does: a setting vxfmt does not read, `gofumpt` with no Go version in `go.mod` or `run.go`, `gci` or `gofumpt` in a folder with no `go.mod`, or `exclusions.paths` with a `run.relative-path-mode` other than `cfg`. The standalone `vxlint` build delegates them all. A version 1 config works with either golangci-lint: version 1 runs it as is, version 2 runs it after `golangci-lint migrate` on a temporary copy. Without `golangci-lint` on the `PATH` the run stops with exit 2 and names the linters; `-delegate=false` runs without them. vxlint matches golangci-lint 2.15.0: it runs any other version on the `PATH` too, and warns on standard error that the findings of the delegated linters may differ (`vxlint: golangci-lint 2.14.1 is on the PATH, not 2.15.0, ...`). The GitHub Action installs 2.15.0. `revive`, `godoclint`, `forbidigo` and `depguard` are delegated too when the config uses what their native rule does not cover (any revive rule, godoclint, a forbidigo `pkg` filter or `analyze-types`, a depguard `allow` list), so their findings are golangci-lint's own. Delegated linters are named on standard error (`delegated to golangci-lint: ...`), and with `-delegate=false` as not run. Settings vxlint does not read are listed as `not covered in full`.

Add this line at the top of the file for completion and validation in editors that use the YAML language server:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/versatile-sh/vxc/main/docs/vxlint.schema.json
```

## One file for the suite: vxc.yml

`vxc.yml` (or `vxc.yaml`) holds the configuration of every vxc tool in one file, one section per tool. Each section takes exactly the keys of that tool's own file, so moving a `.vxlint.yml` under `lint:` changes nothing else; `vxc migrate -write` does it, and `vxlint migrate -write -vxc` and `vxfmt migrate -write -vxc` write their own section into `vxc.yml` instead of the per-tool file. The per-tool files keep working.

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/versatile-sh/vxc/main/docs/vxc.schema.json
lint:
  extends: [vxc:recommended]
  rules:
    layout: warn
  typed: [govet]
fmt:
  enable: [gofmt, goimports]
  settings:
    goimports:
      local-prefixes: [example.com/me]
test:
  granularity: test
  vet: auto
  ignore: [docs/**, '*.md']
```

| Section | Takes | Per-tool file |
|---|---|---|
| `lint:` | every key of `.vxlint.yml` (this page) | `.vxlint.yml` or `.vxlint.yaml` |
| `fmt:` | every key of `.vxfmt.yml` | `.vxfmt.yml` or `.vxfmt.yaml` |
| `test:` | every vxtest flag but `config`, `no-config` and `explain-config`, by its name and with its value (`ignore` takes a list) | `.vxtest.yml` or `.vxtest.yaml` |
| `load:` | nothing yet: reserved | none |
| `strict` (top level) | `true` (default) or `false` | none |
| `memory` (top level) | `gc_percent`, `limit`: see [Memory](#memory) | none |

No other top-level key exists: apart from `memory`, the tools share no setting today (vxlint's `exclude` is globs, vxfmt's `exclusions.paths` regular expressions), so each one stays in its section. Every key is optional and configurable, and [vxc.schema.json](vxc.schema.json) lists each one with its allowed values.

Each tool looks for `vxc.yml` the way it looks for its own file: vxlint from the linted folder up to the module root, vxfmt from the current directory up to the filesystem root, vxtest from the run directory up to the repository root. `-config vxc.yml` reads the tool's section of that file, and fails when it has none.

Precedence, highest first:

| Source | lint | fmt | test |
|---|---|---|---|
| Command-line flags | yes | yes | yes |
| Environment variables | `VXLINT_TYPED_ENGINE`, `VXLINT_TYPED_EXECUTABLE` | `VXFMT_GOFUMPT_FIXED_POINT` | `VXTEST_CACHE`, `VXTEST_REMOTE` |
| The tool's section of `vxc.yml` | yes | yes | yes |
| The per-tool file | `.vxlint.yml` (`.gvlint.yml` with a warning) | `.vxfmt.yml` | `.vxtest.yml` |
| golangci-lint config | `.golangci.yml`, read through | the formatters of the nearest `.golangci.yml`, `.yaml`, `.toml` or `.json`, up to the filesystem root, as `vxfmt migrate` reads them | none |
| Built-in defaults | golangci-lint's default set (`errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`), as `golangci-lint run` runs with no config; vxlint's own rules run only with a file or `-rules` | plain gofmt, as `golangci-lint fmt` runs with no config | the flag defaults |

`run.modules-download-mode` of a golangci-lint config sets the `-mod` of the `go` commands that list and load its packages, the typed engine and the peer checks included, as golangci-lint passes it to `go list`: `mod` and `readonly` load dependencies from the module cache, `vendor` from `vendor/`, and unset follows `go`, which uses `vendor/` when the folder exists. A `vxc.yml` cannot carry the mode, so there export `GOFLAGS=-mod=<mode>`.

A section wins whole: when `vxc.yml` has a `lint:` section, a `.vxlint.yml` the search also finds is not read, not merged, and the run prints `warning: <file> is ignored` on stderr. Merging two files key by key would make the effective config hard to see; put `extends: [.vxlint.yml]` in the section to build on the old file. A `vxc.yml` without the tool's section is skipped and the search goes on up to the next `vxc.yml`; with none, the tool reads its own file as before. A section wins over a per-tool file even when that file sits in a nearer folder. `-explain-config` prints the file each run uses, such as `vxlint: config /repo/vxc.yml (lint: section)`.

Typos fail early. Two spellings of one file in a folder (`vxc.yml` and `vxc.yaml`, `.vxlint.yml` and `.vxlint.yaml`) is an error that names both. An unknown key, in any section or at the top level, is an error with its line and the closest known key: `vxc.yml:4: lint: unknown key "rulse"; did you mean "rules"?`, and a misspelled section such as `lnt:` gets `did you mean "lint"?`. `strict: false` at the top of `vxc.yml` turns those errors into warnings on stderr and ignores the keys; the values of known keys are checked either way.

## An example

```yaml
extends: [vxc:recommended]

categories:
  restriction: error
  pedantic: off

rules:
  doc-comment: warn
  deny-import: off
  nolint-unused: warn

settings:
  module-prefixes: [github.com/acme]

options:
  forbid-call:
    patterns:
      - match: '^fmt\.Print.*$'
        message: write through an injected writer or logger
      - match: '^os\.Exit$'
        message: return an error to main
    exclude-dirs: [app, cmd, tools]
  clock-seam:
    allow-dirs: [app, cmd, wiring]

overrides:
  - files: ["internal/legacy/**"]
    rules: {doc-comment: off, layout: warn}
  - files: ["**/*_gen.go"]
    rules: {no-init: off}
  - files: ["tools/**"]
    options:
      forbid-call: {exclude-dirs: [tools]}

exclude:
  - vendor/**
  - "*.pb.go"
```

## Keys

| Key | Meaning |
|---|---|
| `extends` | A list of config files, relative to the file that names them, and built-in presets such as `vxc:recommended`; see Extends |
| `categories` | Category to `off`, `warn` or `error`: the level of every rule in it; see Categories |
| `rules` | Rule id to `off`, `warn` or `error`. A rule that is not listed takes the level of its category, else is on at `error`, except `nolint-unused`, `blank-assign`, `named-result`, `import-policy`, `file-header`, `decl-groups` and the `perf` rules, which are off |
| `options` | Options of one rule, under the rule id; see below. A list you give replaces the default list, it does not extend it |
| `overrides` | A list of `{files, rules, options}`. The levels and the options of every override whose globs match the file apply in order, and the last one wins; see Overrides |
| `settings` | Shared settings that rules read; see Settings |
| `exclude` | Globs of files that are not linted at all, anchored at the folder of the config |
| `exclude-regexp` | Regular expressions that are not anchored, matched anywhere in the slash path of a file relative to the config folder, as golangci-lint matches `exclusions.paths`; a file that matches is not linted. `legacy/` also matches `x/legacy/a.go` |
| `exclusions` | Findings that are dropped, as a golangci-lint exclusion rule does: a list of `{linters, path, path-except, text, source}`. `linters` names the rules or typed linters that produce the finding (`errcheck`, `govet`, `no-init`); `path` and `path-except` are unanchored expressions on the slash path relative to the config folder; `text` is matched on the message and `source` on the line the finding points at. Every field you set must match, expressions are case sensitive, and a list without `linters` covers every linter. `vxlint migrate` and a read `.golangci.yml` write it from `linters.exclusions.rules` and `issues.exclude-rules` |
| `severities` | The level of the findings that match, as a golangci-lint severity rule does: a list of `{linters, path, path-except, text, source, level}` with `level` `warn` or `error`; the first matching rule wins over the rule's own level, and a rule that is `off` stays off. `vxlint migrate` and a read `.golangci.yml` write it from `severity.rules` that set `path`, `path-except`, `text` or `source` |
| `full-parse` | `true` builds every function body into the tree, as `-full-parse` does; a syntax error inside a body is reported either way, so the key is kept for compatibility |
| `uniq-by-line` | `true` (the default, as golangci-lint's `issues.uniq-by-line`) keeps one finding per file and line, the one of the rule that sorts first; `false` reports every finding |
| `max-same-issues` | At most this many findings with the same message are kept, the first in report order, as golangci-lint's `issues.max-same-issues`; `0` is no cap, the default of a `vxc.yml` or `.vxlint.yml`. A `.golangci.yml` read directly caps at 3 unless it sets the key, and `vxlint migrate` and `vxc migrate` write that 3 |
| `max-issues-per-linter` | At most this many findings of each linter are kept, the first in the order golangci-lint counts them on a cold cache (analyzer by analyzer for govet and staticcheck, then package directory, file and position; the peer's own warm-cache runs vary across packages), after `max-same-issues`, as golangci-lint's `issues.max-issues-per-linter`; `0` is no cap, the default of a `vxc.yml` or `.vxlint.yml`. A `.golangci.yml` read directly caps at 50 unless it sets the key, and `vxlint migrate` and `vxc migrate` write that 50 |
| `generated` | Which files count as generated, whose findings are dropped, as golangci-lint's `linters.exclusions.generated`: `strict`, `lax` or `disable`, with the meanings described under Migrating. Unset, the syntax rules skip the files with go/ast's generated marker and the typed analyzers report in every file. `vxlint migrate` and `vxc migrate` write golangci-lint's mode, `strict` when a version 2 file leaves it unset and `lax` for a version 1 file, as `golangci-lint migrate` converts it |
| `new`, `new-from-rev`, `new-from-merge-base`, `new-from-patch`, `whole-files` | Report only the findings on new lines, as the flags of the same names do (see New code only); set at most one of the first four. Any of those flags on the command line replaces the file's filter. `vxlint migrate` writes them from golangci-lint's `issues` keys, keeping the one golangci-lint 2.15.0 applies when several are set (`new-from-patch`, then `new-from-merge-base`, then `new-from-rev`, then `new`) |
| `build-tags` | Build tags the files and the typed analyzers are selected under, as golangci-lint's `run.build-tags`; `-tags` beats it |
| `cache` | `false` runs without the result cache, as `-no-cache` does; the default reuses the findings of files that did not change, see Result cache |
| `typed` | A list of typed analyzers to run with the syntax rules, or `[all]`; see [Typed analyzers](#typed-analyzers). `-typed` beats it |
| `typed-options` | `bidichk` takes its nine rune keys (`left-to-right-embedding`, ... `pop-directional-isolate`); `bodyclose` takes `check-consumption`; `copyloopvar` takes `check-alias`; `cyclop` takes `max-complexity` (0 keeps 10) and `package-average`; `dupl` takes `threshold`; `errcheck` takes `check-type-assertions`, `check-blank`, `disable-default-exclusions`, `exclude-functions` and `verbose`; `errchkjson` takes `check-error-free-encoding` and `report-no-exported`; `errorlint` takes `errorf`, `errorf-multi`, `asserts`, `comparison`, `allowed-errors` and `allowed-errors-wildcard`; `exhaustive` takes `check`, `default-signifies-exhaustive`, `default-case-required`, `package-scope-only`, `explicit-exhaustive`, `ignore-constants`, `ignore-types`, `only-types` and the four keys golangci-lint 2.15.0 still reads under their old names (`explicit-exhaustive-switch`, `explicit-exhaustive-map`, `ignore-enum-members`, `ignore-enum-types`); `fatcontext` takes `check-struct-pointers`, `check-loops` and `check-function-literals`; `forbidigo` takes `forbid` (`pattern`, `pkg`, `msg`), `exclude-godoc-examples` and `analyze-types`; `funlen` takes `lines`, `statements` and `ignore-comments`; `gocognit` takes `min-complexity`; `goconst` takes `min-len`, `min-occurrences`, `match-constant`, `numbers`, `min`, `max`, `ignore-calls`, `exclude-types` (any letter case), `ignore-string-values`, `ignore-strings` (deprecated, as golangci-lint), `find-duplicates`, `eval-const-expressions`, `ignore-tests`, `ignore-functions` and `ignore-map-keys`; `gocritic` takes `enabled-checks`, `disabled-checks`, `enable-all`, `disable-all`, `enabled-tags`, `disabled-tags` and `settings`; `gocyclo` takes `min-complexity`; `godot` takes `scope`, `exclude`, `period` and `capital`; `godox` takes `keywords`; `gosec` takes `includes`, `excludes`, `severity`, `confidence`, `concurrency` and `config`; `gosmopolitan` takes `allow-time-local`, `escape-hatches` and `watch-for-scripts`, decoded loosely as golangci-lint does (a scalar is a one-element list, a number or a ParseBool string is a bool, an empty `watch-for-scripts` means `Han`, an unknown key such as `ignore-tests` is ignored, an unknown script name is an error); `importas` takes `no-unaliased`, `no-extra-aliases` and `alias` (`pkg`, `alias`); `ineffassign` takes `check-escaping-errors`; `interfacebloat` takes `max`; `maintidx` takes `under`; `makezero` takes `always`; `misspell` takes `mode`, `locale` (an unknown value is ignored, `NZ`, `AU` and `CA` are errors, as in golangci-lint), `extra-words` and `ignore-rules`; `modernize` takes `disable`; `nakedret` takes `max-func-lines`; `nestif` takes `min-complexity`; `nilnil` takes `only-two`, `detect-opposite` and `checked-types`; `nlreturn` takes `block-size`; `perfsprint` takes each of its golangci-lint keys (`integer-format`, `int-conversion`, ... `loop-other-ops`); `prealloc` takes `simple`, `range-loops` and `for-loops`; `predeclared` takes `ignore`, `qualified-name` and `mode` (`declare`, `shadow`; an unknown value warns and means `shadow`); `reassign` takes `patterns`; `revive` takes `max-open-files`, `error-code`, `warning-code`, `severity`, `enable-all-rules`, `enable-default-rules`, `directives`, `confidence` and `rules` (`name`, `severity`, `disabled`, `exclude`, `arguments`); `rowserrcheck` takes `packages`; `staticcheck` takes `initialisms`, `dot-import-whitelist` and `http-status-code-whitelist`, and its presence stops the checks reading `staticcheck.conf`; `tagalign` takes `align`, `sort`, `order` and `strict`; `testifylint` takes `enable-all`, `disable-all`, `enable`, `disable` and the groups `bool-compare`, `expected-actual`, `formatter`, `go-require`, `require-error` and `suite-extra-assert-call`; `thelper` takes `test`, `benchmark`, `tb` and `fuzz`, each with `first`, `name` and `begin`; `unconvert` takes `fast-math` and `safe`; `unparam` takes `check-exported`; `unused` takes `field-writes-are-uses`, `post-statements-are-reads`, `exported-fields-are-used`, `parameters-are-used`, `local-variables-are-used` and `generated-is-used`; `usestdlibvars` takes each of its golangci-lint keys (`http-method`, `http-status-code`, `time-date-month`, ... `constant-kind`); `usetesting` takes `os-create-temp`, `os-mkdir-temp`, `os-setenv`, `os-temp-dir`, `os-chdir`, `context-background` and `context-todo`; `whitespace` takes `multi-if` and `multi-func`; `wsl` takes its fourteen keys (`allow-assign-and-anything`, ... `strict-append`), a list overriding its defaults item by item; Settings of a typed analyzer by name, with the keys of golangci-lint's `linters.settings` for that linter: `asasalint` takes `exclude` and `use-builtin-exclusions`; a go vet pass takes its own flags (`shadow` takes `strict`, `printf` takes `funcs`), from `linters.settings.govet.settings` An unknown key is an error; `vxlint migrate` and a `.golangci.yml` read directly fill it |
| `typed-engine` | Configurable: where the typed analyzers run, one of `auto` (the default), `inprocess`, `subprocess`, `daemon` or `off`; see [Where the typed engine runs](#where-the-typed-engine-runs). `-typed-engine` and `VXLINT_TYPED_ENGINE` beat it |
| `typed-executable` | Configurable: the path of the typed engine executable that `subprocess` and `daemon` start, relative to the folder of the file that sets it; see [Where the typed engine runs](#where-the-typed-engine-runs). `-typed-executable` and `VXLINT_TYPED_EXECUTABLE` beat it |

Unknown keys, unknown rule ids, unknown categories, unknown settings, an `extends` entry that is missing or loops, a level other than `off`, `warn` or `error`, an invalid glob, an invalid regular expression and an override without `files` are errors. Each is printed as `path:line: message`, and the run exits 2. `path` is the `-config` value as given, or the absolute path of the file that the search found.

A rule that is `off` at the top level still runs for the files where an override turns it on. A `warn` finding is printed with `warning:` after the position and does not fail the run.

## Categories

Every rule has one category. `categories` sets the level of all the rules in a category at once, and a rule's own entry under `rules` beats its category. The level of a rule for a file is, from lowest to highest precedence: the default (`error`, `off` for `nolint-unused`, `named-result`, `import-policy`, `file-header`, `decl-groups` and the `perf` rules), its category, its entry under `rules`, then each matching override in order. `categories` is not allowed in an override.

| Rule | Category | Why |
|---|---|---|
| `doc-comment` | `style` | How a comment is written changes no behavior |
| `adr-ref` | `pedantic` | A design-record id in a comment is a house policy that valid code can break |
| `clock-seam` | `suspicious` | A wall-clock read hides an input and makes code hard to test |
| `env-root` | `suspicious` | An environment read outside the composition root hides an input |
| `silent-skip` | `suspicious` | A skip with no reason hides a test that did not run |
| `layout` | `restriction` | It bans folder names and import directions the project chose not to use |
| `no-init` | `restriction` | It bans a language construct, `func init()` |
| `forbid-call` | `restriction` | It bans the calls you list, `fmt.Print*` and `context.Background` by default |
| `deny-import` | `restriction` | It bans the imports you list, mocks and second loggers by default |
| `named-result` | `style` | A named result is a style choice, off until you ask for it, as `nonamedreturns` is outside golangci-lint's default set |
| `import-policy` | `restriction` | It bans the imports the allow and deny lists of a policy refuse; off until a file or `-rules` turns it on, as golangci-lint leaves `depguard` out of its default set |
| `file-header` | `style` | A header template is a project convention, off until you give one, as `goheader` is outside golangci-lint's default set |
| `nolint-unused` | `pedantic` | A stale directive is harmless, so it is off until you ask for it |
| `blank-assign` | `pedantic` | Throwing most results of a call away hides what the call returns; off until a file or `-rules` turns it on, as golangci-lint leaves `dogsled` out of its default set |
| `decl-groups` | `style` | How a project groups its top-level declarations is a choice of its own; off until a file or `-rules` turns it on, as golangci-lint leaves `grouper` out of its default set |
| `max-line-length` | `pedantic` | A long line is valid code that is harder to read and review; off until a file or `-rules` turns it on, as golangci-lint leaves `lll` out of its default set |
| `slice-remove-in-loop` | `perf` | One removal per iteration copies the tail of the slice each time: quadratic |
| `regexp-on-hot-path` | `perf` | A regular expression compiled per iteration, or matched in a function the profile names hot |
| `fmt-on-hot-path` | `perf` | `fmt` formatting a loop repeats for nothing, or any `fmt` call in a function the profile names hot |

The categories are `correctness` (code that is wrong), `suspicious` (code that is probably wrong or hides an input), `style`, `perf`, `restriction` (a construct the project bans) and `pedantic` (strict checks that can flag valid code). No rule is in `correctness` yet. The `perf` rules, `max-line-length`, `blank-assign` and `import-policy` are off by default, even with no config: they matter on a path that runs often, and a file turns them on with `categories: {perf: warn}` or a rule entry.

```yaml
categories: {restriction: warn, pedantic: off}
rules: {no-init: error}
```

## Extends

`extends` is a list merged in order, so a later entry wins over an earlier one and the file itself wins over all of them. An entry is a path relative to the file that names it, or a built-in preset. Extended files can extend others.

| Key | How it merges |
|---|---|
| `rules`, `categories` | Key by key: the later level wins |
| `options` | Option by option: a list you give replaces the list it names, the other options stay |
| `overrides` | The lists are joined in order, so the child's overrides are checked last and win |
| `exclude`, `exclude-regexp`, `exclusions` | The lists are joined |
| `full-parse` | The last file that sets it wins |
| `uniq-by-line` | The last file that sets it wins |
| `max-same-issues` | The last file that sets it wins |
| `max-issues-per-linter` | The last file that sets it wins |
| `build-tags` | The last file that sets it wins |
| `cache` | The last file that sets it wins |
| `settings` | Key by key |

Globs of every file are relative to the folder of the config that `vxlint` loaded, not to the folder of the extended file. A missing file, an absolute path, an unknown preset and a cycle are errors reported at the `extends` line, as in `.vxlint.yml:2: extends "./base.yml": file not found`.

`vxc:recommended` turns on the rules that point at a likely problem and leaves the policy rules for you to choose:

```yaml
categories:
  correctness: error
  suspicious: error
  style: warn
  perf: warn
  restriction: off
  pedantic: off
```

That is `clock-seam`, `env-root` and `silent-skip` at `error`, `doc-comment` and the `perf` rules at `warn`; `layout`, `no-init`, `forbid-call`, `deny-import`, `adr-ref`, `blank-assign`, `named-result` and `nolint-unused` are off, as are `max-line-length`, `import-policy`, `file-header` and `decl-groups`. With no config at all, every rule except `nolint-unused`, `max-line-length`, `blank-assign`, `named-result`, `import-policy`, `file-header`, `decl-groups` and the `perf` rules is at `error`, as before.

## Overrides

`overrides` give a different level or different options to the files their globs match. `options` has the same shape as the top-level `options` and is merged over it key by key, in order, for each matching override, so a list replaces the list it names and the other options of the rule keep the file's value:

```yaml
options:
  forbid-call: {exclude-dirs: [app, cmd]}
overrides:
  - files: ["tools/**"]
    rules: {forbid-call: warn}
    options:
      forbid-call: {exclude-dirs: [app, cmd, tools]}
```

## Settings

`settings` holds values that rules can read, validated against the schema, so a misspelled key or a wrong type is an error. Settings merge key by key across `extends`.

| Setting | Type | Meaning |
|---|---|---|
| `module-prefixes` | list of strings | Module path prefixes that count as this project's own code. No rule reads it yet |

## Globs

Globs are slash paths relative to the folder of the config file. `*`, `?` and `[...]` work as in `path.Match` inside one folder, and `**` spans any number of folders. A glob with no slash, such as `*.pb.go`, matches the base name at any depth.

## Options

| Rule | Option | Default |
|---|---|---|
| `clock-seam`, `env-root` | `allow-dirs`: top-level folders where the call is allowed, besides main packages, tests and test kits | `[app, cmd]` |
| `layout` | `forbidden-folders`: folder names outside the layout. The import directions between layers are fixed | `domain, ports, application, adapters, adapter, bootstrap, infrastructure, infra, usecase, usecases, pkg, util, utils, common, helpers, shared, lib` |
| `forbid-call` | `patterns`: list of `{match, message}`; `match` is a regular expression tested on the qualified name such as `fmt.Println` | `^fmt\.Print.*$` and `^context\.(Background\|TODO)$` |
| `forbid-call` | `exclude-dirs`, `exclude-files`: folders and file base names where the calls are allowed; generated files always are, and test files are checked unless `tests: false` | `[app, cmd]`, `[main.go]` |
| `regexp-on-hot-path`, `fmt-on-hot-path` | `hot`: functions where every call of the kind is reported: `import/path` for a whole package, `import/path.Func` or `import/path.Type.Method`; function literals inside them count. Take the names from a CPU profile | `[]`: only loops are checked |
| `decl-groups` | `import-require-single-import`, `import-require-grouping`, `const-require-single-const`, `const-require-grouping`, `type-require-single-type`, `type-require-grouping`, `var-require-single-var`, `var-require-grouping`: booleans, `false` by default; a single check wants one top-level declaration of the kind per file, a grouping check wants every one in parentheses | all `false` |
| `blank-assign` | `max-blank-identifiers`: the most blank identifiers an assignment directly in a function body may hold; a negative value reports every such assignment | `2` |
| `nolint-unused` | `allow-unused`, `require-explanation`, `require-specific`: booleans, `false` by default, as in `linters.settings.nolintlint`. `allow-unused` stops the report of a directive that silences nothing; `require-explanation` reports a directive with no `// reason` and `require-specific` a bare directive or one that starts with `all`, in the wording of nolintlint. `allow-no-explanation`: linter names that may go without an explanation, written exactly as in the directive. A malformed directive gets neither finding | all `false`, `[]` |
| `named-result` | `report-error-in-defer`, `allow-unused-named-returns`: booleans, `false` by default, as in `linters.settings.nonamedreturns`. `report-error-in-defer` also reports an error result that a deferred function literal reads and the function assigns; `allow-unused-named-returns` reports a result only when the body references it or a naked return fills it | `false`, `false` |
| `file-header` | `template`, `values`: the header text, one line per line, without comment markers, where `{{ NAME }}` is a value; `values.const` names matched as literal text and `values.regexp` names searched in the header as regular expressions. `{{ YEAR }}`, `{{ YEAR-RANGE }}`, `{{ MOD-YEAR }}` (year of the file's modification time) and `{{ MOD-YEAR-RANGE }}` are built in. With no template nothing is checked | no template |
| `deny-import` | `lists`: list of `{name, files, skip-dirs, deny}`; `files` is `tests`, `sources` or `all`; `deny` is a list of `{pkg, message}` where `pkg` is an import path prefix, exact when it ends in `$` | `no-mocks` (tests) and `one-logger` (skips `cmd`) |
| `max-line-length` | `line-length`: the longest line allowed, in characters; each rune counts one and each tab `tab-width`. A line starting with `//go:` or `import`, and an import block, are never reported | `120` |
| `max-line-length` | `tab-width`: what one tab counts, 0 or more, wherever it is in the line | `1` |
| `import-policy` | `policies`: map from a policy name to `{list-mode, files, allow, deny}`. `list-mode` is `original`, `strict` or `lax`; `files` is a list of `$all`, `$test`, `!` negations and globs matched against the absolute path of the file, with `${config-path}` and `${base-path}` replaced; `allow` is a list of import path prefixes, exact when they end in `$`, or `$gostd`; `deny` is a list of `{pkg, desc}`. An empty map holds the implicit policy `Main`, which allows only the standard library | none: the rule does nothing |
| `import-policy` | `relative-path-mode`: what `${base-path}` is: `cfg` the folder of the configuration, `gomod` the folder of the file's `go.mod`, `wd` the run folder, `gitroot` the root of the git repository | `cfg` |

The default `deny-import` lists, written as a config:

```yaml
options:
  deny-import:
    lists:
      - name: no-mocks
        files: tests
        deny:
          - {pkg: github.com/golang/mock, message: write a hand fake}
          - {pkg: go.uber.org/mock, message: write a hand fake}
          - {pkg: github.com/stretchr/testify/mock, message: write a hand fake}
      - name: one-logger
        skip-dirs: [cmd]
        deny:
          - {pkg: log$, message: use log/slog}
          - {pkg: go.uber.org/zap, message: use log/slog}
          - {pkg: github.com/sirupsen/logrus, message: use log/slog}
          - {pkg: github.com/rs/zerolog, message: use log/slog}
```

## Migrating

`vxlint migrate [dir]` reads the configuration of other Go linters and prints the `.vxlint.yml` that reproduces what vxlint supports, with a report. It only reads configs: it never edits or deletes them, and it does not touch scripts, CI or source.

```sh
vxlint migrate .                 # dry run: the report and the proposed file
vxlint migrate -write .          # write .vxlint.yml next to the migrated config
vxlint migrate -write -force .   # replace an existing .vxlint.yml
vxlint migrate -format json .    # the same as one JSON object
vxlint migrate -write -vxc .     # write it as the lint: section of vxc.yml instead
vxc migrate -write .             # one vxc.yml from .vxlint.yml and .vxfmt.yml, or .golangci.yml
```

It looks in `dir` and in the module root, and in `.config/lint/` of each, for `.golangci.yml`, `.yaml`, `.toml` or `.json` (golangci-lint v1 and v2, told apart by `version`), `revive.toml` or `.revive.toml`, and `staticcheck.conf`. A golangci-lint config read directly (no `vxc.yml` or `.vxlint.yml`) makes the staticcheck checks ignore `staticcheck.conf`, as golangci-lint does, and take `initialisms`, `dot-import-whitelist` and `http-status-code-whitelist` from `linters.settings.staticcheck`. As in golangci-lint 2.15.0, when `checks`, `initialisms`, `dot-import-whitelist` and `http-status-code-whitelist` are all set the whole block is ignored and the default checks and settings run, and `checks: []` next to other settings runs no staticcheck check. It applies `linters.exclusions.generated` to the findings of the rules and the typed analyzers as golangci-lint 2.15.0 does: unset or `strict` drops the findings in a file with go/ast's `// Code generated ... DO NOT EDIT.` line, `lax` and any other value also those of a file whose comments up to the package clause contain `code generated`, `do not edit`, `autogenerated file` or `* generated by: swagger codegen `, judged at the position a `//line` directive names; a file that cannot be read or parsed there keeps every finding of the run, as in golangci-lint. `disable` drops nothing, and the rules check marked files too. `vxlint migrate` writes the mode as the `generated` key, any other value as `lax`; for a version 1 file it writes `issues.exclude-generated` (`lax` when unset), as `golangci-lint migrate` converts it, and a version 1 file read directly applies that mode too. A golangci config generated by the Versatile shared lint configuration is read as that shared config, with its `lint/golangci.local.yml` overlay. A syntax error or a wrong type in the config is reported as `file:line: message` and exits 3, as golangci-lint does. `run.go` is checked as golangci-lint checks it (`malformed version: abc`; a version newer than the Go that built vxlint is an error) and, at 1.22 or later, turns govet's `loopclosure` off, as golangci-lint does; with no `run.go`, `loopclosure` runs and reports only in files of a language version before 1.22.

| Source | vxlint | Mapping |
|---|---|---|
| `gochecknoinits` | `no-init` | Complete |
| `dogsled` | `blank-assign` | Complete: `max-blank-identifiers`, read as golangci-lint reads it (a quoted, hexadecimal or decimal number, a decimal truncated to an integer, `true` as 1, an empty string as 0, a value beyond int64 as the minimum int64, a negative value as always over); a value that is not a number is a configuration error |
| `lll` | `max-line-length` | Complete: `line-length` and `tab-width`, read as golangci-lint reads them (a quoted, hexadecimal or decimal number, a decimal truncated to an integer, `true` as 1, an empty string as 0, a value beyond int64 as the minimum int64); a value that is not a number, or a negative `tab-width`, is a configuration error |
| `grouper` | `decl-groups` | Complete: the eight `*-require-*` settings, read as golangci-lint reads a bool (`true`, `"t"`, `"1"` and a non-zero number are on, an empty string and `0` are off, a string `strconv.ParseBool` rejects is a configuration error) |
| `forbidigo` | `forbid-call` | `forbid` patterns and messages. Partial with `analyze-types` (the package is resolved by import name) or a `pkg` filter; the default patterns also name builtins that are not matched |
| `depguard` | `import-policy` | Complete: `rules` with `list-mode`, `files`, `allow` and `deny`, and `run.relative-path-mode`, decoded as golangci-lint decodes them (a name lower-cased, one string as a one-item list, numbers as strings, unknown keys ignored); a rule that is `{}` or null is dropped, and no rule at all is the implicit `Main` of golangci-lint 2.15.0 (only the standard library may be imported, in every file), in a version 1 file too. A version 1 file with a `packages` list is still read as `deny-import` lists |
| `staticcheck.conf` | none | Not migrated: keep running staticcheck. Its ST1000, ST1020, ST1021 and ST1022 never turn on `doc-comment`, which also reports long doc comments and every inline comment |
| `govet` | `typed:` copylocks, errorsas, lostcancel, nilness, printf, unusedresult | The analyzers vxlint runs, from `enable-all`, `disable-all`, `enable` and `disable` (the default set gives the five of `go vet`'s defaults); Partial unless `disable-all` enables only those |
| `staticcheck` | `typed: [staticcheck]`, or the listed SA checks | The SA checks of `checks` (default all); Partial in golangci-lint v2, whose staticcheck also runs the S, ST and QF checks |
| `nonamedreturns` | `named-result` | `report-error-in-defer` and `allow-unused-named-returns`, decoded as golangci-lint decodes a bool (a string `strconv.ParseBool` rejects is a configuration error). Type names in the message are resolved from the file alone |
| `goheader` | `file-header` | `template`, `template-path` (read when the configuration is read, relative to the run folder, with `${config-path}` and `${base-path}`, both the directory of the configuration file; written into the generated config as `template`) and `values.const`, `values.regexp`, decoded loosely as golangci-lint decodes strings (a number is its text, `true` is `1`, `null` drops the key) |
| `nolintlint` | `nolint-unused` | Complete: malformed and leading-space directives, unused ones (named, bare and `all`), `allow-unused`, `require-explanation`, `require-specific` and `allow-no-explanation`, decoded as golangci-lint decodes them (a bool as `"true"`, `1` or `{}`; a string or a number as a one-item list). A bare or `all` directive is called unused only when the run sees every enabled linter, so not when a delegated linter is enabled |
| Versatile shared lint config | `doc-comment`, `adr-ref`, `clock-seam`, `env-root`, `layout` | Complete; `errstring` and `noskipenv` have no rule |
| Severities | level `warn` or `error` | `severity.default` and `severity.rules` with `linters` |
| Exclusions | `exclude` and `overrides` | `exclusions.paths`, `exclude-dirs`, `exclude-files` and `run.skip-dirs` carry over unchanged as `exclude-regexp`, and every exclusion rule (`linters`, `path`, `path-except`, `text`, `source`), for typed and native linters alike, becomes an entry of `exclusions`; a rule golangci-lint rejects (fewer than two of `linters`, `path`/`path-except`, `text`, `source`, or `path` with `path-except`, or an expression that does not compile) is an error here too; `linters.exclusions.presets` (`comments`, `std-error-handling`, `common-false-positives`, `legacy`) adds the exclusion rules of each preset as golangci-lint 2.15.0 defines them, and an unknown preset is an error |

golangci-lint presets (`linters.presets`) do not map to vxlint categories, which group vxlint's own rules, so migrate keeps reading them as before and writes no `categories`. Every rule that is not migrated is written as `off`, so the file runs only what the old config ran. Anything else is listed as unsupported, mostly linters vxlint does not have: keep running the original tool for those. `issues.max-same-issues` and `issues.max-issues-per-linter` are written with golangci-lint's defaults (3 and 50) when unset, and `issues.new`, `new-from-rev`, `new-from-merge-base`, `new-from-patch` and `whole-files` as the keys of the same names. A version 1 file, migrated or read directly, keeps golangci-lint 1.64's default exclusions: unless `issues.exclude-use-default` is `false`, the exclusion rules of the presets `comments`, `common-false-positives`, `legacy` and `std-error-handling` are written, without the preset of an `EXC` id that `issues.include` names (`EXC0001` std-error-handling; `EXC0004`, `EXC0005`, `EXC0008`, `EXC0009` legacy; `EXC0006`, `EXC0007`, `EXC0010` common-false-positives; `EXC0011` to `EXC0015` comments), as `golangci-lint migrate` converts them. A settings key a hosted linter does not declare is dropped with a note and the linter keeps its other settings, as golangci-lint ignores such a key (`forbidigo`'s `forbid[].message`). In a version 1 file, `misspell`'s `ignore-words` is written as `ignore-rules` and the keys `golangci-lint migrate` drops (`errcheck`'s `ignore`, `unused`'s `check-exported` and `go`, `revive`'s `ignore-generated-header`, `gosec`'s `exclude-generated`, `exhaustive`'s `check-generated`, `unparam`'s `algo`) are dropped with a note; any other version 1 key the linter does not declare makes the linter partial, to be checked by hand. An `EXC` id in `issues.include` drops its whole preset, as `golangci-lint migrate` does, and `EXC0002` and `EXC0003` (golint) drop none. `typecheck` is not a linter: a version 1 file that enables it needs nothing, since vxlint reports type errors on every run, and a version 2 file that enables or disables it is a configuration error, as in golangci-lint 2.15.0. A `staticcheck` `checks` list with only negations (`["-SA1019"]`) runs no check in golangci-lint and in vxlint, and the report says so. The written file has mode 0644, as a file meant to be committed.

`vxc migrate` prints a summary on standard error: the files it read, the golangci-lint release vxc matches (2.15.0) and, when the `golangci-lint` on the `PATH` is another, that its findings differ from that release's, the linters and settings carried and the ones it does not carry, and the next commands. `vxc migrate -v` prints the same report as `vxlint migrate` instead, for the lint and the fmt sides. The proposed `vxc.yml` goes to standard output when that is not a terminal, or with `-v`. It then says what to do with the files it read: a per-tool file, or a `.golangci.yml` whose every linter, formatter and setting `vxc.yml` carries in full, can be deleted; a `.golangci.yml` with a linter, a formatter or a setting that `vxc.yml` does not carry, or carries only in part (an unsupported or partial item of the report, such as `musttag` or `issues.exclude`), must be kept, and golangci-lint must keep running it for those, which the message lists, with every source it read (`staticcheck.conf` too). `vxc migrate -strict` exits 3 and writes nothing in that case, also when nothing at all is migrated. The formatters of the `fmt:` section are not reported by `vxc lint` from `vxc.yml`: run `vxc fmt -check` in CI to check them, as the report says. A `.golangci.yml` that enables no formatter gets a `fmt:` section with `gofmt` and `simplify: false`, and none of its `formatters.settings`, since `golangci-lint fmt` then formats with go/format alone; its `formatters.exclusions` carry over. `vxc migrate` exits 0 done, 1 nothing to migrate, 2 an error, 3 `-strict` with coverage lost. `//nolint` comments need no change: vxlint reads them with the golangci-lint semantics. Exit codes: 0 done, 1 nothing to migrate, 2 an error, including an existing `.vxlint.yml` without `-force`.

## Coming from golangci-lint

The command lines of a golangci-lint CI job run unchanged: a leading `run` is accepted and does nothing, flags may come before or after the paths, and the golangci-lint names of the flags vxlint has map to its own. `run` is always read as the subcommand, as golangci-lint reads it: `vxlint run` lints the current folder, and a folder named `run` is linted with `vxlint ./run` or `vxlint run run`. Any other golangci-lint flag stops the run with one line and exit 2: `vxlint: flag --fix of golangci-lint is not supported; see` this table.

| golangci-lint command line | vxlint | Status |
|---|---|---|
| `golangci-lint run`, `run ./...`, `run .` | `vxlint` | Works as-is |
| `run ./pkg/...` | `vxlint ./pkg` | Works as-is |
| `run ./pkg` | `vxlint ./pkg` | Works, but lints the sub-folders of `pkg` too: vxlint is always recursive, golangci-lint lints only that package |
| `run ./... ./cmd/...` | `vxlint` | Works as-is: several paths are read as the one that holds the others |
| `run ./cmd/... ./pkg/...` | `vxlint ./cmd ./pkg` | Works as-is: both folders are linted in one run, and only findings under them are reported |
| `-c path`, `--config path` | `-config path` | Alias |
| `--no-config` | `-no-config` | Works as-is |
| `--timeout 5m` | `-timeout 5m` | Works as-is, exit 4 when exceeded |
| `--build-tags a,b` | `-tags a,b` | Alias; repeated, the lists add up |
| `-j 4`, `--concurrency 4`, `run.concurrency` | `-workers 4` | Alias; the findings never change with it |
| `-n`, `--new`, `--new-from-rev REV`, `--new-from-merge-base REV`, `--new-from-patch PATH`, `--whole-files` | the same names | Works as-is (`-n` is an alias of `-new`) |
| `--max-issues-per-linter`, `--max-same-issues`, `--uniq-by-line` | the same names | Works as-is |
| `-v`, `--verbose` | nothing | Alias: accepted, prints nothing more |
| `--fix` | `vxfmt -w` for the formatters | Not supported: vxlint never rewrites files |
| `-E`, `-D`, `--enable-only`, `--default`, `--fast-only` | `linters` of the `.golangci.yml`, or `-rules` and `-typed` | Not supported |
| `--out-format` (v1), `--output.json.path stdout`, other `--output.*` | `-format text`, `json`, `sarif` or `github` | Not supported |
| `--issues-exit-code`, `--tests`, `--path-prefix`, `--path-mode`, `--modules-download-mode` | the `run.` and `output.` keys of the same names in the `.golangci.yml`, which vxlint reads | Not supported as flags |
| `golangci-lint linters` | [linters-coverage.md](linters-coverage.md) | Not supported |
| `golangci-lint config verify` | `vxlint -explain-config`; a config error exits 3, as in golangci-lint | Not supported |
| `golangci-lint migrate`, `fmt` | `vxlint migrate` (writes a `.vxlint.yml`), `vxfmt` | Different commands |

## Memory

`memory:` sets the Go runtime's collector target and soft memory limit of vxlint and vxfmt, at the top level of `vxc.yml` for both and under `lint:` or `fmt:` (or in `.vxlint.yml`, `.vxfmt.yml`) for one tool:

```yaml
memory:
  gc_percent: 200
  limit: 2GiB
lint:
  memory:
    limit: 4GiB
```

| Key | Means | Default |
|---|---|---|
| `gc_percent` | The collector target, as `GOGC`: how far the heap may grow over the live heap before a collection. A positive integer; the collector cannot be turned off (measured: 2.6x the RSS on kubernetes and a slower run). | `400` for vxlint and vxfmt; vxlint's typed analyzers run between `100` and `400`, re-chosen after every collection so the heap goal stays near a quarter of the soft limit (at most 2.5 GiB), unless you set one |
| `limit` | A soft memory limit, as `GOMEMLIMIT`: bytes with an optional `B`, `KiB`, `MiB`, `GiB` or `TiB` suffix, `off`, or `auto`. | `auto` for vxlint: 0.75 of the smallest of the cgroup `memory.max` (v2) or `memory.limit_in_bytes` (v1) of the process and `MemAvailable` plus its RSS, `2GiB` when none is readable (non-Linux). vxfmt (not `vxfmt lsp`, which has none): `64MiB`, `128MiB` with goimports, or `auto` when that is smaller (measured on kubernetes with goimports: 148 MiB peak RSS against 454 MiB under `auto` alone, 50 collections against 35, the same CPU) |

Each setting is taken from the first source that has it, per key:

| Source | Example |
|---|---|
| The environment | `GOGC=100`, `GOMEMLIMIT=1GiB` |
| The tool's `memory:` key | `lint: {memory: {limit: 4GiB}}` |
| The top-level `memory:` of `vxc.yml` | `memory: {gc_percent: 200}` |
| The tool's default | the table above |

A `gc_percent` below 1 or a `limit` `GOMEMLIMIT` would not accept is an error with the file. vxtest's own `memory` key (under `test:`) is different: it budgets the test binaries it runs.

## Precedence

For the level of one rule on one file: default, then its category, then its entry under `rules`, then each matching override in order. `extends` is resolved first, so all of these already hold the merged values.

`-rules a,b` runs exactly the named rules, even when the file turns one off at the top level; the levels, the overrides and the options of the file still apply. A file-level `off` in an override still silences the rule for those files. `nolint-unused` is set only by the file.

## nolint directives

`vxlint` reads `//nolint` comments with the semantics of golangci-lint, with no configuration.

| Form | Effect |
|---|---|
| `x() //nolint` | Silences every rule on that line |
| `x() //nolint:rule1,rule2` | Silences those rules on that line. `all` means every rule |
| `//nolint:rule` on its own line | Silences its comment block and, in full, whatever starts on the line after the block at the column of the block: a declaration, a statement, a field, or an expression such as an element of a literal or an argument on its own line |
| `//nolint:rule` followed by `}` or by a line at another indentation | Silences its comment block only: nothing starts at its column on the next line |
| `func f() { //nolint:rule` | On the first line of a declaration, silences that line only: golangci-lint does not extend a trailing directive to the body |
| `//nolint:rule` before the `package` clause | Silences the rule from the first line of that comment block to the end of the last declaration |

A trailing explanation is allowed: `//nolint:forbidigo // reason`. The names are vxlint rule ids, and the golangci-lint linter names are mapped: `gochecknoinits` is `no-init`, `forbidigo` is `forbid-call`, `depguard` is `deny-import` and `import-policy`, `lll` is `max-line-length`, `dogsled` is `blank-assign` and `grouper` is `decl-groups`. Names of other linters are ignored. Under a `vxc.yml` or `.vxlint.yml`, vxlint reads both kinds of name. When a `.golangci.yml` drives the run, only golangci-lint linter names count, as in golangci-lint 2.15.0: `//nolint:no-init`, like any name golangci-lint does not know (`//nolint:printf`, `//nolint:S1003`), silences nothing, so the finding is kept, nolintlint never reports the name as unused, and a file with a finding adds the name to `level=warning msg="[runner/nolint_filter] Found unknown linters in //nolint directives: no-init"` on standard error. Write golangci-lint linter names (`//nolint:gochecknoinits`) in a project that runs both. A directive on a statement inside a function silences only that statement, not the declaration.

`doc-comment` already treats `//nolint:rule` as a directive, not as documentation text.

### Unused directives

`rules: {nolint-unused: warn}` is `nolintlint`: it reports a `//nolint` comment that is malformed, one written with blanks after the slashes, and one that silences nothing, in nolintlint's wording (``directive `//nolint:x` is unused for linter "x"``), once per unused linter name. A named directive is judged only for a linter that ran in the run (a vxlint rule, a typed analyzer or `typecheck`). A bare `//nolint` or `//nolint:all` is reported as unused only when the run sees every linter it enables, that is when a `.golangci.yml` is read and none of its linters is delegated to golangci-lint; otherwise vxlint cannot see what it silences and never reports it. It is off by default.

`options: {nolint-unused: {require-specific: true, require-explanation: true}}` also reports a bare or `all` directive and a directive with no explanation, whether or not the rule it names ran; a `.golangci.yml` read directly and `vxlint migrate` fill the options from `linters.settings.nolintlint`, with the values read as golangci-lint reads them (`"true"`, `1`, `{}`, a string as a one-element list).

## Result cache

`vxlint` keeps the findings of every file it lints in `lint/` of the vxc cache: `vxc` under the user cache directory (`$XDG_CACHE_HOME`, else `~/.cache` on Linux; `~/Library/Caches` on macOS), or the folder `-cache-dir` names. The typed analyzers keep theirs in `typed/` of the same folder. A later run over a file whose findings cannot have changed replays them instead of parsing, so a run where nothing changed costs the folder walk and one `stat` per file. The output is byte-identical with and without the cache.

A file's entry is keyed by:

- the hash of its bytes (XXH3, 128 bits) and its path;
- the `vxlint` binary (the hash of the executable, so a rebuild or an upgrade invalidates every entry);
- the effective configuration for that file: the level of each running rule and of `nolint-unused` after categories, extends and overrides, and the rule options after the overrides that match it;
- the rules that run, the shared settings, the folder of the config file, the module root and path, the build context (GOOS, GOARCH, cgo, the build tags and the toolchain's release tags), `-full-parse` and the working directory.

So editing one file lints that file again; an override for one glob lints only the files it matches; a new `vxlint`, a new `-tags` or `-rules`, or a top-level option lints every file. The `//nolint` processing is part of the entry. A package-scoped finding (the `layout` folder finding) is cached with the file that reported it and kept once per package after the run, so adding or removing a file of the package moves it as an uncached run would.

To avoid reading unchanged files, an index per linted folder records each file's device, inode, size, and modification and change times next to its hash. The hash is taken from the index only when all five match and the file had not changed in the two seconds before the index was written; otherwise the file is read and hashed, and the hash decides. A `touch` without a change is a hit; an edit that keeps the size and restores the modification time is seen through the change time. The recorded stat is the one of the open file the bytes were read from, taken before and after the read, so a file swapped or rewritten while it is read is never trusted. On FUSE file systems (SSHFS among them), SquashFS, EROFS and ISO 9660 the change time follows the modification time, so there the stat is never trusted and every file is read and hashed.

- `-no-cache` or `cache: false` in `.vxlint.yml` reads and writes nothing, for the syntax rules and the typed analyzers.
- `vxlint cache stats [-cache-dir dir] [-format text|json]` prints the folder and, for `lint`, `typed` and `typed-deps`, the number of entries, indexes and bytes; `vxlint cache clean` removes the three folders. The typed cache has two tiers: `typed-deps` keeps the packages of the standard library, the module cache and the module's `vendor/` folder (a vendored package is keyed by its file contents, so a hand edit is a miss), and `typed` keeps the project's own. `vxlint cache clean -results` removes `lint` and `typed` only, as a warm Go build cache keeps compiled dependencies while a linter's results are cleaned. To lint a folder named `cache`, write `vxlint ./cache`.
- The store holds at most 1 GiB; past it, the least recently used files are removed down to three quarters, at most once an hour.
- Every file is written to a temporary name and renamed, so concurrent runs share the store. A corrupt or truncated entry or index is ignored and written again. A cache folder that cannot be created or written runs without the cache, with a warning on stderr.
- Files with findings are also stored by key, where a run over another folder or with other settings finds them; files without findings live only in the index of the folder.

The summary line on stderr ends with `cached=N`, the files whose findings were replayed.

## Typed analyzers

`-typed a,b` (or `typed: [a, b]`) runs `go/analysis` analyzers on packages type-checked by the Tier T engine, next to the syntax rules. A name is an analyzer or a group: `govet` (the 36 go vet passes golangci-lint's `govet` runs by default), `staticcheck` (golangci-lint's default staticcheck checks: every SA, S, ST and QF check but ST1000, ST1003, ST1016, ST1020, ST1021 and ST1022) and `versatile` (`errstring` and `noskipenv`). Every one of the 46 passes golangci-lint's `govet` can enable, `nilness`, `shadow` and `fieldalignment` among them, runs by its own name. These and the other golangci-lint linters below run under their golangci-lint names, each a group of one, so a `.golangci.yml` that enables them runs them. `-typed all` runs every one, `-typed none` none; `-rules none` with `-typed` runs only the typed analyzers.

| Analyzer | From | Reports | Only in packages that import |
|---|---|---|---|
| `copylocks` | `golang.org/x/tools` (BSD-3-Clause), as in `go vet` and golangci-lint `govet` | Locks passed or copied by value | |
| `errorsas` | same | A second argument to `errors.As` that is not a pointer to an interface or an error type | `errors` |
| `lostcancel` | same | A cancel function from `context.WithCancel` and friends that is not called on every path | `context` |
| `nilness` | same | Nil dereferences and tautological nil comparisons, on SSA | |
| `printf` | same | Format strings that do not match their arguments, through wrappers in any package | |
| `unusedresult` | same | Calls such as `fmt.Sprintf` whose result is dropped | |
| `errstring` | go-lint (`vlint`, MIT), ported | An error matched by its message text (`err.Error() ==`, `switch`, `strings.Contains`) in non-test code | |
| `noskipenv` | same | A test skip not guarded by `testing.Short`, a `*_SKIP_*` variable or a platform check | `testing` |
| `errcheck` | `github.com/kisielk/errcheck` v1.30.0 (MIT), vxc's own port of its checker (`lint/typed/native/errcheck`, see NOTICE); by default blank assignments and type assertions are not checked and the default excluded symbols are skipped, as in golangci-lint; `typed-options` takes its golangci-lint settings | A call whose error result is dropped, worded as golangci-lint words it | |
| `ineffassign` | `github.com/gordonklaus/ineffassign` v0.2.0 (MIT), unmodified | An assignment whose value is never read | |
| `unused` | staticcheck's `U1000` graph, `honnef.co/go/tools` v0.8.2 (MIT), with golangci-lint's defaults; `typed-options` takes its golangci-lint settings | An unused constant, variable, function, type or field, as `func f is unused` | |
| `misspell`, `unconvert`, `unparam` | `github.com/golangci/misspell` (MIT) and `github.com/golangci/unconvert` (BSD-3-Clause) at golangci-lint 2.15.0's pins, run through their library entry points, and `mvdan.cc/unparam` (BSD-3-Clause), vxc's own port of it (`lint/typed/native/unparam`, see NOTICE), all with golangci-lint's settings | A misspelled word anywhere in the file (`` `x` is a misspelling of `y` ``; comments only with `mode: restricted`); an unnecessary conversion (`unnecessary conversion`); a parameter or result that is unused or always the same | |
| `revive`, `gocritic`, `gosec`, `modernize`, `errorlint`, `usestdlibvars`, `forbidigo`, `nakedret`, `copyloopvar`, `whitespace` | `github.com/mgechev/revive` v1.17.1 (MIT), `github.com/go-critic/go-critic` v0.15.0 (MIT), `github.com/securego/gosec/v2` v2.29.0 (Apache-2.0), `golang.org/x/tools` modernize suite (BSD-3-Clause), `codeberg.org/polyfloyd/go-errorlint` v1.9.0 (MIT), `github.com/sashamelentyev/usestdlibvars` v1.29.0 (MIT), `github.com/ashanbrown/forbidigo/v2` v2.3.1 (Apache-2.0), `github.com/alexkohler/nakedret/v2` v2.0.6 (MIT), `github.com/karamaru-alpha/copyloopvar` v1.2.2 (MIT) and `github.com/ultraware/whitespace` v0.2.0 (MIT), at golangci-lint 2.15.0's pins (revive links `github.com/hashicorp/go-version` v1.9.0, MPL-2.0, unmodified, see NOTICE), run through their library entry points with every golangci-lint setting | What the golangci-lint linter of the same name reports, in its words: `rule: text` for revive, `checker: text` for gocritic, `G104: text` for gosec, `analyzer: text` for modernize | |
| `asasalint`, `bidichk`, `contextcheck`, `dupl`, `errchkjson`, `exhaustive`, `fatcontext`, `gocheckcompilerdirectives`, `goconst`, `gocyclo`, `godot`, `importas`, `intrange`, `makezero`, `mirror`, `nilnil`, `noctx`, `perfsprint`, `prealloc`, `predeclared`, `reassign`, `rowserrcheck`, `sqlclosecheck`, `testifylint`, `thelper`, `tparallel`, `usetesting` | the upstream module golangci-lint 2.15.0 pins for each (MIT, BSD-3-Clause or Apache-2.0), run through its analyzer or library entry point with every golangci-lint setting; `importas` runs a copy of its check with the configuration per analyzer (see NOTICE) | What the golangci-lint linter of the same name reports, in its words; `dupl` and `goconst` name the other copy relative to the working directory | |
| `asciicheck`, `bodyclose`, `containedctx`, `durationcheck`, `errname`, `goprintffuncname`, `nilerr`, `nosprintfhostport` | the upstream analyzer golangci-lint 2.15.0 pins for each (MIT or Apache-2.0), unmodified; none has settings in golangci-lint | What the golangci-lint linter of the same name reports, in its words | |
| `gosmopolitan` | vxc's own analyzer (`lint/rules/nonlatinliteral`), written from the black-box specification of golangci-lint 2.15.0's `gosmopolitan` (GPL-3.0, no code taken); `typed-options` takes its golangci-lint settings | A string literal with a rune of a watched script (`string literal contains rune in Han script`, at that rune, escapes not decoded) and a use of `time.Local` (`usage of time.Local`) | |
| `wastedassign` | `github.com/sanposhiho/wastedassign/v2` v2.1.0 (MIT), vxc's own port of it (`lint/typed/native/wastedassign`, see NOTICE); no settings in golangci-lint | What the golangci-lint linter of the same name reports, in its words | |
| `SA1000` … `SA9010`, `S1000` …, `ST1000` …, `QF1001` … | staticcheck, `honnef.co/go/tools` v0.8.2 (MIT); the checks are unmodified, and builds from this repository build each check's documentation faster at startup (`tools/staticcheck-init-docs.patch`, same text), `unused` is faster on packages with many exported objects (`tools/staticcheck-unused-encoder.patch`, same findings), and the deprecated, purity and nilness facts are asked for one object at a time (`tools/staticcheck-facts-on-demand.patch`, same findings) | The SA (correctness), S (simple), ST (style) and QF (quick fix) checks of staticcheck 2026.2.2; ST checks read their settings from `staticcheck.conf`, as staticcheck does, or from `linters.settings.staticcheck` when a `.golangci.yml` is read directly | |
| the other go vet passes (`appends`, `assign`, `atomic`, `bools`, ... `waitgroup`, `shadow`, `fieldalignment`) | `golang.org/x/tools` (BSD-3-Clause), unmodified | What `go vet` and golangci-lint's `govet` report for that pass | |

The `parity` tests check, on cobra, etcd and prometheus with seeded violations, that the findings are the same position and message as:

- the six `govet` analyzers: golangci-lint 2.15.0 with `govet` and only those analyzers; and `go vet -copylocks -errorsas -lostcancel -printf -unusedresult` for the five that `go vet` has (`nilness` is not in `go vet`);
- the SA checks: `staticcheck -checks 'SA*'` (2026.2.2) and golangci-lint 2.15.0 with `staticcheck` and `checks: ["SA*"]`;
- `errstring` and `noskipenv`: `vlint -errstring -noskipenv`.

Test files are analysed, as these tools do by default; positions follow `//line` directives, as `go vet` does. A finding of a go vet pass or a staticcheck check is reported as golangci-lint reports it: under the linter `govet` or `staticcheck`, with the pass or check name before the message (`printf: fmt.Printf format %d has arg "x" of wrong type string`, `QF1012: Use fmt.Fprintf(...) instead of WriteString(fmt.Sprintf(...))`), so `-format json` and SARIF name the same linter golangci-lint does. `//nolint:govet` silences the go vet passes and `//nolint:staticcheck` the staticcheck checks, as in golangci-lint. golangci-lint trims trailing spaces (a few `SA1019` deprecation texts end in one), so the comparison with it ignores trailing whitespace. Staticcheck's own `//lint:ignore` directives are not read yet.

### Cache

Results are kept in `typed/` of the vxc cache (`vxc` under the user cache directory: `$XDG_CACHE_HOME` or `~/.cache` on Linux, `~/Library/Caches` on macOS, `%LocalAppData%` on Windows; or the folder `-cache-dir` names). `-no-cache` and `cache: false` neither read nor write it. Entries are keyed by the content of the files, the Go version, `GOOS`, `GOARCH`, `CGO_ENABLED`, `GOFLAGS`, the build tags, the analyzers and the vxlint build, never by modification times, so a stale entry cannot be read; any of them changing is a miss. Nothing is evicted yet: delete the folder, or run `vxlint cache clean`, to reclaim the space (about 90 MB for prometheus with the six `govet` analyzers).

### Where the typed engine runs

Where the typed analyzers run is configurable, and every placement reports the same findings. Choose it with `typed-engine` in `.vxlint.yml`, the `VXLINT_TYPED_ENGINE` environment variable or the `-typed-engine` flag; the flag beats the variable, which beats the file.

| `typed-engine` | Where the typed analyzers run |
|---|---|
| `auto` (default) | `inprocess` when the binary links the typed engine, `subprocess` when it does not |
| `inprocess` | In the vxlint process, next to the syntax rules: one process and no transfer. A syntax-only vxlint refuses it (exit 2) |
| `subprocess` | In a separate typed engine process started for the run, which receives the request on standard input and answers on standard output |
| `daemon` | In a background daemon that keeps the typed cache in memory between runs: the first run starts it, it stops after 15 minutes without a request (`vxlint daemon -idle` changes that), and `vxlint daemon -stop` stops it. When no daemon can start, the run continues in the process (or in a subprocess, for a syntax-only vxlint) with a warning. `-daemon` is the same as `-typed-engine daemon` |
| `off` | Nowhere: the typed analyzers the config or `-typed` names are not run, and stderr says how many were skipped |

Five binaries carry vxlint; each links the typed engine or not, and `auto` follows:

| Binary | Install | Links the typed engine | `auto` means |
|---|---|---|---|
| `vxlint` | `go install github.com/versatile-sh/vxc/lint/cmd/vxlint@latest` | yes | `inprocess` |
| `vxc` (`vxc lint`) | `go install vxc.versatile.sh/cmd/vxc@latest` | no: it starts faster, and runs the typed analyzers in `vxc-typed` | `subprocess` |
| `vxc-typed` | `go install vxc.versatile.sh/cmd/vxc/vxc-typed@latest` | yes: the typed engine `vxc` starts, and a full vxlint itself | `inprocess` |
| syntax-only `vxlint` | `go install github.com/versatile-sh/vxc/lint/cmd/lean/vxlint@latest` | no: it starts faster, and runs the typed analyzers in `vxlint-typed` | `subprocess` |
| `vxlint-typed` | `go install github.com/versatile-sh/vxc/lint/cmd/vxlint-typed@latest` | yes: the typed engine a syntax-only vxlint starts, and a full vxlint itself | `inprocess` |

The typed engine executable that `subprocess` and `daemon` start is also configurable: `typed-executable` in `.vxlint.yml` (relative to the folder of the file that sets it), `VXLINT_TYPED_EXECUTABLE` or `-typed-executable`, in the same order of precedence. Without one, a binary that links the engine starts itself (`vxlint typed-worker`); a syntax-only vxlint starts `vxlint-typed` and `vxc` starts `vxc-typed`, each next to its own executable, else on `PATH`, and exits 2 naming the places it tried and the install command when there is none. The engine refuses a request from a vxlint of another release, so install both from the same version.

`-remote-cache URL` shares the typed cache between machines: a run reads the local cache, then the remote, and writes both. `http://host:port/prefix` talks to `vxlint cache-server -addr host:port -dir path` or any server that answers GET and PUT of `<prefix>/<key>`, and sends `VXC_CACHE_TOKEN` as a bearer token when it is set; `s3://bucket/prefix` uses S3 or a compatible store with `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN` (temporary credentials, such as those a CI gets through OIDC), `AWS_REGION` and `AWS_ENDPOINT_URL`. `-remote-cache-readonly`, or `VXC_CACHE_READONLY=1`, reads the remote and never writes it. An unreachable remote is a warning and the run goes on with the local cache. Entries of the linted module are keyed by its absolute path, so checkouts share them only at the same path (CI runners usually are); dependencies and the standard library are shared across paths.

What the remote cache trusts: a run takes the findings of an entry it reads as they are, so whoever can write the store decides what other runs report, and an entry that says "no findings" hides real findings on every runner that reads it. The key is a hash of the inputs, computed by the writer, and each entry carries a SHA-256 of its bytes, also computed by the writer: together they catch an entry corrupted in storage or in transit, not an entry a writer made up. The protection is who may write. `vxlint cache-server` serves plain HTTP; with `VXC_CACHE_TOKEN` set it answers only requests that carry the same token (GET and PUT, `Authorization: Bearer`, the scheme in any case, compared in constant time) and every other request gets 401. Without a token it listens only on a loopback address (a literal one, or a name such as `localhost` whose every address is loopback), and refuses to start on any other unless `-insecure` is given. A client that would send `VXC_CACHE_TOKEN` over plain `http://` to a host that is not loopback warns once on standard error.

Recommended setup for CI:

- Only runs you trust write: the main branch, after merge. Pull-request runs, and above all runs of forks, read only: `-remote-cache-readonly` (or `VXC_CACHE_READONLY=1`) and, on S3, credentials that can only read.
- With `vxlint cache-server`: set `VXC_CACHE_TOKEN` on the server and on every client, keep the token in the CI's secret store, and put TLS in front with a reverse proxy (`-addr 127.0.0.1:7878` behind it), so the token never crosses the network in clear text. One token reads and writes, so pull-request runs that must not write also need `-remote-cache-readonly`; to enforce it on the server side, let the proxy allow PUT only to the main-branch credential.
- With S3: give the main branch a role that can put objects under the prefix, and pull requests a role that can only get them; `AWS_SESSION_TOKEN` carries the temporary credentials of either.

`-loader kit` (the default) lists packages with vxc's own loader and falls back to `go list` for GOPATH mode, the `all`, `std` and `cmd` patterns and any package that fails to load; `-loader go-list` always runs `go list`. Both give the same package graph.

`-typed-off` switches engine optimisations off for measurement (`signature-deps`, `cutoff`, `prefilter`, `critical-path`, `printf-scan`, `scoped-facts`, `shared-imports`, `export-data`, `list-cache`, `memory-budget`, `native`, `vendor-deps`); the findings do not change. `native` runs every ported staticcheck check and linter (`errcheck`, `unparam` and `wastedassign`) on its hosted upstream analyzer instead of vxc's own port of it, and `native:<check>` (as in `native:S1038`, `native:errcheck`, `native:unparam` or `native:wastedassign`) does so for one of them; a ported linter reads the same settings as its hosted analyzer.

Memory: packages are checked in parallel only while the source they hold in memory, counted after dependency bodies are skipped, stays under a 1024th of the soft memory limit (`memory.limit`), at least 4 MiB (a package larger than that runs alone), and the typed tier runs the garbage collector at its default target instead of the 400 percent the syntax tier uses. On prometheus with the SA checks this keeps the peak at about 2.5 GB at 4 cores.

### Limits

- A linted package with cgo files (`import "C"`) is checked through the cgo preprocessor, as `go vet` and golangci-lint check it: `go list -compiled` produces the Go files the compiler sees, and positions follow their `//line` directives back to the cgo sources. This needs a C compiler; without one the run stops with the cgo error (exit 2). Dependencies with cgo files are checked with a fake `C` package for their facts. Before a cgo package outside the standard library is preprocessed, the packages in its import graph that the compile check of compiler-sensitive packages builds anyway (the import graphs of the local packages with assembly, a `.syso` file or a gc-only directive such as `//go:linkname`) are built with `go list -export`: the Go build cache keys the generated cgo files on the archives of the imported packages, so the compile check later in the run keeps the key, and the next run reuses the generated files instead of running cgo and the C compiler again. A run without such a package builds nothing more. A `go build` or `go test` between two runs, or an edit to a package the cgo package depends on, still makes the next run preprocess it once more.
- A type error in a linted package, when the run has an analyzer golangci-lint loads types for, makes the whole run report only the `typecheck` findings (exit 1), at the position and with the text golangci-lint's `typecheck` prints. When several packages fail, the ones reported are those with the lowest import height (the longest chain of imports down to a package with none, standard library included) and every failing package tied with them, as golangci-lint 2.15.0 cancels the rest of the run after the first packages it fails to load; a broken import repeated in several files of a package is reported once, at the first file. golangci-lint's own choice is a race that can vary between runs ([divergence](../lint/DIVERGENCES.md#typecheck-package-race)). A package that imports one that fails to compile is reported at the import, with the compiler output of the failing package nested in the message (`could not import <path> (-: # <path>` and the compiler lines); the `invalid type` errors that follow from it are dropped. When every analyzer of the run is one golangci-lint runs in syntax mode, the type error is ignored and they lint the package, as golangci-lint does. Without `-typed` the syntax rules never type-check, so a file that parses but does not compile is linted as usual.
- A golangci-lint custom plugin (`linters.settings.custom`, such as `customlint` in the TypeScript repository) cannot run: vxc loads no plugins, and the run stops with exit 3 and a message that names the plugin. The linters of a config that uses one are outside the parity measurement. When golangci-lint is on PATH, vxc still delegates the plugin linter to it and passes its findings through: a binary built with `golangci-lint custom` or a build that loads `.so` goplugins runs the plugin, and only a golangci-lint exit 3 that names the plugin as not found becomes that message. golangci-lint 2.15.0 loads every `linters.settings.custom` entry, so it exits 3 even when the plugin is declared but not enabled; vxc is lenient there and ignores a plugin the config does not enable.
- A load error that `go list` reports with no position (several package names in one directory, a malformed `//go:build` line) is a `typecheck` finding at line 1 of the package's first Go file, exit 1, as golangci-lint 2.15.0 reports it: the text starts with `: ` and the working directory is dropped from it (`mix/a.go:1: : found packages a (a.go) and b (b.go) in mix`). When the package has no Go file to place it on (its only file has the malformed `//go:build` line), both print `typechecking error: <message>` on standard error and `0 issues.` on standard output, and exit 7. An error that has a position, such as a `//go:embed` of a missing directory, is a `typecheck` finding as the previous item says. A run whose analyzers all read syntax only (`gochecknoinits` alone), and a run of vxlint's own rules under a `.vxlint.yml` or `vxc.yml`, load no package: they report none of these errors and exit 0 (2 for the malformed `//go:build` line), where golangci-lint reports them and exits 1.
- The first run on a module type-checks every dependency once; for the `printf` and `lostcancel` (through `ctrlflow`) facts the bodies of the dependencies are checked too. Later runs read the cache.

## New code only

Four flags report only the findings on lines a change adds, with the semantics of golangci-lint's flags of the same names, so a team can adopt vxlint on a codebase with old findings and block only new ones. Use one at a time.

| Flag | Lines that count as new |
|---|---|
| `-new-from-rev rev` | Changed between `rev` and the working tree, staged or not, plus every line of an untracked file |
| `-new-from-merge-base rev` | As `-new-from-rev` from the merge base of `rev` and `HEAD`: what a pull request into `rev` adds |
| `-new-from-patch file` | Added by the unified patch in `file` (`git diff` output); untracked files do not count |
| `-new` | The unstaged and untracked changes; with none, the last commit (`HEAD~`). Staged-only changes are skipped, as in golangci-lint; in CI prefer `-new-from-rev HEAD~` |

`-whole-files` widens each of them to every line of a changed file. The keys of the same names in `.vxlint.yml` or the `lint:` section of `vxc.yml` set the filter when no flag does (see Keys). Paths in the patch are relative to the current directory, as `git diff --relative` writes them, and a renamed file counts only its changed lines, as git's rename detection reports them. Git runs in the current directory; outside a work tree only `-new-from-patch` works. The filter applies to the typed analyzers' findings too.

The syntax rules lint only the folders that hold a changed file, so a small change in a large module costs little: a syntax rule's finding can only land in the folder it checks, so the result is the full run filtered by line. The typed analyzers still check the whole module and are filtered afterwards. The filter agrees with golangci-lint's (golangci/revgrep v0.8.0) on every line of a corpus's last 100 commits (`mise run parity-diff`), with one known divergence listed in `lint/DIVERGENCES.md`.

## Output and exit codes

`-format` selects the output on standard output: `text` (the default, `file:line:col: message`), `json` (an array of `{file, line, col, rule, severity, message}`), `sarif` (SARIF 2.1.0, see below) or `github` (GitHub Actions annotations, `::error file=...,line=...,col=...,title=rule::message`). The totals go to standard error.

With a golangci-lint config read directly and no `-format`, the output is golangci-lint 2.15.0's, byte for byte: the `output.formats` it sets (text, json, tab, checkstyle, code-climate, junit-xml, teamcity, sarif) on `stdout`, `stderr` or a file (a relative path starts at the base path below, and missing folders are created), with `output.sort-order` and `show-stats`. Files are named from the base path that `run.relative-path-mode` sets: `cfg` the folder of the config (the default), `wd` the run folder, `gomod` the folder of the `go.mod`, `gitroot` the root of the git repository. `output.path-prefix` goes before that name, and `output.path-mode: abs` prints absolute paths instead. The `severity` section sets the severity of each finding as golangci-lint does: the first of `severity.rules` that matches gives its severity (by `linters`, `path` and `path-except` on the name from the base path, `text` and `source`, case sensitive in a version 2 config), `severity.default` applies when none does, and `@linter` keeps the linter's own. With `-format`, standard output carries that format and the files of `output.formats` are still written, with the same bytes, so the GitHub Action annotates and writes the reports the config asks for. Severity never changes the exit code of such a run: any finding exits 1, or `run.issues-exit-code`.

The SARIF log is ready for GitHub code scanning: the driver carries vxlint's version, each reported rule its summary, its page on the documentation site (`helpUri`), its level with no configuration and its category as a tag, and each result its `ruleIndex` and `partialFingerprints.primaryLocationLineHash`, computed as `github/codeql-action` computes it, so an alert keeps its identity across commits when the log is uploaded through the API instead of the action.

| Exit code | Meaning |
|---|---|
| 0 | No finding of severity `error` (warnings may exist); with a golangci-lint config read directly, no finding |
| 1 | At least one finding of severity `error`, or more warnings than `-max-warnings N` (when N is 0 or more), and no failure |
| 2 | A failure, whatever the findings: see below |
| 3 | An error in a golangci-lint config that vxlint reads (`.golangci.yml`, `.yaml`, `.toml`, `.json`), as golangci-lint 2.15.0 exits: see below; or a setting of a hosted linter that it refuses (`gocritic`, `forbidigo`), reported by the run itself |
| 4 | The run took longer than `-timeout` or the `run.timeout` of a golangci-lint config it reads, as golangci-lint 2.15.0 exits: nothing on stdout, `Timeout exceeded: try increasing it by passing --timeout option` on stderr, and the golangci-lint and `go` children of the run are killed with all their descendants on Linux and macOS; the default is no limit |
| 5 | No Go file to lint: none under the directory, or every one excluded by build constraints (see `-tags`), as golangci-lint 2.15.0 exits; with a golangci-lint config or with no config, standard error carries golangci-lint's line, ``level=error msg="Running error: context loading failed: no go files to analyze: running `go mod tidy` may solve the problem"`` |
| 7 | A `revive` setting that golangci-lint 2.15.0 refuses (an unknown rule, an argument a rule cannot read), as it exits; or a typed run with a load error that has no position in a package with no Go file to place it on, logged as `typechecking error: ...` on standard error with `0 issues.` on standard output |

A golangci-lint config read directly sets the status of a run with findings through `run.issues-exit-code`, as golangci-lint does: `0` exits 0 with the findings printed, any other value exits with it (the system keeps its low 8 bits, so `-1` gives 255), and the value decodes as golangci-lint 2.15.0 decodes it (`2.5` is 2, `true` 1, `false` and `""` 0, `"0x10"` 16). A value golangci-lint refuses (`abc`, `"2.5"`, a list) is a configuration error, exit 3. Delegated linters run with `--issues-exit-code=1`, so their findings merge under the same status. `vxlint migrate` lists a value other than 1 as unsupported: `vxc.yml` has no such setting.

A golangci-lint config read directly fails the run with exit 3, as golangci-lint 2.15.0 does, and prints golangci-lint's message with the file and line: YAML, TOML or JSON that does not parse, a value of the wrong type (`run.concurrency: abc`, `run.timeout: abc`, `linters: 5`), a `version` other than `2` (a config with no `version` is read as version 1, as `golangci-lint migrate` writes it), a value golangci-lint refuses (`run.modules-download-mode`, `run.relative-path-mode`, `output.sort-order`, `output.path-mode`, an unknown `linters.default`, a formatter in `linters.enable` or a linter in `formatters.enable`), an unknown linter in `linters.enable` (reported by the delegated golangci-lint), and a config file that cannot be read. A single value where golangci-lint expects a list (`enable: gochecknoinits`) is read as a one-item list, as golangci-lint reads it. A `.vxlint.yml` or `vxc.yml` error still exits 2.

A failure is reported on standard error with the file and line where there is one, and it wins over findings: the findings of the files that did load are still printed.

- A bad flag or argument, an unknown rule or format, a `-config` and `-no-config` together, or a path that does not exist.
- An invalid configuration: every problem is listed as `path:line: message`, and a `-config` file that is missing or unreadable is named.
- A file that cannot be read (a dangling or looping symlink, and with `-fail-unreadable` permission denied): `file:line:col: message`. An unreadable directory fails the run. A malformed `//go:build` line fails its file.
- A `go.mod` without a module directive, or a path under a `go.work` that is not inside a module. No Go file under the path, or every Go file excluded by build constraints, exits 5 (see the table).
- A typed run that cannot list its packages (a missing module), a cgo package that the cgo preprocessor cannot build, an unknown analyzer, lever or typed engine, a typed engine executable that cannot be found or is of another release, or `-typed-engine inprocess` in a syntax-only vxlint. A typed cache that cannot be written is only a warning.
- A write to standard output that fails, for example a full disk. A reader that closes the pipe ends the process with SIGPIPE, and an interrupt (SIGINT) ends it at once; both leave a non-zero status and print no partial findings.

A file that does not parse (or holds invalid UTF-8) is not a failure but a finding, as in golangci-lint 2.15.0: the run prints only the `typecheck` findings, on standard output, and exits 1. A run from a subfolder names them from the folder golangci-lint names files from (`run.relative-path-mode`, the folder of the config by default) when it reads a golangci-lint config. golangci-lint has no counterpart for the `.proto` rules, so their findings are still printed next to the `typecheck` findings.

What does not fail: a `//nolint` that names nothing (read as a bare directive), a byte order mark at the start of a file, nested modules, `testdata`, `vendor`, and files that start with `.` or `_` (all skipped). Positions of the syntax rules ignore `//line` directives, so a finding always names the real file and line; typed findings follow them, as golangci-lint does.
