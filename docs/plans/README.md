# Planos e pesquisas

Os planos e as pesquisas da devstack, de 2026-12-14.

- `2026-12-14-devstack.md`: plano v1. O escopo v2 substitui as seções de decisões, arquitetura e fases.
- `2026-12-14-devstack-escopo.md`: escopo v2. É a fonte única de arquitetura, qualidade e marcos.
- `2026-12-14-devstack-postmortem-mesh.md`: por que o mesh decaiu e o risco de repetir.
- `research/2026-12-14-devstack/`: os sete relatórios de investigação em que os planos se apoiam.

Este repositório é público. Nomes da organização e dos projetos dela foram trocados por nomes neutros:

| Nome neutro | O que é |
|---|---|
| `org` / `<org>` | a organização do time |
| `app-a` | aplicação Laravel principal, a primeira consumidora da devstack |
| `app-b` | aplicação Laravel legada, que compartilha o remoto com a `app-a` |
| `app-c` | site WordPress |
| `app-d`, `app-e` | repositórios pequenos, fora do escopo inicial |
| `maquina-trabalho`, `maquina-3` | máquinas do operador |
| `kit-ia` | kit de credenciais de um serviço interno de IA |
| `servico-x` | serviço interno com variáveis no `.env` |
| `<org>/team-dev-secrets` | repositório do cofre do time |
