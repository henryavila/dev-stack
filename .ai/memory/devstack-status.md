---
name: devstack-status
description: Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular.
metadata:
  type: project
---

**Estado em 2026-12-14:**
- **Feito:** escopo v2 fechado em entrevista com o operador. Post-mortem do mesh e sete pesquisas salvos.
- **Camada de IA criada:** `AGENTS.md`, `CLAUDE.md`, `.claude/rules/` (só as regras com consumidor) e `.ai/memory/` ligado pelo `autoMemoryDirectory` local.
- **Código:** nenhum ainda.
- **Próximo passo:** o operador revisa o plano numa sessão nova **antes** de começar o M0. Não iniciar o M0 sem esse sim.
- **Pendências do M0** além do que o escopo lista:
  - hooks `ai-context-lint` e `adversarial-review` (D06), que são código e passam pelo delegate;
  - regras por caminho, escritas junto com cada ADR (D02).

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas. No mesh-identity, o status cresceu até 1.428 linhas, e isso foi um dos sinais de decadência ([[antipatterns]]).
