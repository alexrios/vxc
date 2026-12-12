---
section: Changed
---

## en

- The compiled test main and test variants are cached under `$GOCACHE/vxtest/obj`, next to the vet facts, instead of the result cache directory, so a fresh result cache with a warm build cache no longer compiles them again. `VXTEST_OBJECT_CACHE` overrides the location; `-no-cache`, an unusable `GOCACHE` (off, read-only, not a directory) and an unset one fall back to the result cache directory, for the vet facts as well. Part of #275.

## pt-br

- O main de teste compilado e as variantes de teste ficam em `$GOCACHE/vxtest/obj`, junto dos fatos do vet, e não mais no diretório do cache de resultados; um cache de resultados novo com cache de build quente deixa de compilá-los de novo. `VXTEST_OBJECT_CACHE` troca o local; `-no-cache`, um `GOCACHE` inutilizável (off, somente leitura, não diretório) e um não definido voltam ao diretório do cache de resultados, também para os fatos do vet. Part of #275.
