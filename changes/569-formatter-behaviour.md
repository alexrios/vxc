---
section: Fixed
---

## en

- vxfmt now aligns Swagger annotations with swaggo and uses the golines v0.16.0 shortener. Both lint commands check supported formatter sets locally. Migration carries swaggo into the fmt section.
- When reading a golangci-lint config, vxlint now matches more setup warnings and reports invalid rewrite rules, unknown goheader names and analyzer panics. Typed analysis also handles large nested literals and fatal cgo loader failures.

## pt-br

- O vxfmt agora alinha anotações do Swagger com o swaggo e usa o encurtador de linhas do golines v0.16.0. Os dois comandos de lint verificam localmente os conjuntos de formatadores compatíveis. A migração leva o swaggo para a seção fmt.
- Ao ler uma configuração do golangci-lint, o vxlint agora reproduz mais avisos de configuração e informa regras de reescrita inválidas, nomes desconhecidos do goheader e pânicos dos analisadores. A análise de tipos também trata literais aninhados grandes e falhas fatais ao carregar pacotes com cgo.
