---
name: feedback-rota-so-claude
description: "Na devstack, as levas usam a rota Só Claude (executor Opus, revisor Opus de contexto novo), como exceção à regra global de revisor de outra família."
metadata:
  node_type: memory
  type: feedback
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-15T17:25:10.490Z
---

Nas levas da devstack, a rota é **Só Claude**: executor Opus numa worktree própria e revisor Opus com contexto novo, que não viu o trabalho do executor. Neste projeto, isso substitui a regra global de revisor de outra família pelo runner do `delegate`.

**Why:** o operador decidiu em 2026-12-15, depois de as levas 2 e 3 do M0 rodarem assim. A pergunta citou a regra global de forma explícita, e mesmo assim ele escolheu "Manter Só Claude" em vez de "Delegate com outra família".

**How to apply:**
- Antes de cada leva, continue mostrando a tabela tarefa → papel → modelo → executor → revisor e espere o sim do operador.
- A rota desta exceção já vem preenchida na tabela.
- Os revisores têm contexto novo e seguem o roteiro de revisão do cartão.
- Vale só para este repositório. Em outros, a regra global continua valendo.

Ver [[feedback-push-end-of-batch]] e [[devstack-status]].
