---
section: Added
---

## en

- `vxtest -learn` learns which lines each top-level test executes, and `--granularity test` or `auto` then skips the tests the call graph selects that never ran a changed function, when every change is a function body. Without a map for the base tree and flags it changes nothing. Refs #544.
- `--granularity test` runs the selected packages whole when their recorded run time, scaled by the share of tests a typical change skipped, does not repay the analysis; `-learn` seeds that share and the analysis cost, and `VXTEST_GUARD=off` turns the comparison off. The dependency export map and the facts of the dependencies are cached, so a first selection after `-learn` costs about 0.3 s instead of 2 s. Refs #544.

## pt-br

- `vxtest -learn` aprende quais linhas cada teste de nível superior executa, e `--granularity test` ou `auto` passam a pular os testes que o grafo de chamadas seleciona mas que nunca rodaram uma função alterada, quando toda mudança é o corpo de uma função. Sem mapa para a árvore e as flags da base, nada muda. Refs #544.
- `--granularity test` roda os pacotes selecionados inteiros quando o tempo gravado deles, multiplicado pela fração de testes que uma mudança típica pulou, não paga a análise; `-learn` grava essa fração e o custo da análise, e `VXTEST_GUARD=off` desliga a comparação. O mapa de exportação das dependências e os fatos delas ficam em cache, então a primeira seleção depois do `-learn` custa cerca de 0,3 s em vez de 2 s. Refs #544.
