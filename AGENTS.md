# AGENTS.md

Notes for coding agents working on vxc.

## Setup

```sh
mise install
```

The repository is a Go workspace (`go.work`): `kit`, `lint`, `fmt`, `parser`, `test`, `cmd/vxc`, `tools/staticcheck`.

## Commands

- Build the tools: `mise run tools` (binaries in `.bin/`)
- Build every module: `mise run build:all`
- Format: `mise run fmt`; check only: `mise run fmt:check`
- Lint: `mise run lint`; with vxlint alone, `mise run lint:local` reports what the `vlint` and `vxlint` CI jobs report (`tools/lint-local.sh <dir>...` for given directories); a bare `vxlint <dir>` reads another config and is not that
- Vet: `mise run vet`
- Tests: `mise run test`, or `go test ./...` inside one module
- Everything CI runs: `mise run check`

## Code style

- Go, formatted by vxfmt (`mise run fmt`).
- No inline comments; every exported symbol has a doc comment of at most two lines.
- No wall-clock reads outside `app/`, `cmd/` and tests; take a `kit/port.Clock`.
- No `context.Background` outside `app/` and `cmd/`.
- Dependencies point inward (see `ARCHITECTURE.md`).
- A fix ships a test that fails without it; tests never skip silently.
- Commits: `type(scope): summary`, imperative, at most 72 characters.
