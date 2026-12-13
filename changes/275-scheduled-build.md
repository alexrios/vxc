---
section: Added
---

## en

- `vxtest -build scheduled` compiles the dependencies of the tested packages itself, with no `go list -export` run in front: it loads the package graph, starts each package compile as soon as its imports exist, longest path first within the core budget, and each test binary links the moment its own inputs are ready. Compiles skip DWARF when the binary is stripped and are kept in the vxtest object cache. A run with cgo, embedded files or vendored imports in the closure, or with `-race`, coverage, fuzzing, `-trimpath`, `-gcflags`, `-asmflags` or a profile-guided build, uses `-build native` instead and records the reason as a `test.build` debug event. The default stays `go`. Refs #275.

## pt-br

- O `vxtest -build scheduled` compila por conta própria as dependências dos pacotes testados, sem rodar `go list -export` antes: ele carrega o grafo de pacotes, inicia a compilação de cada pacote assim que seus imports existem, pelo caminho mais longo primeiro dentro do orçamento de núcleos, e cada binário de teste é ligado no momento em que suas próprias entradas ficam prontas. As compilações dispensam o DWARF quando o binário é sem símbolos e ficam no cache de objetos do vxtest. Uma execução com cgo, arquivos embutidos ou imports vendorizados no fecho, ou com `-race`, cobertura, fuzzing, `-trimpath`, `-gcflags`, `-asmflags` ou build guiado por perfil, usa o `-build native` e registra o motivo como evento de debug `test.build`. O padrão continua `go`. Refs #275.
