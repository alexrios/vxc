---
section: Fixed
---

## en

- vxtest builds and tests as many packages at once as `go test` does: `GOMAXPROCS`, which follows the CPU limit of a container, instead of every processor of the machine. In a container with 2 CPUs on a 64-core host it started up to 64 builds or tests at once. `-p`, `GOFLAGS=-p`, `-cpus`, `-cpuset` and `-procs` decide as before. Part of #198.

## pt-br

- O vxtest compila e testa tantos pacotes ao mesmo tempo quanto o `go test`: `GOMAXPROCS`, que segue o limite de CPU do contêiner, em vez de todos os processadores da máquina. Em um contêiner com 2 CPUs numa máquina de 64 núcleos, ele iniciava até 64 compilações ou testes de uma vez. `-p`, `GOFLAGS=-p`, `-cpus`, `-cpuset` e `-procs` decidem como antes. Parte de #198.
