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
| Chame `Action.Validate` antes de todo `Apply`: o `Effect` zero e o `Kind` fora dos dez tipos são recusados | [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| Case o argv com a declaração de observação só por `domain.Match` (ou `Observation.Allows`): executor, fakes e `host/real` usam a mesma regra | [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| Siga a forma de provider do ADR 0023: portas de leitura para o `Observe`, de escrita só para o `Apply`, e a declaração de observação com programa, prefixo e limite | [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| Em provider e plataforma, não importe pacote da lista de negação nem chame função do L-PORT (as listas completas estão no ADR 0023, regras 4 e 6, e no ADR 0024): ali o host só se lê e se escreve pelas portas, que `host/real` e `cmd` montam. Isso não vale para `config`, `state` e `app`, que seguem os ADRs 0001 e 0002 | [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| Não declare shell nem programa que roda outro programa (`sh`, `env`, `sudo`, `xargs` e os da lista do harness) como comando de observação | [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| Passe segredo como `Secret`, nunca como `string`, e nunca o formate | [0004](../../docs/adr/0004-tipo-secret.md) |
| Entregue `Secret` ao cliente por stdin ou arquivo 0600, nunca por argv | [0004](../../docs/adr/0004-tipo-secret.md) |
| Não deixe valor de segredo chegar a log, erro, stdout, stderr ou JSON | [0004](../../docs/adr/0004-tipo-secret.md) |
| Provider fala com apt, systemd, nginx do sistema, hosts e CA só pela porta `Platform`; root só por `Call.Root` | [0028](../../docs/adr/0028-plataforma-linux-e-providers-do-m1.md) |
| `Observe` responde nos termos do pedido: versão na faixa devolve o `min` e o `below` pedidos | [0026](../../docs/adr/0026-nucleo-do-m1.md), [0028](../../docs/adr/0028-plataforma-linux-e-providers-do-m1.md) |
| `.env` e JSON editados à mão nunca são sobrescritos pelo `install`: o provider devolve `SpecNote` e o item sai `warn` | [0031](../../docs/adr/0031-cofre.md) |

## Antes de mudar

Novo efeito, efeito novo no `doctor --fix`, porta nova, mudança no `Secret` ou no jeito de rodar hook pedem ADR novo que substitui o 0003, o 0004 ou o 0005, e esta regra muda no mesmo commit (`keeping-rules-current`).
