---
section: Changed
---

## en

- The vet facts of the packages a test imports (the standard library included) are cached under `$GOCACHE/vxtest/vet`, next to go's own build outputs, instead of the result cache directory. A run with a fresh result cache and a warm build cache, the usual CI setup that restores only `GOCACHE`, no longer vets every dependency again: mux went from 1.45 s to 0.37 s (go test 0.31 s). `-no-cache` and `VXTEST_VET_CACHE` keep their old locations. Part of #275.

## pt-br

- Os fatos do vet dos pacotes que um teste importa (a biblioteca padrão incluída) ficam em `$GOCACHE/vxtest/vet`, junto das saídas de build do próprio go, e não mais no diretório do cache de resultados. Uma execução com cache de resultados novo e cache de build quente, o arranjo comum de CI que restaura só o `GOCACHE`, não roda o vet em cada dependência de novo: o mux foi de 1,45 s para 0,37 s (go test 0,31 s). `-no-cache` e `VXTEST_VET_CACHE` mantêm os locais antigos. Part of #275.
