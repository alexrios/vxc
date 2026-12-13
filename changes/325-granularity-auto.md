---
section: Changed
---

## en

- `--granularity` defaults to `auto`: a selected package is narrowed to the tests whose call graph reaches a changed declaration only where that pays. The analysis runs when the recorded run time of the selected packages exceeds four times the measured cost of the last analysis, discounted by the share that analysis saved, and a package keeps the narrowing only when the tests it skips were recorded as taking time. A package with no recorded run runs whole, and `-explain` shows the reason for each choice. `--granularity test` always narrows and `--granularity package` keeps every test of a selected package. The action runs every test with plain `go test -count=1` on scheduled events as a safety net. Fixes #325.

## pt-br

- `--granularity` passa a ter `auto` como padrão: um pacote selecionado é reduzido aos testes cujo grafo de chamadas alcança uma declaração alterada só onde isso compensa. A análise roda quando o tempo registrado dos pacotes selecionados passa de quatro vezes o custo medido da última análise, e um pacote mantém a redução só quando os testes que ele pula foram registrados com tempo. Um pacote sem execução registrada roda inteiro, e o `-explain` mostra o motivo de cada escolha. `--granularity test` sempre reduz e `--granularity package` mantém todos os testes de um pacote selecionado. A action roda todos os testes com `go test -count=1` puro em eventos agendados, como rede de segurança. Fixes #325.
