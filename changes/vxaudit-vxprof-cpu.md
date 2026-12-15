---
section: Fixed
---

## en

- vxaudit no longer crashes with `concurrent map writes` while it confirms survivors with several workers. vxaudit and vxprof use less CPU with the same output: `vxprof bench` skips relinking binaries that did not change, bench statistics, `vxaudit budget`, the default `perf` and `smell` analyses, JSON reports, `merge`, `owners`, waivers, the compatibility modes and pprof profile reading and merging do the work once and reuse it.

## pt-br

- O vxaudit não cai mais com `concurrent map writes` ao confirmar sobreviventes com vários workers. O vxaudit e o vxprof gastam menos CPU com a mesma saída: o `vxprof bench` não religa binários que não mudaram, e a estatística do bench, o `vxaudit budget`, as análises padrão `perf` e `smell`, os relatórios JSON, `merge`, `owners`, waivers, os modos de compatibilidade e a leitura e o merge de perfis pprof fazem o trabalho uma vez e o reaproveitam.
