# vxfmt

`vxfmt` runs gofmt (with `-s` and rewrite rules), gofumpt, goimports, swaggo, gci and golines in one process, in one pass over each file, in
parallel. Its output is byte-identical to the pinned reference tools run one after the other in golangci-lint's
order, and it never starts the `go` command.

| Reference | Pinned version |
|---|---|
| gofmt | Go 1.27.3 (`go/printer` of the toolchain vxfmt is built with, and `cmd/gofmt` vendored from it) |
| gofumpt | `mvdan.cc/gofumpt` v0.12.0 |
| goimports | `golang.org/x/tools` v0.53.0, `internal/imports` vendored |
| swaggo | `github.com/golangci/swaggoswag` at 77f2aca3143e (the fork golangci-lint 2.15.0 embeds, MIT), ported to `fmt/internal/swaggo`; its imports pass runs on the vendored goimports |
| gci | `github.com/daixiang0/gci` v0.14.0, with the toolchain's standard packages for its `standard` section |
| golines | `github.com/golangci/golines` v0.16.0 (the fork golangci-lint embeds), with its shortener vendored in `fmt/internal/golines` |

`vxfmt version` prints the pins. Build it with Go 1.27.3: `go/printer` decides gofmt's output, and another Go release
may print differently.

## Usage

```
vxfmt [flags] [path ...]
vxfmt lsp [flags]
vxfmt migrate [-write] [-force] [-vxc] [-format text|json] [dir]
vxfmt version
```

