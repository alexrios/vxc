---
section: Added
---

## en

- `vxaudit` reads `.vxaudit.yaml` or `.vxaudit.yml`: the `run:` settings, the gate keys and a `level` of `quick`, `standard` or `thorough`; `-config` names a file, `vxaudit config` prints the effective values with their sources, `vxaudit migrate` writes YAML by default, and `.vxaudit.json` is still read. Two config files in one directory are an error.
- `vxaudit gorgon` applies the `suppress:` list of `gorgon.yml` and `//gorgon:ignore` with the peer's rules (next line, operator and column), and `vxaudit migrate` carries `suppress:` over as `ignore` waivers.

## pt-br

- O `vxaudit` lê `.vxaudit.yaml` ou `.vxaudit.yml`: as configurações de `run:`, as chaves do gate e um `level` de `quick`, `standard` ou `thorough`; `-config` indica um arquivo, `vxaudit config` imprime os valores efetivos com suas origens, `vxaudit migrate` grava YAML por padrão, e o `.vxaudit.json` continua sendo lido. Dois arquivos de configuração no mesmo diretório são um erro.
- O `vxaudit gorgon` aplica a lista `suppress:` do `gorgon.yml` e o `//gorgon:ignore` com as regras do par (próxima linha, operador e coluna), e o `vxaudit migrate` leva o `suppress:` adiante como dispensas `ignore`.
