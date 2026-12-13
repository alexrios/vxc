---
section: Changed
---

## en

- The spawn tracer now observes the toolchain through seccomp user notification, answered by a pool of supervisors, instead of one ptrace stop per path syscall. It falls back to ptrace when the kernel or its seccomp policy refuses user notification. The recorded reads are the same. `VXTEST_SPAWNTRACE=ptrace` forces ptrace and `VXTEST_SPAWNTRACE_LOG=1` prints which tracer ran.

## pt-br

- O rastreador de processos agora observa a toolchain por notificação de usuário do seccomp, atendida por um pool de supervisores, em vez de uma parada ptrace por syscall de caminho. Volta ao ptrace quando o kernel ou a política de seccomp recusa a notificação. As leituras registradas são as mesmas. `VXTEST_SPAWNTRACE=ptrace` força o ptrace e `VXTEST_SPAWNTRACE_LOG=1` imprime qual rastreador rodou.
