# Memória do projeto — devstack

> Índice: uma linha-ponteiro por memória; o conteúdo fica nos arquivos-tópico. O harness corta em 200 linhas; manter abaixo de 120.

## Estado e localização
- [Estado do projeto e próximo passo](devstack-status.md) — M0: leva 4 na main; D06 pausado na m0/d06 local (DOM e SEC integrados, LINT a revisar); D04 aguarda o operador
- [Onde ficam planos, pesquisas e docs](devstack-plan-location.md) — `.ai/` é do agente, `docs/` é humano; escopo v2 é a fonte única

## Regras do operador
- [Trabalho da devstack fica neste repo, limpo](devstack-work-in-dev-stack-repo.md) — repo público; nunca gravar nem dar push no repo da app-a
- [Como decidir escopo e arquitetura](feedback-scope-interview.md) — agentes em paralelo, entrevista, uma recomendação com custo e risco
- [Push ao fim de cada leva](feedback-push-end-of-batch.md) — leva fechada e gate verde: push da main sem perguntar
- [Rota Só Claude nas levas](feedback-rota-so-claude.md) — executor e revisor Opus de contexto novo; exceção à regra global, decidida em 2026-12-15

## Registro técnico
- [Antipadrões AP-1..AP-14](antipatterns.md) — consultado pelas regras e pelo hook adversarial-review; origem no post-mortem do mesh
