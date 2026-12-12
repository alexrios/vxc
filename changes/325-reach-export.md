---
section: Changed
---

## en

- `--granularity test` types the packages outside the repository from the compiled export data that `go list -export` names, and keeps what it learns from their source (imports, interface method names, name lookups) in the vxtest cache, instead of type-checking the standard library and the dependencies from source on every run. The analysis of a small module drops from about 0.5 s to about 0.1 s with the same plan; a package whose export data is missing is still type-checked from source. Refs #325.

## pt-br

- `--granularity test` tipa os pacotes de fora do repositório a partir dos dados de exportação compilados que o `go list -export` indica, e guarda no cache do vxtest o que aprende do código deles (imports, nomes de métodos de interface, buscas por nome), em vez de checar os tipos da biblioteca padrão e das dependências a partir do código-fonte a cada execução. A análise de um módulo pequeno cai de cerca de 0,5 s para cerca de 0,1 s com o mesmo plano; um pacote sem dados de exportação continua sendo checado a partir do código-fonte. Refs #325.
