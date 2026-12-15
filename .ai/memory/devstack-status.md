---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  node_type: memory
  type: project
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-15T21:07:52.672Z
---

**Estado em 2026-12-15 (Claude encerrado; passagem a um condutor menor):** M0; leva 4 na `main` (f80b222, CI verde); D06 em curso na `m0/d06` (6603d02), local, sem push.
- **Onde começar:** `.ai/plans/2026-12-15-m0-handoff.md` (feito × falta, ordem, branches, propostas) e os cartões em `~/.local/share/devstack-orquestracao/2026-12-15-d06/handoff/` (comece pelo `00-CONDUTOR.md`).
- **D06:** DOM e SEC integrados. LIMITS aprovado em `m0/d06-limits` (3baf924). LINT em `m0/d06-lint` (dbd79e3, gate 0) **sem revisão** (a anterior foi interrompida): cartão `10`.
- **Ordem proposta:** revisar LINT → integrar LIMITS e LINT → OUT e PORTS → CMD → KIT → PR único `m0/d06` → `main` (cartões `20`–`40`). O teste do provider falso com `NewObserver(host.ReadPorts)` passa do PORTS para o KIT (depguard).
- **Propostas à espera do sim do operador:** rota sem Claude ([[feedback-rota-so-claude]]); LIMITS e LINT antes dos cartões de código; o teste movido para o KIT.
- **D04:** medido na `m0/d04-experimento` (9931623); faltam os ✋2/✋3 do operador (H2, W4) e as decisões N16, D05-80, D05-81 e C6 (cartão `50`). Texto nos ADRs só depois do PR do D06.
- **D07 e D08:** não começaram; pedem decisões do operador (D05-74, N19, D05-76..79) e ADR antes de cartão (cartão `60`).
- **ADRs:** 0001–0021 Propostos, 0022 Aceito; 0023/0024 só na `m0/d06`.
- **Pendente do operador:** `create.sh --refresh` e sonda do vsock; hash do `ssh-keygen.exe`; `allowed_signers` e ruleset (D05-01); arquivo de termos `~/.config/devstack-dev/forbidden-terms.txt` ausente neste clone, e `core.hooksPath` não instalado.

**Próximo:** o operador aprova as propostas e a rota; o condutor segue o `00-CONDUTOR.md`.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
