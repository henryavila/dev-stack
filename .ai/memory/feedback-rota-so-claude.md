---
name: feedback-rota-so-claude
description: "Rota das levas desde 2026-12-22: flash implementa, savant revisa; o flash revisa o que o savant escreveu."
metadata:
  node_type: memory
  type: feedback
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-15T17:25:10.490Z
---
**Rota do operador desde 2026-12-22:** o `flash` implementa e o `savant` revisa. Está gravada no escopo de usuário do `delegate` (`config show`), então vale para todos os projetos desta máquina. O que o `savant` escreveu quem revisa é o `flash`, porque o revisor nunca é da família do autor.

A rota Só Claude (exceção de 2026-12-15) acabou no mesmo dia.

**Why:** escolha do operador, em resposta à tabela que punha o `hy4-flash` primeiro.

**How to apply:**
- Antes de cada leva, mostrar a tabela tarefa → papel → modelo → executor → revisor e esperar o sim do operador.
- Revisores em paralelo: cada um usa a sua pasta `mktemp -d`, guarda o caminho só numa variável de shell e apaga só por esse caminho. Em 2026-12-15, dois revisores do D06 gravaram o caminho num arquivo comum da scratchpad, e um apagou a pasta do outro.
- Sentinela de teste versionado não usa os termos da suíte do `check-terms` (`T_A`..`T_E` em `scripts/check-terms_testlib.sh`, montados aos pedaços), nem com prefixo ou sufixo: o caso F11 procura cada um, literal, nos arquivos versionados e faz o gate sair 1. O `FORBIDDEN_TERMS` de execução pode usar o `T_C`; o arquivo versionado nunca o escreve inteiro.

Ver [[feedback-push-end-of-batch]] e [[devstack-status]].
