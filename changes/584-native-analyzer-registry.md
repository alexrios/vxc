---
section: Changed
---

## en

- The lint commands and their typed workers use native analyzers. Parity tests still compare them with upstream analyzers. The `-typed-off` flag no longer accepts `native` or `native:<check>`. When reading a golangci-lint configuration, spancheck logs invalid signatures with the upstream `[WARN]` prefix.

## pt-br

- Os comandos de lint e seus processos de análise de tipos usam analisadores nativos. Os testes de paridade ainda os comparam com os analisadores originais. A opção `-typed-off` não aceita mais `native` nem `native:<check>`. Ao ler uma configuração do golangci-lint, o spancheck registra assinaturas inválidas com o prefixo original `[WARN]`.
