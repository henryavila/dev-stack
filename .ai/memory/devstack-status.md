---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  node_type: memory
  type: project
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-16
---

**Estado em 2026-12-16:** M0; D06 integrado na `m0/d06` (87012de, local, sem push): DOM, SEC, LIMITS e LINT aprovados. Gate da árvore integrada no host: 0. `gatelint` em 1500/1500 linhas (teto do ADR 0024, folga 0).
- **Leva fechada:** D06-LINT, duas rodadas de correção com `savant` executando e `codex-review` revisando; a rev-6 deu 0 MAJOR (1 MEDIUM, 3 MINOR em aberto).
- **Próxima leva:** D06-OUT e D06-PORTS (`handoff/20`, `21`), depois CMD (`30`), KIT (`31`) e o PR único `m0/d06` → `main` (`40`).
- **Em aberto do LINT (próxima leva):** F04 MEDIUM `scripts/gate/gatelint.sh:57` (módulos Go ignora falha de escrita); F01 MINOR `rules.awk:42` (heredoc com hífen); F02 MINOR `rules.awk:126` (barra dupla/EOF); F03 MINOR `gatelint/secsink.go:57` (receptor de `t.Run`).
- **Decisão pendente:** teto do `gatelint` sem folga; novo cartão no `gatelint` pede ADR de limite com o operador.
- **D04:** medido na `m0/d04-experimento` (9931623); faltam os ✋2/✋3 do operador e as decisões N16, D05-80, D05-81 e C6 (cartão `50`).
- **D07/D08:** não começaram; pedem decisões do operador e ADR (cartão `60`).
- **Pendente do operador:** `allowed_signers` e ruleset (D05-01); `create.sh --refresh` e sonda do vsock; hash do `ssh-keygen.exe`.

**Próximo:** o operador aprova a onda B (OUT+PORTS); o condutor segue o `00-CONDUTOR.md`.
