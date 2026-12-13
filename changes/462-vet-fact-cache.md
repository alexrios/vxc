---
section: Added
---

## en

- `-vet-engine vxlint` keeps the vet facts of dependencies whose module has a fixed version in `$GOCACHE/vxtest/vetfacts`, keyed by module, version, package, Go toolchain, analyzers, `GOOS`/`GOARCH` and build tags, shared by every project on the machine and written atomically; packages of the main module and replaced modules stay content-keyed. The entries also travel through `-remote` with the same verification as the other remote entries: a tampered one is ignored and a remote error never fails the run. When a `vxlint daemon` of the same build runs, the vxlint worker asks it first, with its facts in memory, and runs the request itself when the daemon is gone or silent. A second run with an empty package cache and a warm fact cache type-checks no dependency. Part of #438.

## pt-br

- `-vet-engine vxlint` guarda os fatos de vet das dependências cujo módulo tem versão fixa em `$GOCACHE/vxtest/vetfacts`, com chave de módulo, versão, pacote, toolchain do Go, analisadores, `GOOS`/`GOARCH` e build tags, compartilhados por todos os projetos da máquina e gravados de forma atômica; pacotes do módulo principal e de módulos substituídos continuam com chave por conteúdo. As entradas também passam pelo `-remote` com a mesma verificação das outras entradas remotas: uma adulterada é ignorada e um erro remoto nunca falha a execução. Quando um `vxlint daemon` da mesma build está rodando, o worker do vxlint pergunta a ele primeiro, com os fatos em memória, e roda o pedido sozinho se o daemon sumiu ou ficou mudo. Uma segunda execução com o cache de pacotes vazio e o cache de fatos quente não faz o typecheck de nenhuma dependência. Part of #438.
