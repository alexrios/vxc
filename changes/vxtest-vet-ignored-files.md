---
section: Fixed
---

## en

- vxtest reports what `go vet` finds in a file that build constraints exclude, such as a `// +build` line that contradicts its `//go:build` line, as `go test` does. The vxlint vet engine dropped such a finding.

## pt-br

- O vxtest informa o que o `go vet` encontra em um arquivo que as restrições de build excluem, como uma linha `// +build` que contradiz a linha `//go:build`, como faz o `go test`. O motor de vet vxlint descartava esse aviso.
