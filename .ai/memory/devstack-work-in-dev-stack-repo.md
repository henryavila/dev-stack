---
name: devstack-work-in-dev-stack-repo
description: o trabalho da devstack fica neste repositório, limpo de termos da org; nunca gravar nem dar push no repositório privado da app-a
metadata:
  type: feedback
---

Planos, pesquisas e código da devstack são salvos, commitados e enviados só em `~/code/dev-stack` (henryavila/dev-stack). Nunca no repositório privado da app-a, e uma sessão da devstack não faz commit nem push nele.

**Why:** em 2026-12-14 os planos foram gravados no repositório da app-a, porque o v1 estava lá e citava a org. Depois houve uma tentativa de push do `development` dela, que levava 19 commits locais alheios. O operador reagiu: "O projeto está em dev-stack. Por que você está tentando fazer push da app-a?"

**How to apply:**
- Este repositório é público. Antes de cada commit, tirar o nome da org, os repositórios privados, hostnames, nomes de máquinas e domínios internos. Usar os nomes neutros da legenda em [[devstack-plan-location]].
- Detalhe privado que for indispensável: perguntar onde guardar antes de escrever.
- Vale também para `.ai/` e `.claude/`, que são versionados.
- Cartão que precisa mudar um repositório da org (D10, D40–D44 do escopo v2) roda numa sessão aberta naquele repositório, com o sim do operador (decisão 21). O plano da devstack só o lista e espera o resultado.
