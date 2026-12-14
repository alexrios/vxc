---
section: Changed
---

## en

- `vxlint` now runs `ginkgolinter`, `revive`, `gocritic` and `gosec` natively. The `revive` and `gocritic` checks use the Go version selected by `run.go`. The typed worker reads `GOSECGOVERSION` from each request.

## pt-br

- O `vxlint` agora executa `ginkgolinter`, `revive`, `gocritic` e `gosec` nativamente. As verificações de `revive` e `gocritic` usam a versão do Go definida em `run.go`. O processo de análise de tipos lê `GOSECGOVERSION` a cada solicitação.
