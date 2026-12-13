---
section: Added
---

## en

- `vxtest -learn` learns which lines each top-level test executes, and `--granularity test` or `auto` then skips the tests the call graph selects that never ran a changed function, when every change is a function body. Without a map for the base tree and flags it changes nothing. Refs #544.

## pt-br

- `vxtest -learn` aprende quais linhas cada teste de nível superior executa, e `--granularity test` ou `auto` passam a pular os testes que o grafo de chamadas seleciona mas que nunca rodaram uma função alterada, quando toda mudança é o corpo de uma função. Sem mapa para a árvore e as flags da base, nada muda. Refs #544.
