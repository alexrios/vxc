---
section: Fixed
---

## en

- vxtest reads go test's vet analyzers and the flags it adds for standard-library packages from the running toolchain (its `cmd/go` source and `go tool vet help`), cached by Go version, instead of a fixed list; `-vet-engine vxlint` now runs the same analyzers per package as `go test` for the toolchain in use. If the toolchain source is missing, the native build and the vet narrowing fall back to `go`. Part of #438.

## pt-br

- O vxtest lê do toolchain em uso os analisadores de vet que o go test roda e as flags que ele acrescenta para pacotes da biblioteca padrão (o código de `cmd/go` e `go tool vet help`), com cache por versão do Go, em vez de uma lista fixa; `-vet-engine vxlint` agora roda por pacote os mesmos analisadores do `go test` para o toolchain em uso. Sem o código-fonte do toolchain, o build nativo e a redução do vet voltam para o `go`. Part of #438.
