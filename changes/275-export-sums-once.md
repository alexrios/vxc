---
section: Changed
---

## en

- A native build hashes the export data of each dependency once, in parallel and through a pooled buffer, in place of once for the vet keys and once more for the object keys, each reading the whole export section into memory; the files a vet key covers are hashed in parallel too. The sum is still the hash of the export section only, so a change to a dependency's function bodies does not move the keys of its dependents. Paired medians of CPU against the build before, fresh result cache and warm build cache: small module 606 to 543 ms, mux 1052 to 909 ms, `etcdserver` 2289 to 2016 ms, `hugolib` 3783 to 3390 ms. Part of #275.

## pt-br

- Um build nativo calcula o hash dos dados de exportação de cada dependência uma só vez, em paralelo e por um buffer em pool, no lugar de uma vez para as chaves do vet e outra para as chaves dos objetos, cada uma lendo a seção de exportação inteira em memória; os arquivos que uma chave do vet cobre também são calculados em paralelo. A soma continua sendo o hash só da seção de exportação, então uma mudança nos corpos das funções de uma dependência não move as chaves dos dependentes. Medianas pareadas de CPU contra o build anterior, cache de resultados novo e cache de build quente: módulo pequeno 606 para 543 ms, mux 1052 para 909 ms, `etcdserver` 2289 para 2016 ms, `hugolib` 3783 para 3390 ms. Part of #275.
