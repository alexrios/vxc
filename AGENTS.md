# AGENTS.md

Instructions for AI assistants working on vxc for a contributor. They hold for any change. Where this file and
[CONTRIBUTING.md](CONTRIBUTING.md) differ, CONTRIBUTING.md wins. When a rule here blocks the task, stop and tell the
contributor; do not work around it.

## Setup

```sh
mise install
```

The repository is a Go workspace (`go.work`): `kit`, `lint`, `fmt`, `parser`, `test`, `cmd/vxc`, `tools/staticcheck`.
`bench` has its own `bench/go.work`.

## Commands

- Build the tools: `mise run tools` (binaries in `.bin/`)
- Build every module: `mise run build:all`
- Format: `mise run fmt`; check only: `mise run fmt:check`
- Lint: `mise run lint`; with vxlint alone, `mise run lint:local` reports what the `vlint` and `vxlint` CI jobs report
  (`tools/lint-local.sh <dir>...` for given directories); a bare `vxlint <dir>` reads another config and is not that
- Vet: `mise run vet`
- Tests: `mise run test`, or `go test ./...` inside one module
- Everything CI runs: `mise run check`
- Task list: `mise tasks`

## Map: what lives where

Dependencies point inward; the full table is in [ARCHITECTURE.md](ARCHITECTURE.md). Read it before moving code
between modules.

| Path | Holds |
| --- | --- |
| `kit/` | Shared contract and plumbing: `port` (`Finding`, `File`, `Clock`), cache, engine, config, nolint, output, load, debug. Standard library plus a few pinned dependencies. |
| `lint/` | `vxlint`. `lint/rules/<rule>/` are the syntax rules, `lint/typed/` the type-aware engine, `lint/app/` the composition root, `lint/cmd/` thin mains. |
| `fmt/` | `vxfmt`: `format/`, `gomod/`, `config/`, `walk/`, `cache/`, `app/`, `cmd/`. |
| `parser/` | The Go parser (`scan`, `ast`, `syntax`, `semantic`, `goast`); no dependency on the other modules. |
| `test/` | `vxtest`: test selection, scheduling, result cache, `cacheprog`. Imports only `kit`. |
| `cmd/vxc/` | The `vxc` entry point that dispatches to the tools. |
| `tools/` | Repository scripts, the vendored formatters and `tools/staticcheck`. |
| `bench/` | Benchmark runner, conformance scenarios and mutation strategies. A separate workspace. |
| `accept/` | Acceptance harness: pinned repositories, known differences and recorded results. |
| `docs/` | User docs, JSON schemas, benchmark reports and the documentation site (`docs/site`). |
| `action/`, `action.yml`, `install.sh` | The GitHub Action and the installer. |
| `changes/` | One fragment per user-visible change (format in CONTRIBUTING.md). |

Where new work goes:

- **A rule:** `lint/rules/<rule>/<rule>.go` with a golden test and `testdata/<case>/` fixtures, registered in
  `lint/rules/rules.go`, plus a page under `docs/rules/`. The contract is in `docs/rules/authoring.md`: pure, one
  file at a time, deterministic.
- **A test:** next to the code, in the same package. Fixtures go under `testdata/`.
- **A benchmark:** `bench/`, following `docs/benchmarks/methodology.md`.
- **Docs:** next to the behaviour they describe (`docs/`, rule pages, `README.md` of the module).
- **A known divergence from a peer tool:** the module's `DIVERGENCES.md`.

## Off limits without a maintainer issue

Open an issue and wait for a maintainer to mark it `status: ready` before touching any of these:

- CI and ownership: `.github/workflows/`, `.github/CODEOWNERS`, `.github/actions/`, shard and weight lists,
  `shard-durations.json`.
- Release and workspace: `action.yml`, `install.sh`, the `release` task, `go.work`, `go.work.sum`, `LICENSE`, `NOTICE`.
- Vendored or upstream code: `lint/host/internal/upstream/`, `tools/vendor/`, `fmt/internal/` generated copies.
  Change the generator or the pin, never the copy.
- Generated files: parser node store and `go/ast` converter (`mise run parser-gen`), generated docs pages, benchmark
  tables (`mise run results`), README images (`mise run images`). Edit the source, then regenerate; never hand-edit
  the output.
- Golden and `testdata` expectations, unless changing them is the point of the change. Say so in the pull request.
- Published results: everything under `accept/results/` and `docs/benchmarks/`.

Always:

- Never commit secrets, host names, personal paths or personal data.
- Never disable a lint, raise a budget, add an exclusion or loosen a threshold to make a check pass. Fix the cause.
- Never skip a hook (`--no-verify`) or edit `lefthook.yml` to avoid one.

## Code style

- Go, formatted by vxfmt (`mise run fmt`).
- No inline comments; every exported symbol has a doc comment of at most two lines, kept current.
- No wall-clock reads outside `app/`, `cmd/` and tests; take a `kit/port.Clock`.
- No `context.Background` outside `app/` and `cmd/`.
- Dependencies point inward (see `ARCHITECTURE.md`).
- Output that must match a peer tool is compared byte for byte; a deliberate difference is listed in the module's
  `DIVERGENCES.md`.

## Proof rules

- A fix ships a test that fails without it and passes with it. Show both runs in the pull request.
- A change that claims a speedup or a memory cut starts from the
  [performance claim](.github/ISSUE_TEMPLATE/perf-claim.yml) issue and follows
  [docs/benchmarks/methodology.md](docs/benchmarks/methodology.md): before and after for wall, CPU and peak memory,
  the method and command, at least 10 runs on each side on the same machine, and proof that the output is identical.
- The pull request body has an Evidence section: what it was before, what it is after, and what was not verified.
  Do not claim what was not run.
- User-visible changes add a fragment under `changes/`.

## Test rules

- Never skip silently. A test that needs a tool or a corpus fails, with a clear message, when its input is missing.
- Tests pass under `-race` and are deterministic: no wall clock (take a `kit/port.Clock`), no sleeping for ordering,
  no dependence on map order, the network or the machine's cache.
- Fixtures live under `testdata/`. A rule has want-annotated golden fixtures; a parser or formatter change keeps the
  differential and fuzz targets green.
- Tests that use an external tool, a corpus or a peer binary sit behind their build tag (`parity`, `bite`, `replay`);
  run them when the change touches what they cover.
- Run one package while working (`cd lint && go test ./rules/...`), then `mise run check` before pushing.

## Contributing workflow

The full rules are in [CONTRIBUTING.md](CONTRIBUTING.md); an agent working for a contributor follows them:

- Open an issue first and wait for the `status: ready` label before opening a pull request. Typo and docs-only fixes
  are exempt.
- Branch `<type>/<issue>-<topic>`.
- Conventional Commits, at most two commits per pull request, every commit builds.
- One pull request closes exactly one issue (`Closes #N`) and uses the
  [outside template](.github/PULL_REQUEST_TEMPLATE/outside.md), including the AI use disclosure.
- Run `mise run check` before pushing; the pre-push hook runs it too (`lefthook install`).
- Security problems are reported privately, never in an issue or a pull request: see [SECURITY.md](SECURITY.md).
