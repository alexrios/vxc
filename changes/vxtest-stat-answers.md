---
section: Fixed
---

## en

- vxtest runs a test again when what it asked about a file changed, as `go test` does: the time, size, permissions or link target that `os.Stat`, `os.Lstat`, `os.ReadDir` and `filepath.EvalSymlinks` report. Until now an edit that kept the size, or a symlink pointed at another file with the same content, was answered from the cache. A result is also not stored when an input changed while the test ran. A test that stats files of the repository runs again after a fresh checkout.

## pt-br

- O vxtest roda um teste de novo quando muda o que ele perguntou sobre um arquivo, como faz o `go test`: a data, o tamanho, as permissões ou o destino do link que `os.Stat`, `os.Lstat`, `os.ReadDir` e `filepath.EvalSymlinks` informam. Até agora, uma edição que mantinha o tamanho, ou um symlink apontado para outro arquivo com o mesmo conteúdo, era respondida pelo cache. Um resultado também não é guardado quando uma entrada mudou durante o teste. Um teste que faz stat de arquivos do repositório roda de novo depois de um checkout novo.
