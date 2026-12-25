---
paths:
  - "internal/ui/**"
  - "internal/app/**"
  - "cmd/**"
---

# Saída da CLI e códigos de saída

Vale ao mudar a saída texto, o `--json` ou o cálculo do código de saída de um comando.

| Decisão | ADR |
|---|---|
| Saia 0 (verificado e ok), 1 (achou falha) ou 2 (incompleto, "não verificado") | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) |
| Nunca saia 0 com um item não verificado | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) |
| Emita `--json` em schema 1, com o campo `schema` | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) |
| Gere texto e JSON do mesmo fluxo de `Event`; a UI não tem regra | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) |
| Monte o envelope pelos tipos do `ui/cli` e calcule o código só por `domain.ExitFor` | [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| Regenere `docs/schema/output-1.schema.json` pelo teste do `ui/cli` com `-update`; nunca o edite à mão | [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| Não imprima valor de `Secret` no texto nem no JSON | [0004](../../docs/adr/0004-tipo-secret.md) |

## Antes de mudar

Mudança incompatível no schema 1 ou no sentido de um código pede o schema 2 e um ADR novo que substitui o 0006, e esta regra muda no mesmo commit (`keeping-rules-current`).
