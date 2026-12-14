---
section: Fixed
---

## en

- vxtest's `auto` vet engine now uses the vxlint on PATH only when it speaks the same vet protocol as vxtest. An older vxlint no longer silently drops vet findings: vxtest warns once on stderr and runs the go vet engine, and `-vet-engine vxlint` with such a binary is an error.

## pt-br

- O engine de vet `auto` do vxtest agora usa o vxlint do PATH só quando ele fala o mesmo protocolo de vet do vxtest. Um vxlint antigo não perde mais achados em silêncio: o vxtest avisa uma vez no stderr e roda o go vet, e `-vet-engine vxlint` com esse binário é um erro.
