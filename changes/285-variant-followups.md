---
section: Fixed
---

## en

- A native test variant of a dependency that carries `.syso` object files now stays on the `go test -c` path instead of being compiled without them. Parity fixtures cover a transitive chain `a -> b -> p` and a diamond under `-cover` and `-coverpkg`. Part of #285.

## pt-br

- Uma variante de teste nativa de uma dependência que traz arquivos objeto `.syso` agora continua no caminho do `go test -c` em vez de ser compilada sem eles. Fixtures de paridade cobrem uma cadeia transitiva `a -> b -> p` e um diamante com `-cover` e `-coverpkg`. Part of #285.
