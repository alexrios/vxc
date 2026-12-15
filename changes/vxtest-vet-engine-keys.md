---
section: Fixed
---

## en

- vxtest no longer answers `ok` where `go test` reports a vet error: the vxlint vet engine now follows print wrappers set up in code no checked package calls (an interface method, a function variable or a field), and a stored result or a kept test binary is served only to the vet engine, the vxlint build and the build mode that gave it. Results stored before this version are not used.

## pt-br

- O vxtest não responde mais `ok` onde o `go test` mostra um erro de vet: o motor de vet vxlint agora segue wrappers de impressão montados em código que nenhum pacote verificado chama (um método de interface, uma variável de função ou um campo), e um resultado guardado ou um binário de teste mantido só é servido ao motor de vet, à compilação do vxlint e ao modo de build que o produziram. Resultados guardados antes desta versão não são usados.
