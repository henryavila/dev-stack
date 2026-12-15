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
- Revisores em paralelo: cada um usa a sua pasta `mktemp -d`, guarda o caminho só numa variável de shell e apaga só por esse caminho. Em 2026-12-15, dois revisores do D06 gravaram o caminho num arquivo comum da scratchpad, e um apagou a pasta do outro.
- Sentinela de teste versionado não usa os termos da suíte do `check-terms` (`T_A`..`T_E` em `scripts/check-terms_testlib.sh`, montados aos pedaços), nem com prefixo ou sufixo: o caso F11 procura cada um, literal, nos arquivos versionados e faz o gate sair 1. O `FORBIDDEN_TERMS` de execução pode usar o `T_C`; o arquivo versionado nunca o escreve inteiro.

Ver [[feedback-push-end-of-batch]] e [[devstack-status]].
