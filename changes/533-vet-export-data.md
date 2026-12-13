---
section: Changed
---

## en

- `vxtest -vet-engine vxlint -build native` hands the vxlint worker the export data files that its `go list -export` finds, and from then on the worker loads each unchanged standard-library and module dependency that cannot carry a printf wrapper fact from them instead of parsing and type-checking its source; before they arrive, or when a file is missing, it works from the source. `vxlint -typed-off export-data` turns it off.

## pt-br

- `vxtest -vet-engine vxlint -build native` entrega ao worker do vxlint os arquivos de export data que o seu `go list -export` encontra, e a partir daí o worker carrega deles cada dependência inalterada da biblioteca padrão ou de módulos que não pode carregar um fato de wrapper de printf, em vez de ler e checar os tipos do código-fonte; antes de chegarem, ou quando um arquivo falta, ele trabalha a partir do código-fonte. `vxlint -typed-off export-data` desliga isso.
