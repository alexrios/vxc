---
section: Fixed
---

## en

- The GitHub Action no longer stops in its cache step when the workspace holds no `go.sum` and no lint config, as in a job that checks the module out outside the workspace; v0.5.0 and v0.5.1 failed there with "VXC_CONFIG_HASH: parameter null or not set".

## pt-br

- A GitHub Action não para mais no passo de cache quando o workspace não tem `go.sum` nem configuração de lint, como num job que faz checkout do módulo fora do workspace; a v0.5.0 e a v0.5.1 falhavam ali com "VXC_CONFIG_HASH: parameter null or not set".
