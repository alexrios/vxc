---
section: Fixed
---

## en

- On Windows, vxtest stores the result of a passing package that reads a file, so a second machine replays it from the remote cache. The cache no longer asks Windows for the link target of a regular file, which it answers with an error. Fixes #678.

## pt-br

- No Windows, o vxtest guarda o resultado de um pacote aprovado que lê um arquivo, e uma segunda máquina o reaproveita do cache remoto. O cache não pede mais ao Windows o destino de link de um arquivo comum, o que ele responde com erro. Corrige #678.
