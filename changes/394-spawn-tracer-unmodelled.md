---
section: Fixed
---

## en

- The vxtest spawn tracer no longer misses reads it cannot see: `statfs`, `getxattr`, `listxattr` and the stat of an inherited descriptor are recorded as reads, and a test that sets up io_uring or uses file handles, or (when a setuid helper runs without the syscall filter) makes a syscall the tracer does not know, now has an incomplete trace, so it is never answered from the cache by its content. Refs #394.

## pt-br

- O rastreador de processos do vxtest deixa de perder leituras que não enxerga: `statfs`, `getxattr`, `listxattr` e o stat de um descritor herdado passam a ser registrados como leituras, e um teste que configura io_uring ou usa file handles, ou (quando um helper setuid roda sem o filtro de syscalls) faz uma syscall que o rastreador não conhece, passa a ter rastro incompleto e nunca é respondido do cache pelo conteúdo. Refs #394.
