---
section: Added
---

## en

- `vxc lint` takes several directories or package patterns in one run, checks golines itself through vxfmt, and loads the dependencies that did not change from go's export data instead of type-checking their source.
- When it reads a golangci-lint config, vxlint reports conflicting testifylint settings, empty importas packages, unknown goheader names and invalid rewrite rules, and suggests replacement settings for gomodguard and wsl.
- A new syntax rule, `silent-skip` (category `suspicious`, on by default), reports `t.Skip()` and `t.SkipNow()` called with no reason in `_test.go` files.
- The GitHub Action has an `install-only` input that puts vxc on PATH and stops, for jobs that run `vxc fmt` or another command themselves, and saves one cache per job, matrix leg and working directory.

## pt-br

- O `vxc lint` aceita várias pastas ou padrões de pacote em uma execução, checa o golines ele mesmo pelo vxfmt, e carrega as dependências que não mudaram a partir dos dados de exportação do go em vez de checar os tipos do código-fonte delas.
- Ao ler uma config do golangci-lint, o vxlint aponta configurações conflitantes do testifylint, pacotes vazios do importas, nomes desconhecidos do goheader e regras de reescrita inválidas, e sugere configurações substitutas para o gomodguard e o wsl.
- Uma regra de sintaxe nova, `silent-skip` (categoria `suspicious`, ligada por padrão), aponta `t.Skip()` e `t.SkipNow()` chamados sem motivo em arquivos `_test.go`.
- A GitHub Action tem a entrada `install-only`, que coloca o vxc no PATH e para, para jobs que rodam `vxc fmt` ou outro comando por conta própria, e guarda um cache por job, perna de matriz e pasta de trabalho.
