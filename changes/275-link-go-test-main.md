---
section: Changed
---

## en

- A native build compiles the test main source that `go list -test` already generated (its closure and `DefaultGODEBUG` too) instead of parsing every test file and generating the source itself, and links it with the import config go links it with. The source is the one go test compiles, so frames, stack traces and the binary stay byte for byte what they were. A package go could not build completely, `-cover` and `-fuzz` keep the old path. With a fresh result cache and a warm build cache, paired medians of wall against the build before: mux 460 to 424 ms, `etcdserver` 961 to 891 ms, hugo `config` 529 to 483 ms, `hugolib` 1477 to 1458 ms. Part of #275.

## pt-br

- Um build nativo compila o código do main de teste que o `go list -test` já gerou (e usa o fecho e o `DefaultGODEBUG` dele) em vez de ler todos os arquivos de teste e gerar o código por conta própria, e o liga com a configuração de imports com que o go o liga. O código é o que o go test compila, então quadros, stack traces e o binário continuam byte a byte como eram. Um pacote que o go não conseguiu compilar por inteiro, `-cover` e `-fuzz` seguem o caminho antigo. Com cache de resultados novo e cache de build quente, medianas pareadas de relógio contra o build anterior: mux 460 para 424 ms, `etcdserver` 961 para 891 ms, hugo `config` 529 para 483 ms, `hugolib` 1477 para 1458 ms. Part of #275.
