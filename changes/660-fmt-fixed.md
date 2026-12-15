---
section: Fixed
---

## en

- vxfmt aligns Swagger annotations as swaggo does, uses the golines v0.16.0 shortener, and no longer differs from golangci-lint 2.15.0 on two golines shapes (an `&&` chain in a call argument, a method chain led by a long raw string).
- vxfmt leaves a file named on the command line alone when a configuration excludes it (`exclusions.paths` or `exclusions.generated`), as golangci-lint 2.15.0 fmt does, and prints it unchanged without `-l`, `-w` or `-d`; with no configuration file it formats the file, as gofmt does.
- vxlint keeps gocritic's emission order when `uniq-by-line`, `max-same-issues` and `max-issues-per-linter` choose which findings survive, and matches more of golangci-lint's setup warnings.
- The GitHub Action no longer restores a cache built for another `go.sum` or lint config, and a second action step or a concurrent matrix leg no longer fails to reserve its cache key.

## pt-br

- O vxfmt alinha as anotações Swagger como o swaggo, usa o encurtador do golines v0.16.0 e não difere mais do golangci-lint 2.15.0 em dois formatos do golines (uma cadeia de `&&` em um argumento de chamada, uma cadeia de métodos iniciada por uma raw string longa).
- O vxfmt deixa intacto um arquivo passado na linha de comando quando uma configuração o exclui (`exclusions.paths` ou `exclusions.generated`), como o golangci-lint 2.15.0 fmt, e o imprime sem mudança sem `-l`, `-w` ou `-d`; sem arquivo de configuração ele formata o arquivo, como o gofmt.
- O vxlint mantém a ordem de emissão do gocritic quando `uniq-by-line`, `max-same-issues` e `max-issues-per-linter` escolhem quais achados ficam, e reconhece mais avisos de configuração do golangci-lint.
- A GitHub Action não restaura mais um cache feito para outro `go.sum` ou outra config de lint, e um segundo passo da action ou uma perna de matriz concorrente não falha mais ao reservar a chave do cache.
