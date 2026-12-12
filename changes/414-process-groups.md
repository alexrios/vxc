---
section: Added
---

## en

- `app.Test(app.WithProcessGroups(ctx, report), dir, args, stdout, stderr)` starts each test binary in its own process group on Unix and calls `report` with that group's id once the binary has started, so a caller that runs vxtest in its own process can kill what a test left behind (`kill(-pgid)`) when its run ends or is cancelled. Off by default: with no `WithProcessGroups` every test binary keeps the caller's group as before.

## pt-br

- `app.Test(app.WithProcessGroups(ctx, report), dir, args, stdout, stderr)` inicia cada binário de teste em seu próprio grupo de processos no Unix e chama `report` com o id desse grupo quando o binário começa, para que quem roda o vxtest no próprio processo possa matar o que um teste deixou para trás (`kill(-pgid)`) quando a execução termina ou é cancelada. Desligado por padrão: sem `WithProcessGroups`, cada binário de teste mantém o grupo de quem chamou, como antes.
