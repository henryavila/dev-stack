---
paths:
  - ".ai/**"
  - "docs/**"
  - "AGENTS.md"
  - "CLAUDE.md"
---

# Onde cada artefato mora

| Artefato | Onde | Regra |
|---|---|---|
| Plano de agente | `.ai/plans/AAAA-MM-DD-feature.md` | O desenho e a implementação de uma feature usam o mesmo nome. Plano encerrado vai para `.ai/plans/archive/`. |
| Pesquisa | `.ai/research/AAAA-MM-DD-tema/` | É a entrada de um plano, e o plano cita a pasta. |
| Memória | `.ai/memory/` | Um tópico por fato. O índice `MEMORY.md` tem no máximo 120 linhas, com uma linha-ponteiro por tópico. Plano nunca vai para a memória. |
| Status | `.ai/memory/devstack-status.md` | No máximo 30 linhas. É reescrito a cada fase, não acumulado. |
| ADR | `docs/adr/NNNN-titulo.md` | Imutável depois de aceito. Uma decisão nova substitui a antiga e cita qual. |
| SPEC, contratos, notas do Mac | `docs/` | Leitura humana. |
| Prompt, handoff, cartão, estado de runner | nunca em `docs/` | O estado do delegate (`.atomic-skills/`) fica fora do git. |

**Repositório público:** `.ai/` e `.claude/` também são publicados. Use nomes neutros (`.ai/plans/README.md`).
