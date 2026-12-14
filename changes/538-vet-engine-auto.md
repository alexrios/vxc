---
section: Changed
---

## en

- `vxtest -vet-engine` defaults to `auto`: vet runs on the vxlint worker when the `vxlint` binary is next to vxtest, on `PATH` or in `VXTEST_VXLINT`, and on the go toolchain otherwise. `-vet-engine go` keeps the old behaviour; an explicit `-vet-engine vxlint` without the binary is still a usage error.

## pt-br

- `vxtest -vet-engine` passa a ter `auto` como padrão: o vet roda no worker do vxlint quando o binário `vxlint` está ao lado do vxtest, no `PATH` ou em `VXTEST_VXLINT`, e na toolchain do go caso contrário. `-vet-engine go` mantém o comportamento antigo; um `-vet-engine vxlint` explícito sem o binário continua sendo erro de uso.
