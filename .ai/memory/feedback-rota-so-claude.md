---
name: feedback-rota-so-claude
description: "Rota desde 2026-12-27: Claude implementa (Sonnet normal, Opus alto), agy com Gemini revisa, Claude revisa na falta de cota."
metadata:
  node_type: memory
  type: feedback
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-27
---
**Rota do operador desde 2026-12-27, para todas as levas do M0 ao M6:** o Claude implementa (Sonnet 5.6 no risco normal, Opus 5.6 no alto) e o agy com Gemini (`agy-review`) revisa. Sem cota do Gemini, revisa um Claude em contexto limpo: o operador aceitou aqui o revisor da família do autor.

**Why:** pedido do operador ao mandar implementar a devstack de ponta a ponta. Substitui a rota `flash` e `savant` de 2026-12-22, que continua no `config` do `delegate` para os outros projetos.

**How to apply:**
- O `delegate` não tem executor Claude: o cartão roda num subagente, na worktree dele, com o gate no host, a exceção no log (`delegate.py exception`) e o veredito (`record`).
- O sim de 2026-12-27 cobre as levas M0 a M6 e a abertura de cada marco. Param para o operador: o merge na `main`, tag e release, mudança no Windows, licença de terceiro, o que apaga dados e push, merge ou PR em repositório da org.
- Revisores em paralelo: cada um usa a sua pasta `mktemp -d`, guarda o caminho só numa variável de shell e apaga só por esse caminho. Em 2026-12-15, dois revisores do D06 gravaram o caminho num arquivo comum da scratchpad, e um apagou a pasta do outro.
- Sentinela de teste versionado não usa os termos da suíte do `check-terms` (`T_A`..`T_E` em `scripts/check-terms_testlib.sh`, montados aos pedaços), nem com prefixo ou sufixo: o caso F11 procura cada um, literal, nos arquivos versionados e faz o gate sair 1. O `FORBIDDEN_TERMS` de execução pode usar o `T_C`; o arquivo versionado nunca o escreve inteiro.

Ver [[feedback-push-end-of-batch]] e [[devstack-status]].
