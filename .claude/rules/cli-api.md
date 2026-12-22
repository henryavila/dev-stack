---
paths:
  - "internal/app/**"
  - "internal/ui/**"
---

# CLI pública e camada de UI

Vale ao mexer nos casos de uso (`internal/app`) ou na saída da CLI (`internal/ui`).

| Decisão | ADR |
|---|---|
| `ensure`, `step run`, `check` e `doctor` são API pública: não renomeie nem remova comando ou flag sem ADR | [0011](../../docs/adr/0011-cli-publica-como-api.md) |
| A saída `--json` é o schema 1 e os códigos são 0/1/2 (ADR 0006); mudá-los é mudança de API | [0011](../../docs/adr/0011-cli-publica-como-api.md) |
| O projeto chama `devstack` pelo PATH; nunca exponha caminho interno como interface | [0011](../../docs/adr/0011-cli-publica-como-api.md) |
| Valide o schema 1 da saída do `doctor` do projeto antes de usá-la | [0011](../../docs/adr/0011-cli-publica-como-api.md) |
| `ensure` e `step run` passam pela trava global; `check` não trava | [0011](../../docs/adr/0011-cli-publica-como-api.md) |
| A UI só formata eventos de `app`; regra de negócio fica em `app` | [0011](../../docs/adr/0011-cli-publica-como-api.md) |
| `ui/*` importa só `app` e `domain` | [0011](../../docs/adr/0011-cli-publica-como-api.md) |
| Preserve o TTY: nunca rode o motor atrás de `\| tee` (AP-13) | [0011](../../docs/adr/0011-cli-publica-como-api.md) |
| Gere o help da CLI do código; não o escreva à mão | [0011](../../docs/adr/0011-cli-publica-como-api.md) |
| `version --json` é API estável em schema 1; a versão vem de `debug.ReadBuildInfo`, nunca de `-ldflags -X` | [0011](../../docs/adr/0011-cli-publica-como-api.md), [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |

## Antes de mudar

Comando ou flag novo, renomeado ou removido, ou mudança no schema 1 ou nos códigos de saída, pede ADR novo que substitua o 0011, e esta regra muda no mesmo commit (`keeping-rules-current`, itens 2 e 4).
