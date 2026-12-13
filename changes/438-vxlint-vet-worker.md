---
section: Added
---

## en

- `-vet-engine vxlint` sends the vet of a native build to one vxlint worker per run, started at the beginning of the run so it overlaps `go list` and the compile; it prints the same diagnostics, in the same text and position, as `go test`, including printf wrappers that live in a dependency. It needs `-build native` and the `vxlint` binary (next to vxtest, on `PATH` or in `VXTEST_VXLINT`); without it the flag fails with the install command, and a worker that dies or goes silent is a clear error. `go` stays the default. Part of #438.

## pt-br

- `-vet-engine vxlint` manda o vet de um build nativo para um worker do vxlint por execução, iniciado no começo da execução para sobrepor o `go list` e a compilação; imprime os mesmos diagnósticos, com o mesmo texto e posição do `go test`, inclusive wrappers de printf que vivem numa dependência. Exige `-build native` e o binário `vxlint` (ao lado do vxtest, no `PATH` ou em `VXTEST_VXLINT`); sem ele a flag falha com o comando de instalação, e um worker que morre ou fica mudo é um erro claro. `go` continua o padrão. Part of #438.
