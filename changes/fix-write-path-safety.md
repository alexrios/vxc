---
section: Fixed
---

## en

- `vxc lint -fix`, `vxc fix`, and formatter fixes (`fmt/app.FormatFix` / `FormatFixFiles`) now reject symlinks on the write path (`kit/atomicfile.ErrSymlink`, using `os.Lstat` and `O_NOFOLLOW` on Unix) and verify each file's SHA-256 baseline before writing in place with gofmt-style backup-and-restore.

## pt-br

- `vxc lint -fix`, `vxc fix` e as correções de formatadores (`fmt/app.FormatFix` / `FormatFixFiles`) agora rejeitam symlinks no caminho de escrita (`kit/atomicfile.ErrSymlink`, usando `os.Lstat` e `O_NOFOLLOW` no Unix) e verificam o SHA-256 de base de cada arquivo antes de gravar no lugar com backup e restauração estilo gofmt.
