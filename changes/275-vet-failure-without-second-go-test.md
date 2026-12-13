---
section: Changed
---

## en

- A package whose `go test -c` build fails in vet (or in a test file) is now reported from the output of that build. `vxtest` no longer runs `go test` a second time to print it, so a repository with a failing vet check stops paying its vet, compile and link again on every run.

## pt-br

- Um pacote cujo `go test -c` falha no vet (ou em um arquivo de teste) agora é relatado a partir da saída dessa mesma compilação. O `vxtest` não roda mais o `go test` uma segunda vez para imprimi-lo, então um repositório com falha de vet deixa de pagar vet, compilação e link de novo a cada execução.
