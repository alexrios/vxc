---
section: Added
---

## en

- The vxlint typed engine type-checks a dependency for printf facts only when a syntactic pre-scan finds a possible wrapper (a final variadic parameter that may be an empty interface, forwarded to a call, a function literal of that shape, or an interface method of that shape); every other dependency is checked for signatures only. It applies when printf is the only analyzer with facts, as in the vet worker; `-typed-off printf-scan` switches it off, and the typed stats report `facts` and `skipped`. Part of #438, Fixes #461.

## pt-br

- O motor tipado do vxlint verifica o corpo de uma dependência para fatos do printf só quando um pré-scan sintático encontra um possível wrapper (parâmetro variádico final que pode ser interface vazia, repassado a uma chamada, função literal desse formato ou método de interface desse formato); as demais dependências são verificadas só por assinatura. Vale quando o printf é o único analisador com fatos, como no worker de vet; `-typed-off printf-scan` desliga, e as estatísticas tipadas trazem `facts` e `skipped`. Part of #438, Fixes #461.
