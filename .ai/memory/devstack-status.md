---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  node_type: memory
  type: project
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-15T21:07:52.672Z
---

**Estado em 2026-12-22:** M0; D06 em curso na `m0/d06` (c883a02), local, sem push.
- **D06 integrado:** DOM, SEC, LIMITS e LINT, gate 0. `gatelint` em 1500/1500 linhas: cartão que mexa nele pede ADR. Sobram do LINT 1 MEDIUM e 3 MINOR (`verdicts.md`).
- **D06 à espera de revisão:** OUT (`m0/d06-out`, d92cc5d) e PORTS (`m0/d06-ports`, e96cd91), autor `savant`, gate 0 no host. O Codex recusa o modelo da conta; usar outro revisor.
- **Falta no D06:** CMD, KIT, integração e o PR único `m0/d06` → `main`. Cartões `20` a `40` em `~/.local/share/devstack-orquestracao/2026-12-15-d06/handoff/`.
- **Contrato com o motor antigo da app-a:** revisto em `.ai/research/2026-12-22-contrato-motor-antigo/`. O C1 (`action` sai 1) muda `domain.ExitFor` e espera o operador, antes do PR do D06.
- **D04:** medido na `m0/d04-experimento` (9931623); faltam os ✋2/✋3 do operador e as decisões N16, D05-80, D05-81 e C6 (cartão `50`).
- **D07 e D08:** não começaram; pedem decisões do operador e ADR (cartão `60`).
- **ADRs:** 0001–0021 Propostos, 0022 Aceito; 0023/0024 só na `m0/d06`.
- **Pendente do operador:** `create.sh --refresh` e sonda do vsock; hash do `ssh-keygen.exe`; `allowed_signers` e ruleset (D05-01); lista de termos e `core.hooksPath` ausentes neste clone.

**Próximo:** sim do operador para o C1 e a rota; revisar OUT e PORTS; depois CMD, KIT e o PR.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
