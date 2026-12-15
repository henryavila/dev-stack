---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  node_type: memory
  type: project
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-15T21:07:52.672Z
---

**Estado em 2026-12-15 (pausa pedida pelo operador):** M0; leva 4 na `main` (f80b222, CI verde); D06 em curso na `m0/d06`, local, sem push.
- **`m0/d06` = 6603d02:** 1º commit 770f943 (ADRs 0023/0024 com as escolhas do operador + ponteiros); DOM e SEC integrados por merge; c988389 com textos do orquestrador nos ADRs 0003/0023/0024; teste "Item/Event sem Secret". Gate 0.
- **Onda A:** DOM e SEC integrados. LIMITS aprovado em `m0/d06-limits` (3baf924), integra depois dos de código. LINT em `m0/d06-lint` (dbd79e3, rebase sobre c988389, gate 0): a revisão de contexto novo foi **interrompida** e precisa ser disparada de novo do zero.
- **Ondas seguintes:** B (OUT, PORTS) liberada, espera o sim do operador; depois C (CMD, KIT). Ordem de integração: DOM → SEC → OUT → PORTS → CMD → KIT → LIMITS → LINT. PR único `m0/d06` → `main`, com sim do operador.
- **Linhas do orquestrador na integração:** ADR 0021 e ADR 0024 (tabela de verificação) citam `scripts/limits/ceilings.tsv`; ADR 0001:97 tira o D05-29 do "Ainda não implementado"; juntar o `check-limits-sh_test.sh` mudado por LIMITS e LINT.
- **Cartões, modelo de revisão e vereditos** (fora do repo): `~/.local/share/devstack-orquestracao/2026-12-15-d06/` (`cards/next/`, `verdicts.md`). Worktrees dos executores em `.claude/worktrees/agent-*`.
- **D04:** resultado na `m0/d04-experimento` (9931623) e `exp/d04-ci`; faltam os ✋2/✋3 do operador, depois os ADRs 0003, 0012 e 0019.
- **ADRs:** 0001–0021 Propostos, 0022 Aceito; 0023/0024 só na `m0/d06`. Decisões do D05 em `.ai/plans/2026-12-15-d05-decisoes-em-aberto.md`.
- **Rota:** "Só Claude" ([[feedback-rota-so-claude]]); revisor usa pasta `mktemp -d` própria, só em variável de shell.
- **Pendente do operador:** `create.sh --refresh` e sonda do vsock; hash do `ssh-keygen.exe`; `allowed_signers` e ruleset (D05-01).

**Próximo:** redisparar a revisão do LINT; sim para a onda B; depois C, LIMITS, LINT e o PR do D06; fechar o D04.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
