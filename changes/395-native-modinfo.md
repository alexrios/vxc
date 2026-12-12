---
section: Fixed
---

## en

- A test binary built with `-build native` carries the same module and build information as the one `go test -c` builds, so `debug.ReadBuildInfo` agrees. A build go would stamp with version control data (`-buildvcs=true`) or a profile still uses `go test -c`.

## pt-br

- O binário de teste feito com `-build native` leva as mesmas informações de módulo e de build que o do `go test -c`, então `debug.ReadBuildInfo` concorda. Um build que o go marcaria com dados de controle de versão (`-buildvcs=true`) ou com um perfil continua usando `go test -c`.
