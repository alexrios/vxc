---
section: Fixed
---

## en

- With the vxlint vet engine, one package that fails to typecheck no longer sends the other packages of its batch to a `go test -c` build: only the broken package and the ones that depend on it fall back.

## pt-br

- Com o engine de vet vxlint, um pacote que não passa no typecheck não manda mais os outros pacotes do seu lote para um build `go test -c`: só o pacote quebrado e os que dependem dele caem para o go.
