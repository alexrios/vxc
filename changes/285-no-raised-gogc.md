---
section: Changed
---

## en

- `-build native` no longer raises `GOGC` for any child it starts (`go list`, compile, asm, vet): the compiles under `go list -export` inherited `GOGC=400`, which also disabled the compiler's own starting-heap tuning and put the cold peak anonymous memory above `go test`. A `GOGC` you set still reaches every child. Part of #285.

## pt-br

- `-build native` deixa de elevar o `GOGC` de qualquer processo filho (`go list`, compile, asm, vet): os compiles sob `go list -export` herdavam `GOGC=400`, o que também desligava o ajuste de heap inicial do compilador e deixava o pico de memória anônima a frio acima do `go test`. Um `GOGC` definido por você continua chegando a todos os filhos. Part of #285.
