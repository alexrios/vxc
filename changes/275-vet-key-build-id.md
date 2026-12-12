---
section: Changed
---

## en

- The vet facts of a dependency are keyed by the action id in the build id of its archive, which the go build already derives from its sources, flags and imports, instead of by a hash of every one of its source files. A run with a fresh result cache and a warm build cache no longer opens and hashes the sources of the whole import closure (3459 files in `hugolib`). The package under test is still keyed by its sources, and an archive without a build id falls back to them. Paired medians of CPU against the build before: small module 400 to 357 ms, mux 704 to 624 ms, `etcdserver` 1945 to 1762 ms, `hugolib` 3253 to 3101 ms; wall is within noise. The vet cache keys change, so the first run after the upgrade vets again. Part of #275.

## pt-br

- Os fatos do vet de uma dependência são chaveados pelo id de ação do build id do seu arquivo, que o build do go já deriva das fontes, flags e imports, em vez de um hash de cada arquivo-fonte. Uma execução com cache de resultados novo e cache de build quente não abre mais nem calcula o hash das fontes do fecho de imports inteiro (3459 arquivos no `hugolib`). O pacote testado continua chaveado pelas fontes, e um arquivo sem build id volta a elas. Medianas pareadas de CPU contra o build anterior: módulo pequeno 400 para 357 ms, mux 704 para 624 ms, `etcdserver` 1945 para 1762 ms, `hugolib` 3253 para 3101 ms; o relógio fica dentro do ruído. As chaves do cache do vet mudam, então a primeira execução depois da atualização roda o vet de novo. Part of #275.
