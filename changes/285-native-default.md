---
section: Changed
---

## en

- `vxtest` builds test binaries natively by default (`-build native`): no `go test` process for packages it supports. The packages it cannot build yet (see `-build` in the CLI reference) still use `go test -c`, and `-build go` or `VXTEST_BUILD=go` restores the old default.

## pt-br

- O `vxtest` agora compila os binários de teste por conta própria por padrão (`-build native`): sem processo `go test` para os pacotes que ele suporta. Os pacotes que ele ainda não sabe compilar (veja `-build` na referência da CLI) continuam no `go test -c`, e `-build go` ou `VXTEST_BUILD=go` restaura o padrão antigo.
