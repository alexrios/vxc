---
section: Changed
---

## en

- Test selection narrows more often. A change to code that writes a package variable selects the tests that read it instead of every test of the package; a call on an inert standard-library value (`io.Discard`, `base64.StdEncoding`, `os.Stdout.Write`) no longer counts as a state write; a Go file in a nested module that no package of the run depends on selects nothing; and an in-package test that imports a package which imports the tested one no longer makes the analysis give up. Refs #325.

## pt-br

- A seleção de testes reduz com mais frequência. Uma mudança em código que escreve uma variável de pacote seleciona os testes que a leem em vez de todos os testes do pacote; uma chamada em um valor inerte da biblioteca padrão (`io.Discard`, `base64.StdEncoding`, `os.Stdout.Write`) deixa de contar como escrita de estado; um arquivo Go de um módulo aninhado de que nenhum pacote da execução depende não seleciona nada; e um teste interno que importa um pacote que importa o pacote testado deixa de fazer a análise desistir. Refs #325.
