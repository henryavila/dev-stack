---
paths:
  - "internal/domain/**"
  - "internal/provider/**"
  - "internal/platform/**"
  - "internal/host/**"
  - "internal/app/**"
---

# Domínio, providers, plataforma, portas e casos de uso

Vale ao escrever ou mudar tipo de `domain`, provider, adaptador de plataforma, porta de `host` ou caso de uso do `app`.

| Decisão | ADR |
|---|---|
| Em `domain`, defina `Effect` uma vez, como tipo enumerado com `read`, `create`, `start`, `rewrite` e `destructive` | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Em `domain`, defina `Secret` sem `String()`, com máscara fixa em `fmt` e `slog`, `MarshalJSON`/`MarshalText` que falham e o valor lido só por um método de nome único | [0004](../../docs/adr/0004-tipo-secret.md) |
| Dê `Effect` a toda `Action`: `read`, `create`, `start`, `rewrite` ou `destructive`, pelo tipo de `domain`, nunca por string | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Chame `Apply` só pelo executor, que filtra os efeitos permitidos pelo comando | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Prove no contrato do `testkit` que `read` deixa o fake igual | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| Não deixe `doctor --fix` aplicar outro efeito além de `start` | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| No `check` e em prod, use o `ReadOnlyExecutor` e só portas de leitura; declare os comandos de observação do provider | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| No `check`, rode `step.check` e o `doctor` do projeto só em desenvolvimento, sem sudo e dentro do `bwrap`; em prod, nunca | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| No `check`, sem `bwrap` usável, não rode o código do projeto: o item sai "não verificado" (código 2) | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) |
| No provider `step`, rode o hook como processo separado (nunca `source`), com timeout, e valide a saída em schema 1 | [0005](../../docs/adr/0005-hooks-como-processo.md) |
| Passe segredo como `Secret`, nunca como `string`, e nunca o formate | [0004](../../docs/adr/0004-tipo-secret.md) |
| Entregue `Secret` ao cliente por stdin ou arquivo 0600, nunca por argv | [0004](../../docs/adr/0004-tipo-secret.md) |
| Não deixe valor de segredo chegar a log, erro, stdout, stderr ou JSON | [0004](../../docs/adr/0004-tipo-secret.md) |

## Antes de mudar

Novo efeito, efeito novo no `doctor --fix`, porta nova, mudança no `Secret` ou no jeito de rodar hook pedem ADR novo que substitui o 0003, o 0004 ou o 0005, e esta regra muda no mesmo commit (`keeping-rules-current`).
