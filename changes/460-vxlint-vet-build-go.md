---
section: Added
---

## en

- `-vet-engine vxlint` now also works with `-build go`: `go test -c -vet=off` and one vxlint worker run in parallel, a package with a diagnostic prints the same vet failure as `go test` (text and `-json` events) and its test binary is skipped, and no `go vet` process starts. Packages with cgo, a flag vxtest cannot map, or a tree the worker cannot check keep the go vet. Part of #460.

## pt-br

- `-vet-engine vxlint` agora também funciona com `-build go`: `go test -c -vet=off` e um worker do vxlint rodam em paralelo, um pacote com diagnóstico imprime a mesma falha de vet do `go test` (texto e eventos `-json`) e o binário de teste dele é pulado, sem iniciar nenhum processo `go vet`. Pacotes com cgo, uma flag que o vxtest não sabe mapear ou uma árvore que o worker não consegue checar continuam com o vet do go. Part of #460.
