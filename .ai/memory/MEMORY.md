# Memória do projeto — devstack

> Índice: uma linha-ponteiro por memória; o conteúdo fica nos arquivos-tópico. O harness corta em 200 linhas; manter abaixo de 120.

## Estado e localização
- [Estado do projeto e próximo passo](devstack-status.md) — M0 e M1 prontos localmente em 2026-12-28, M2 em curso; branches empilhadas, CI só no fim do plano
- [Onde ficam planos, pesquisas e docs](devstack-plan-location.md) — `.ai/` é do agente, `docs/` é humano; escopo v2 é a fonte única

## Regras do operador
- [Trabalho da devstack fica neste repo, limpo](devstack-work-in-dev-stack-repo.md) — repo público; na app-a, só branch e worktree próprias, sem push
- [Como decidir escopo e arquitetura](feedback-scope-interview.md) — agentes em paralelo, entrevista, uma recomendação com custo e risco
- [Push ao fim de cada leva](feedback-push-end-of-batch.md) — suspenso até o fim do plano: sem push nem CI por etapa (2026-12-27)
- [Rota das levas](feedback-rota-so-claude.md) — Claude implementa, agy (Gemini) revisa; vale para o M0 ao M6 desde 2026-12-27

## Registro técnico
- [Antipadrões AP-1..AP-14](antipatterns.md) — consultado pelas regras e pelo hook adversarial-review; origem no post-mortem do mesh
