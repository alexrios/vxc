---
section: Fixed
---

## en

- The unreadable-file conformance checks now run golangci-lint with a fresh issue cache. A cached clean result could hide a permission error and make the checks depend on run order.

## pt-br

- Os testes de conformidade de arquivos sem permissão de leitura agora executam o golangci-lint com um cache de resultados vazio. Um resultado sem achados no cache podia ocultar um erro de permissão e fazer os testes dependerem da ordem de execução.
