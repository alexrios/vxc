# Contributing to vxc

Thanks for helping. This guide covers the toolchain, the checks a change passes, the commit style and how a pull request
is merged. By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

## Toolchain

[mise](https://mise.jdx.dev) installs the pinned toolchain from `mise.toml` (Go, golangci-lint, revive, the formatters
the conformance tests compare against). The repository is a Go workspace (`go.work`) of the modules `kit`, `lint`,
`fmt`, `parser`, `test`, `cmd/vxc` and `tools/staticcheck`; `bench` has its own `bench/go.work`.

```sh
mise install
lefthook install
```

`lefthook install` enables the git hooks in `lefthook.yml`: formatting and fast lint before a commit, the full check
before a push.

## Build, test and lint

| Task | Command |
| --- | --- |
| Build the tools into `.bin/` | `mise run tools` |
| Build every module | `mise run build:all` |
| Format | `mise run fmt` (check only: `mise run fmt:check`) |
| Lint | `mise run lint` |
| Vet | `mise run vet` |
| Tests | `mise run test` |
| Everything a pull request needs | `mise run check` |

Run one package while you work, for example `cd lint && go test ./rules/...`. A test that needs an external tool or a
corpus lives behind a build tag and fails, never skips, when its input is missing.

## Code style

- No inline comments. Every exported symbol has a doc comment of at most two lines, kept current.
- No wall-clock reads outside `app/`, `cmd/` and tests: take a `kit/port.Clock`.
- No `context.Background` outside `app/` and `cmd/`.
- Dependencies point inward: see the layout table in [ARCHITECTURE.md](ARCHITECTURE.md).
- Output that must match a peer tool (golangci-lint, gofmt, gofumpt) is compared byte for byte; a deliberate difference
  is listed in the tool's `DIVERGENCES.md`.

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org): `type(scope): summary`, imperative, at most 72
characters, with `type` one of `feat`, `fix`, `perf`, `refactor`, `test`, `docs`, `chore`, `ci`, `build`. One concern
per commit, and every commit builds. A body is welcome when the why is not obvious.

## Pull requests

Open the pull request against `main`; it is merged with a merge commit and carries at most two commits. One pull
request closes exactly one issue (`Closes #N`).

The maintainers listed in [CODEOWNERS](.github/CODEOWNERS) merge their own pull requests once CI is green and the
thesis is proven; they do not review each other. Everyone else follows the outside-contributor rules below. A pull
request from a maintainer uses the short [template](.github/PULL_REQUEST_TEMPLATE.md).

Checklist for every pull request:

- [ ] `mise run check` passes locally.
- [ ] A fix ships the test that fails without it.
- [ ] A change that claims a speedup carries before and after numbers measured as
      [docs/benchmarks/methodology.md](docs/benchmarks/methodology.md) describes.
- [ ] User-visible changes add a fragment under `changes/` (below); docs follow behaviour.
- [ ] No secrets, personal paths or host names in the diff.

### Outside contributors

1. **Issue first.** Open an issue ([performance claim](.github/ISSUE_TEMPLATE/perf-claim.yml), bug or feature) and wait
   until a maintainer labels it `status: ready`. A pull request for an issue that is not `status: ready` is closed
   with a pointer back to the issue. Typo and docs-only fixes are exempt.
2. **Open the pull request** with the [outside template](.github/PULL_REQUEST_TEMPLATE/outside.md): add
   `?template=outside.md` to the compare URL. A check reads the body and fails when the `Closes #N` line, a section
   or the AI disclosure is missing.
3. **Evidence.** The pull request states:
   - the intention: the problem, for whom, and what the change guarantees;
   - how the change was found: where you looked, why you looked there, the decision and the alternatives you
     rejected, with the numbers that rejected them;
   - proof: a test that fails before and passes after, output identical to before except where intended, and, for a
     performance claim, the before and after numbers (command, machine, at least 10 runs on both sides, CPU and peak
     memory) measured as the methodology describes, plus the peers compared when the claim is against another tool.
     A speedup that raises memory is not accepted unless the issue says so;
   - an independent review done before opening, with its findings.
4. **Review.** A maintainer reviews before merge, and every comment is acted on or answered. A pull request without
   proof, or without a reply for 14 days after a maintainer asked for one, is closed; it can be reopened when the
   proof is there.

### What you can change, and what needs an accepted issue first

Anything outside the table below changes through a normal pull request that follows the rules above. These areas
change only when an accepted issue (`status: ready`) names them and says why:

| Area | Why it is protected |
| --- | --- |
| `kit/peers/peers.toml` | The peer versions every comparison runs against |
| `tools/licence-exceptions.json` | The permissive-licence gate |
| `docs/benchmarks/methodology.md` and `docs/benchmarks/scenarios.json` | What a measurement means and which scenarios exist |
| `build.Format` in `test/build/format.go` | Salts every cached build result; a bump invalidates every cache |
| `.github/` | Workflows, templates and ownership |

`docs/benchmarks/history.jsonl` is append-only: add lines, never edit or remove one.

### AI assistance

Disclose any AI assistance in the pull request: the tool, which parts, and that you verified every line. You are
responsible for everything you submit. The Intention and How this was found sections are written by you, not by a
model; AI text anywhere else is marked as a quote block. A pull request that reads as autonomous or unreviewed AI
output is closed, and repeated cases lose the right to contribute. Maintainer replies follow
[.github/SAVED_REPLIES.md](.github/SAVED_REPLIES.md).

## Changelog fragments

A pull request adds one fragment, `changes/<topic>.md`, instead of editing [CHANGELOG.md](CHANGELOG.md):

```markdown
---
section: Added
---

## en

- What changed for a user, in one or two sentences.

## pt-br

- O mesmo texto em português.
```

`section` is `Added`, `Changed`, `Removed` or `Fixed`. `mise run changes:check` validates the fragments.

## Licences

vxc is MIT licensed and links only permissively licensed code (MIT, BSD, Apache-2.0, ISC). `mise run licence` fails
when a linked module carries another licence. Code copied from another project keeps its licence file and is named in
[NOTICE](NOTICE).

## Security

Do not open a public issue for a vulnerability; follow [SECURITY.md](SECURITY.md).
