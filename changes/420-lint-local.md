---
section: Changed
---

## en

- `mise run lint:local` runs vxlint with vxc.yml and with .config/lint/.golangci.yml on every module, so a vxlint-only run reports what the `vlint` and `vxlint` CI jobs report (nilerr, errname, nilnil, G304, QF1001); the merge gate lint now includes it, and a red-first test pins it against CI. Fixes #420.

## pt-br

- `mise run lint:local` roda o vxlint com vxc.yml e com .config/lint/.golangci.yml em cada módulo, então uma execução só com vxlint reporta o que os jobs `vlint` e `vxlint` do CI reportam (nilerr, errname, nilnil, G304, QF1001); o lint do gate de merge agora o inclui, e um teste red-first o fixa contra o CI. Fixes #420.
