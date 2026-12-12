---
section: Fixed
---

## en

- The kept test binaries, the object cache and the result cache are keyed by the build format of the native build, so a binary built before a fix to the build output is not reused after an upgrade. The module build info reads `GOROOT/go.env` after the `GOENV` file, as go does.

## pt-br

- Os binários de teste mantidos, o cache de objetos e o cache de resultados levam o formato de build do build nativo na chave, então um binário feito antes de uma correção na saída do build não é reaproveitado depois de uma atualização. A informação de módulo lê o `GOROOT/go.env` depois do arquivo `GOENV`, como o go faz.
