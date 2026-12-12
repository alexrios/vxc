---
section: Fixed
---

## en

- A panic in any goroutine of an `app.Test` call, in the engine or its build, cost, git, cache and tracing packages, is recovered and returned as exit code 3 (`app.PanicExit`) with the panic on standard error, so a host that runs vxtest in its own process does not crash with it. A panic of the tracer kills the traced tree and returns at once, and a panic while serving a cache request replies with a miss.

## pt-br

- Um panic em qualquer goroutine de uma chamada de `app.Test`, no motor ou nos pacotes de build, custo, git, cache e rastreamento, é recuperado e devolvido como código de saída 3 (`app.PanicExit`) com o panic na saída de erro, de modo que um host que roda o vxtest no próprio processo não cai junto. Um panic do rastreador mata a árvore rastreada e retorna na hora, e um panic ao atender um pedido de cache responde com um miss.
