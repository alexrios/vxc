---
section: Added
---

## en

- `vxlint` has a new syntax rule, `silent-skip` (category `suspicious`, on by default): it reports `t.Skip()` and `t.SkipNow()` called with no reason, on any receiver, in `_test.go` files. `Skip` with a message and `Skipf` are not reported. Closes #453.

## pt-br

- O `vxlint` tem uma nova regra de sintaxe, `silent-skip` (categoria `suspicious`, ligada por padrão): ela reporta `t.Skip()` e `t.SkipNow()` chamados sem motivo, em qualquer receptor, em arquivos `_test.go`. `Skip` com mensagem e `Skipf` não são reportados. Fecha #453.
