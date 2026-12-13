---
section: Changed
---

## en

- With `-build native`, a package whose test binary fails to compile (a type error in a test file or in a dependency) now prints the `# pkg [pkg.test]` diagnostic and `FAIL pkg [build failed]` itself, plain or with `-json`, and no longer hands the whole run to `go test`. Packages that build keep running natively.

## pt-br

- Com `-build native`, um pacote cujo binário de teste não compila (erro de tipo em arquivo de teste ou em dependência) agora imprime o diagnóstico `# pkg [pkg.test]` e `FAIL pkg [build failed]` por conta própria, em texto ou com `-json`, e não entrega mais a execução inteira ao `go test`. Os pacotes que compilam continuam rodando nativamente.
