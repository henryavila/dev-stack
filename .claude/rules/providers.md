---
paths:
  - "internal/provider/**"
  - "internal/platform/**"
  - "internal/host/**"
  - "internal/app/**"
---

# Providers, plataforma, portas e casos de uso

Vale ao escrever ou mudar provider, adaptador de plataforma, porta de `host` ou caso de uso do `app`.

| Decisão | ADR |
|---|---|
| Dê `Effect` a toda `Action`: `read`, `create`, `start`, `rewrite` ou `destructive`, pelo tipo de `domain`, nunca por string | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Chame `Apply` só pelo executor, que filtra os efeitos permitidos pelo comando | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Prove no contrato do `testkit` que `read` deixa o fake igual | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Não deixe `doctor --fix` aplicar outro efeito além de `start` | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| No `check` e em prod, use o `ReadOnlyExecutor` e só portas de leitura; declare os comandos de observação do provider | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Rode código do projeto só no `check` de desenvolvimento, sem sudo e no `bwrap`; nunca em prod | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Sem `bwrap` usável, não rode o código do projeto: o item sai "não verificado" (código 2) | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Passe segredo como `Secret`, nunca como `string`, e nunca o formate | [0004](../../docs/adr/0004-tipo-secret.md) |
| Entregue `Secret` ao cliente por stdin ou arquivo 0600, nunca por argv | [0004](../../docs/adr/0004-tipo-secret.md) |
| Não deixe valor de segredo chegar a log, erro, stdout, stderr ou JSON | [0004](../../docs/adr/0004-tipo-secret.md) |

## Antes de mudar

Novo efeito, efeito novo no `doctor --fix`, porta nova ou mudança no `Secret` pedem ADR novo que substitui o 0003 ou o 0004, e esta regra muda no mesmo commit (`keeping-rules-current`).
