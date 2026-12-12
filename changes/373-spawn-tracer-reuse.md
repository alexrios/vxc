---
section: Fixed
---

## en

- vxtest's spawn tracer no longer reaps the exited root of another run when it reuses that run's thread: the first run used to fail with `waitid: no child processes` after its tests passed, and its spawner was keyed by an incomplete trace. A trace that loses a path it cannot resolve or read whole is now also marked incomplete, so it never keys a cache. Refs #373.

## pt-br

- O rastreador de processos do vxtest deixa de colher a raiz já encerrada de outra execução quando reaproveita a thread dela: a primeira execução falhava com `waitid: no child processes` depois de os testes passarem, e seu spawner era chaveado por um rastro incompleto. Um rastro que perde um caminho que não consegue resolver ou ler inteiro também passa a ser marcado como incompleto, então nunca chaveia um cache. Refs #373.
