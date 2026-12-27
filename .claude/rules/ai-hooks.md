---
paths:
  - "scripts/ai-*"
  - "scripts/adversarial*"
  - "scripts/adversarial/**"
  - ".claude/**"
---

# Hooks de IA

Vale ao mexer no `ai-context-lint`, no `adversarial-review`, no `ai-hook.sh` ou na configuração do Claude Code em `.claude/`.

| Decisão | ADR |
|---|---|
| Rode os mesmos dois verificadores no gate (hooks do git e CI) e no hook do Claude Code; nenhum lugar tem regra própria | [0013](../../docs/adr/0013-hooks-de-ia.md) |
| Não acrescente achado ao `ai-context-lint` nem impressão digital ao `adversarial-review` sem ADR; cada regra tem fixture negativa | [0013](../../docs/adr/0013-hooks-de-ia.md) |
| Nos verificadores, saia 0, 1 (achado) ou 2 (não verificado); no `ai-hook.sh`, traduza para os códigos do Claude Code: 2 é achado e 1 é não verificado | [0013](../../docs/adr/0013-hooks-de-ia.md) |
| Regra que carrega sempre só entra pela constante `ALWAYS_ON` do `ai-context-lint.sh` | [0013](../../docs/adr/0013-hooks-de-ia.md) |
| Mantenha `fetch-depth: 0` no job `gate`: sem histórico, o `adversarial-review` sai 2 | [0013](../../docs/adr/0013-hooks-de-ia.md) |
| No `.claude/settings.json` só entra `hooks`; permissão e preferência pessoal ficam no `settings.local.json`, fora do git | [0013](../../docs/adr/0013-hooks-de-ia.md) |

## Antes de mudar

Achado novo, código de saída ou lugar onde os verificadores rodam pede ADR novo que substitua o 0013, e esta regra muda no mesmo commit (`keeping-rules-current`).
