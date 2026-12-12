---
section: Changed
---

## en

- A native build no longer reads the export data of the dependencies it keys on: an archive in the go build cache is named after the hash of its content, so that name is its sum. The sum of any other archive is computed once, streamed through a pooled buffer, and the hash of each file a vet key covers runs in parallel. With a fresh result cache and a warm build cache, paired medians of wall and CPU against the build before: mux 396 to 374 ms and 900 to 763 ms, `etcdserver` 1033 to 948 ms and 2192 to 1809 ms, `hugolib` 2064 to 2046 ms and 3938 to 3481 ms. Part of #275.

## pt-br

- Um build nativo não lê mais os dados de exportação das dependências em que baseia suas chaves: um arquivo no cache de build do go leva o hash do próprio conteúdo no nome, e esse nome é a sua soma. A soma de qualquer outro arquivo é calculada uma vez, lida por um buffer em pool, e o hash de cada arquivo que uma chave do vet cobre roda em paralelo. Com cache de resultados novo e cache de build quente, medianas pareadas de relógio e CPU contra o build anterior: mux 396 para 374 ms e 900 para 763 ms, `etcdserver` 1033 para 948 ms e 2192 para 1809 ms, `hugolib` 2064 para 2046 ms e 3938 para 3481 ms. Part of #275.
