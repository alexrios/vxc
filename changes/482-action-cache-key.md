---
section: Fixed
---

## en

- The GitHub Action saves one cache per job, matrix leg and working directory instead of one per workflow run, so a second action step or a concurrent matrix leg no longer fails to reserve the key and restores its own cache.
- The GitHub Action no longer restores a cache built for another go.sum or lint config: the bare restore-key is gone, and a restore reaches only an earlier run with the same config hash.

## pt-br

- A Action do GitHub salva um cache por job, perna da matriz e diretório de trabalho, em vez de um por execução do workflow; assim, um segundo passo da action ou uma perna concorrente da matriz deixa de falhar ao reservar a chave e restaura o próprio cache.
- A Action do GitHub deixa de restaurar um cache feito para outro go.sum ou outra configuração de lint: a restore-key genérica foi removida, e a restauração alcança apenas uma execução anterior com o mesmo hash de configuração.
