# Planos

Os planos e as pesquisas da devstack. **Para executar, comece pelo `2026-12-23-execucao-restante.md`.**

- `2026-12-14-devstack.md`: plano v1. O escopo v2 substitui tudo, exceto o Objetivo.
- `2026-12-14-devstack-escopo.md`: escopo v2. É a fonte única de arquitetura, qualidade e marcos.
- `2026-12-14-devstack-postmortem-mesh.md`: por que o mesh decaiu e o risco de repetir.
- `2026-12-15-d05-decisoes-em-aberto.md`: os itens que o D05 deixou em aberto; todos decididos em 2026-12-22 e gravados nos ADRs.
- `2026-12-23-execucao-restante.md`: ordem, cartões e critério de fim do M0 ao M6, para um condutor de modelo menor; revisto em 2026-12-29 com o que a auditoria ensinou (seção 7).
- `archive/`: planos encerrados.
- `../research/2026-12-23-m1-desenho/`: os ADRs do M1 prontos para entrar com o código.
- `../research/2026-12-23-m2-a-m6-desenho/`: os do M2 ao M5, escritos antes do código do M1.
- `../research/2026-12-14-devstack/`: os relatórios de investigação em que os planos se apoiam (01–07) e a revisão adversarial do escopo v2 (08).

Este repositório é público. Nomes da organização e dos projetos dela foram trocados por nomes neutros:

| Nome neutro | O que é |
|---|---|
| `org` / `<org>` | a organização do time |
| `app-a` | aplicação Laravel principal, a primeira consumidora da devstack |
| `app-b` | aplicação Laravel legada, que compartilha o remoto com a `app-a` |
| `app-c` | site WordPress |
| `app-d`, `app-e` | repositórios pequenos, fora do escopo inicial |
| `app-f` | aplicação Laravel com Inertia e dois builds do Vite (`public/hot` e `public/inertia.hot`) |
| `maquina-trabalho`, `maquina-3` | máquinas do operador |
| `kit-ia` | kit de credenciais de um serviço interno de IA |
| `servico-x` | serviço interno com variáveis no `.env` |
| `<org>/team-dev-secrets` | repositório do cofre do time |
| `henryavila/mesh-workstation` | repositório pessoal **público** do operador; pode ser citado pelo nome |
| `<usuario>/<repo-pessoal>` | repositório pessoal privado de um dev (dotfiles e cofre pessoal). Nenhum arquivo da árvore cita o nome nem o slug real (decisão 22: só o histórico dos dois primeiros commits ainda os tem) |
