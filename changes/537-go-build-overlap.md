---
section: Changed
---

## en

- With `-build go`, a `--all` run whose test binaries are not kept yet starts `go test -c` while vxtest is still loading the packages, and uses that build when the load confirms it covers exactly the packages to link; otherwise it is cancelled. Part of #537.

## pt-br

- Com `-build go`, uma execução `--all` cujos binários de teste ainda não foram guardados inicia o `go test -c` enquanto o vxtest ainda carrega os pacotes, e usa essa build quando o carregamento confirma que ela cobre exatamente os pacotes a linkar; caso contrário ela é cancelada. Part of #537.
