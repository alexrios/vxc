---
section: Changed
---

## en

- The kept test binaries live under `$GOCACHE/vxtest/bin`, next to the vet facts and compiled objects, keyed as before by the content key and the build format. A fresh result cache with a warm build cache finds them and links nothing: it only runs the test. `VXTEST_BINARY_CACHE` overrides the location; `-no-cache` and an unusable `GOCACHE` (off, read-only, not a directory) fall back to the result cache directory. The 4 GiB cap now counts everything under `$GOCACHE/vxtest` and evicts the oldest entries of the binaries, the compiled objects and the vet facts. `go clean -cache` and Go's own trim do not touch `$GOCACHE/vxtest`: `vxtest cache clean` removes it (or `rm -rf "$(go env GOCACHE)/vxtest"`). Part of #275.

## pt-br

- Os binários de teste mantidos ficam em `$GOCACHE/vxtest/bin`, junto dos fatos do vet e dos objetos compilados, com a mesma chave de antes (chave de conteúdo e formato do build). Um cache de resultados novo com cache de build quente os encontra e não linka nada: só roda o teste. `VXTEST_BINARY_CACHE` troca o local; `-no-cache` e um `GOCACHE` inutilizável (off, somente leitura, não diretório) voltam ao diretório do cache de resultados. O limite de 4 GiB agora conta tudo em `$GOCACHE/vxtest` e remove as entradas mais antigas dos binários, dos objetos compilados e dos fatos do vet. `go clean -cache` e a limpeza do próprio Go não tocam em `$GOCACHE/vxtest`: `vxtest cache clean` o remove (ou `rm -rf "$(go env GOCACHE)/vxtest"`). Part of #275.