| Flag | Does |
|---|---|
| (none) | Print the formatted source of each file, as gofmt does |
| `-l` | List the files whose formatting differs |
| `-w` | Rewrite those files in place (in the same inode, as gofmt does, so every hard link to a file sees the new text; keeping their mode; a symbolic link named on the command line is followed, so its target is rewritten and the link stays; as gofmt does, a backup `<name>.<random>` is written beside the file first, the original is restored if the write fails, and the backup is removed on success); with `-l`, also list them |
| `-d` | Print a unified diff per file, in gofmt's format; `-l`, `-w` and `-d` combine as in gofmt, and the exit status is 1 when `-d` found a file to change |
| `-check` | List the files that differ and exit 1 when one does: the CI mode |
| `-config file` | Use this `.vxfmt.yml`, or the `fmt:` section of this `vxc.yml`, instead of the nearest one up from the current directory |
| `-no-config` | Ignore `vxc.yml` and any `.vxfmt.yml`: plain gofmt |
| `-explain-config` | Print the config file the run uses, and any it ignores, to stderr |
| `-enable a,b` | Run these formatters, replacing the config's list |
| `-s`, `-s=false` | Turn gofmt's simplification on or off, overriding `settings.gofmt.simplify` |
| `-local a,b` | Import path prefixes goimports puts after the other third-party imports, overriding `settings.goimports.local-prefixes`; both flags change a formatter that is enabled and enable nothing |
| `-no-cache`, `-cache-dir dir` | Skip the cache, or keep it in `dir` (default `$VXFMT_CACHE`, else the user cache directory) |
| `-workers n` | Parallel workers (default `GOMAXPROCS`) |
| `-stdin-filename name` | With no path, standard input stands for this file, for its module and its siblings |
| `-lines start:end` | Keep only the changes that touch these lines (1-based, inclusive): range formatting, for one file or standard input; the file is formatted whole and the other changes are dropped |
| `-token-check=false` | Turn off the token check, on by default (`settings.gofmt.token-check`): with only gofmt, or only gofumpt (after gofmt without rewrite rules), enabled, an already formatted file is proved with vxc_parser and vxc_printer before the go/printer pipeline; the output is the same, with about 45% fewer instructions on kubernetes ([results](benchmarks/results.md#vxfmt-token-check-kubernetes)). Turn it off to compare with the go/printer path or to rule it out while debugging |
| `-gofumpt-fixed-point` | Run gofumpt until its output is stable instead of printing its first pass (`settings.gofumpt.fixed-point`, or `VXFMT_GOFUMPT_FIXED_POINT=true`); off by default, as the gofumpt command |
| `-stats` | Print how many files came from the cache, passed the single pass, were reformatted and changed |

With no path, vxfmt formats standard input; like gofmt, it accepts a program fragment there. `-check` is the exception: with no path it checks the current directory, unless `-stdin-filename` or `-lines` is set, which keep it on standard input. `-check` cannot be combined with `-l`, `-w` or `-d`, and `-w` needs a path: both are errors. Exit status: 0 when done,
1 when `-check` or `-d` found a file to change (or `migrate` found nothing), 2 when a file could not be read, parsed or
written, or on a bad flag or config, 3 when a file has no package clause under a configuration. A file that fails does
not stop the others. Under a configuration (a `.vxfmt.yml` or a `vxc.yml` fmt section), or whenever gci is enabled, a
formatter that fails on a file is logged as `level=warning msg="(<formatter>) formatting file x.go: ..."` on standard
error, the file is left as it was and the exit status stays 0, as `golangci-lint fmt` does; with no configuration, a
failure exits 2 as gofmt does, and `-enable` alone does not change that.

## Language server

`vxfmt lsp` speaks the Language Server Protocol on standard input and output: full-text document sync, `textDocument/formatting` and `textDocument/rangeFormatting`, nothing else. It takes the same flags as a run (`-config`, `-enable`, …) and formats each document as a file named on the command line. Edits are whole lines; a range request keeps the edits that touch the requested lines, after formatting the whole document, so alignment that spans the range edge may stay as it was.

## Configuration: `.vxfmt.yml`

`.vxfmt.yml` has the shape of the `formatters:` section of a golangci-lint v2 config, so `vxfmt migrate` is close to a
copy. It is a file of its own rather than a section of `.vxlint.yml`, as oxfmt's config is separate from oxlint's: the
two tools release and validate their configs independently. The same keys also live under `fmt:` in `vxc.yml`, the one
file for the whole suite; when the nearest `vxc.yml` has a `fmt:` section it wins whole over a `.vxfmt.yml` (also spelled
`.vxfmt.yaml`), which is then ignored with a warning. Precedence: flags, then `VXFMT_GOFUMPT_FIXED_POINT`, then that
section, then `.vxfmt.yml`, then the formatters of a golangci-lint config, then plain gofmt. See [One file for the suite](configuration.md#one-file-for-the-suite-vxcyml).

```yaml
enable: [gofmt, gofumpt, goimports, swaggo, gci, golines]   # applied in this order, whatever the order here
settings:
  gofmt:
    simplify: true                          # default true, as in golangci-lint
    rewrite-rules:
      - pattern: 'interface{}'
        replacement: 'any'
    token-check: true                       # default true: prove formatted files without go/printer; same output
  gofumpt:
    module-path: ''                         # empty: each file's go.mod, as the gofumpt command reads it (unless ignore-go-mod)
    lang-version: ''                        # empty: each file's go.mod go directive (go1.16 without one)
    ignore-go-mod: false                    # true: pass module-path as given and lang-version from the run directory's go.mod when empty (its toolchain line first, go1.17 with no go.mod), as golangci-lint does (vxfmt migrate sets it)
    extra-rules: false
    extra: {group-params: false, clothe-returns: false, balance-calls: false}
    fixed-point: false                      # default false: gofumpt's first pass, as the gofumpt command; true: rerun until stable
  goimports:
    local-prefixes: [example.com/me]
  gci:
    sections: [standard, default, prefix(example.com/me), localmodule]
    custom-order: false
    no-lex-order: false
    no-inline-comments: false
    no-prefix-comments: false
    golangci-standard: false               # true: the standard section matches golangci-lint 2.15.0's table of standard packages, not the toolchain's (vxfmt migrate sets it)
  golines:
    max-len: 100                            # golines' defaults
    tab-len: 4
    shorten-comments: false
    reformat-tags: true
    chain-split-dots: true
exclusions:
  generated: lax                            # lax (default), strict or disable, with golangci-lint's meanings
  paths: ['^third_party/']                  # regular expressions on the slash-separated path relative to the config file's directory
  warn-unused: false                        # true: warn on standard error for a pattern that matched no walked file
```

Unknown keys and unknown formatters are errors. With no `vxc.yml` `fmt:` section and no `.vxfmt.yml`, vxfmt reads the formatters of the nearest `.golangci.yml`, `.yaml`, `.toml` or `.json` up from the current directory, as `vxfmt migrate` translates them (`-explain-config` names the file); a golangci-lint config that enables no formatter formats with go/format alone, without `-s`, and keeps its `formatters.exclusions`. Without a file, vxfmt runs gofmt without `-s`, as `golangci-lint fmt` does with no config. A file whose `enable` is absent or empty does the same. A file that enables `gofmt` runs it with `-s` unless `settings.gofmt.simplify` is false.

## What each formatter reads

vxfmt reproduces each command's own behaviour, including what it reads besides the file:

| Formatter | Reads | As |
|---|---|---|
| gofmt | the file | `cmd/gofmt`: parse, `-r` rules, sort imports, `-s`, print |
| gofumpt | the go.mod above the file | the gofumpt command: `-lang` and `-modpath` from that go.mod; its rules are skipped on generated files found by walking a directory, applied to files named on the command line and to standard input |
| goimports | the file's siblings, the main modules, the build list, `vendor/` | the goimports command run from the current directory: `GOWORK`, else the go.mod above it; vendoring as the go command decides it |
| swaggo | the file, and `settings.goimports.local-prefixes` even when goimports is off | golangci-lint 2.15.0's swaggo: align the `// @Attr` comment lines of each comment group with tabs (`@Param`, `@Success`, `@Failure`, `@Response` and `@Header` also split their fields), then run goimports with those prefixes, which fixes and sorts the imports of every file, annotated or not |
| gci | `go.work` or `go.mod` in the current directory; with a golangci-lint config, the `go.mod` at or above it | the gci command, for the `localmodule` section; golangci-lint, which passes that one module path |

The go environment (`GOROOT`, `GOMODCACHE`, `GOFLAGS`, `GOWORK`, `GOOS`, `GOARCH`, `CGO_ENABLED`) is read once from
the process environment, then the `go env` file, then the defaults: no `go env` subprocess.

## File selection

A directory is walked with golangci-lint fmt's rule: Go files, skipping `vendor`, `testdata`, `node_modules` and names
that start with a dot. Then `exclusions.paths` and `exclusions.generated` drop files; a path pattern is matched against the file's path relative to the directory of the configuration file (the current directory without one), so an absolute argument or `..` from a subdirectory meets the same pattern as `.` from the root. A file named on the command line is
formatted whatever its name or place, unless `exclusions.paths` drops it, as in golangci-lint fmt: such a file is left alone by `-l`, `-w` and `-d`, and printed unchanged without them. `exclusions.generated` applies to a named file only under a configuration file: there a named generated file is treated as `exclusions.paths` treats an excluded one, as in golangci-lint fmt; with no configuration file a named generated file is formatted, as the standalone gofmt, gofumpt, goimports and gci do. A package pattern is read as golangci-lint fmt reads it: `...` is removed and the rest cleaned, so `./...` walks `.` and `./sub/...` walks `sub`, with the same rule (nested modules included, build constraints not applied). A `go.mod` `ignore` directive does not drop a directory, as in golangci-lint fmt, gofmt and goimports; gofumpt and `go fmt` do skip it.

A directory that cannot be read ends the walk of that path, as in gofmt: the files found before it are formatted and listed, the error goes to standard error and the exit status is 2.

## How it runs

1. Workers, one per core, take files from a queue; each holds one file at a time, so memory follows the largest file,
   not the tree.
2. The cache answers first: a file whose size, modification time and change time match an entry is skipped without
   being read (an entry recorded within two seconds of either time is not trusted, as git does with its index); a file
   whose content hash (vxfmt version, pins, Go release, config, `GOFUMPT_SPLIT_LONG_LINES`, project and governing go.mod,
   then the bytes) matches is skipped without being parsed. For a generated file, a verdict recorded for it named on the
   command line does not answer for it found by walking, and the reverse, since the two handle it differently. Only files every formatter leaves unchanged are recorded; when goimports
   needed the file's siblings to decide, a change to any Go file of that directory invalidates the entry.
3. The single pass: the file is parsed once; gci's import layout and goimports' fixes and import order are checked on
   that tree; gofumpt's rules (or `-s`) are applied and the tree is printed once. When the print equals the input and
   both checks pass, the file is done.
4. Any other file runs each enabled formatter in turn, in golangci-lint's order, exactly as the commands do, so the bytes
   match by construction. The fuzz test checks that the single pass never keeps a file this chain would change.

## Compatibility with golangci-lint fmt

`vxfmt migrate` reads `.golangci.yml`, `.yaml`, `.toml` or `.json` (v2 `formatters:` or v1 formatter linters) in the
directory or in `.config/lint/`, prints the `.vxfmt.yml` and a report of migrated, partial and unsupported settings, and
writes nothing without `-write`. `-write -vxc` writes the config as the `fmt:` section of `vxc.yml` instead, and `-force` replaces an existing `.vxfmt.yml`, or that section. A v1 configuration enables the formatters `golangci-lint migrate` derives: every
formatter under `linters.enable-all`, those in `linters.enable` or in a `linters.presets` entry (`format`, or `import`
for gci and goimports), less `linters.disable`; its `formatters.exclusions.paths` are `issues.exclude-files` and
`issues.exclude-dirs` when a formatter is enabled, the default dirs `third_party$`, `builtin$` and `examples$` unless
`issues.exclude-dirs-use-default` is false, and the `path` of each `issues.exclude-rules` entry that names a formatter.
A configuration that enables no formatter migrates to `gofmt` with `simplify: false`
and no other setting, because `golangci-lint fmt` then formats with go/format alone and ignores `formatters.settings`.
`vxfmt migrate` exits 1 only when nothing can be migrated (no configuration, or only formatters vxfmt does not run),
and says why on standard error. Differences that remain by design:

| golangci-lint 2.15.0 fmt | vxfmt |
|---|---|
| gci v0.13.7 and x/tools v0.52.0, embedded | gci v0.14.0 and x/tools v0.53.0, the standalone tools' versions |
| serial, no cache | parallel, cached |

Known byte differences and their causes are in [fmt/DIVERGENCES.md](../fmt/DIVERGENCES.md). One is deliberate: gci's `standard` section uses the toolchain's standard packages, not gci v0.14.0's built-in list, which lacks Go 1.27 packages such as `crypto/mldsa`; golangci-lint fmt does the same with its own Go 1.27.0 list.

## Proof

| Check | Where | Result |
|---|---|---|
| gofmt's own testdata (`cmd/gofmt/testdata`, plus `gofmt.go` and `gofmt_test.go`), each golden also checked as input | `TestGofmtTestdata` | all pass |
| gofumpt v0.12.0's test scripts, run through vxfmt | `TestGofumptScripts` | 31 of 35 run in full; the other 4 depend on file selection by go.mod `ignore`, a gofumpt built from source, the removed `-r` flag, or an invalid `-lang` |
| gci v0.14.0's test cases | `TestGciCases` | 47 of 47 |
| goimports' table of simple cases (x/tools v0.53.0), with its skeleton modules | `TestGoimportsSimpleCases` | 50 of 50 |
| Single pass against the formatter chain, output parses | `FuzzPipeline` (10 s in `mise run test`) | no failure |
| Byte-for-byte against the reference tools on copies of cobra, etcd, prometheus, hugo and kubernetes, as they are and with formatting noise, for each formatter alone and for the chain, plus the breaking suite | `mise run fmt-parity` | 0 differing files |

The reference chain is not always idempotent: on kubernetes, gofumpt changes some files again on a second run
(gofumpt issue 365). By default vxfmt prints gofumpt's first pass, as the gofumpt command does, and `mise run fmt-parity`
compares with one gofumpt run. With `settings.gofumpt.fixed-point: true` vxfmt reruns gofumpt until its output is stable
(at most three passes), so a second run changes nothing; `VX_FMT_FIXED_POINT=1 mise run fmt-parity` compares that with the
standalone gofumpt run the same way ([divergence](../fmt/DIVERGENCES.md#gofumpt-idempotent)).

## Not in v1

Resolving a
missing import from a module outside the build list (goimports also scans the whole module cache; vxfmt searches the
main modules, the build list or `vendor/`, and GOROOT, through its index).
