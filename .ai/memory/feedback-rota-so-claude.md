---
name: feedback-rota-so-claude
description: "Rota das levas da devstack: a Só Claude (exceção de 2026-12-15) acabou no mesmo dia; a nova rota, sem Claude, espera o sim do operador."
metadata:
  node_type: memory
  type: feedback
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-15T17:25:10.490Z
---
A rota **Só Claude** (executor Opus em worktree própria, revisor Opus de contexto novo) valeu nas levas 2 a 4 do M0 e na onda A do D06, como exceção à regra global de revisor de outra família. **Acabou em 2026-12-15:** o operador encerrou o uso do Claude no projeto, e quem conduz agora é um modelo menor pelo runner do `delegate`.

**Rota proposta, à espera do sim do operador** (`.ai/plans/2026-12-15-m0-handoff.md`, seção 4): executor `hy4-flash` nos cartões OUT, PORTS e CMD e `codex` no KIT; revisores `codex-review` ou `flash-review`, sempre de família diferente do autor. O condutor não usa a própria família como executor.

**Why:** a exceção só existia porque o operador preferiu Opus nas duas pontas; sem Claude, volta a regra global (revisor de outra família, tabela antes de cada leva).

**How to apply:**
- Antes de cada leva, mostrar a tabela tarefa → papel → modelo → executor → revisor e esperar o sim do operador.
- Revisores em paralelo: cada um usa a sua pasta `mktemp -d`, guarda o caminho só numa variável de shell e apaga só por esse caminho. Em 2026-12-15, dois revisores do D06 gravaram o caminho num arquivo comum da scratchpad, e um apagou a pasta do outro.
- Sentinela de teste versionado não usa os termos da suíte do `check-terms` (`T_A`..`T_E` em `scripts/check-terms_testlib.sh`, montados aos pedaços), nem com prefixo ou sufixo: o caso F11 procura cada um, literal, nos arquivos versionados e faz o gate sair 1. O `FORBIDDEN_TERMS` de execução pode usar o `T_C`; o arquivo versionado nunca o escreve inteiro.

Ver [[feedback-push-end-of-batch]] e [[devstack-status]].
