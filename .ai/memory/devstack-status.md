---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  node_type: memory
  type: project
  originSessionId: 3dfa8126-0362-498e-b1b3-a36bcf2638d8
  modified: 2026-12-14T21:29:07.391Z
---

**Estado em 2026-12-14:** M0 em andamento.
- **Leva 1 do M0 (fechada):** `scripts/tools.sh` (D01A: Go 1.27.5, golangci-lint 2.16.0 e shellcheck 0.12.0 fixados por SHA-256 em `.tools/`) e `scripts/check-terms.sh` (D02: termos proibidos, falha fechada, sem revelar o termo). Ambos na `main`, com o gate verde depois do merge. Executor Savant, revisor Claude Sonnet, duas rodadas de correção cada.
- **Achados abertos para um cartão de limpeza:** 2 medium nos testes do D01A; no D02, SIGPIPE sai 141 em vez de 2, um teste do stderr do git que não falha, um comentário falso, e o caminho da lista impresso na mensagem de falha fechada. Os casos de termo no caminho do `TMPDIR` ou do repositório (pré-existentes) ainda pedem decisão sobre o modelo de ameaça.
- **Exceção registrada:** a leva 1 rodou na distro de trabalho; a decisão 25 (distro `devstack-agent`) vale a partir do D03.
- **Lição do delegate:** o revisor `claude-review` exige `bwrap` e `socat` no host (sandbox do Claude Code).
- **Próximo:** resto do D01 (`go.mod`, golangci, limites da decisão 19, comando único do gate, CI, fixtures que falham), D03–D08 na ordem do escopo.
- **Pendências do M0** além do escopo: hooks `ai-context-lint` e `adversarial-review` (D08), pelo delegate; regras por caminho junto com cada ADR (D05); antes do D11, o cartão no repositório da skill do delegate (orçamento por entrega e bloqueio por issue de sinal).

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas. No repositório pessoal, o status cresceu até 1.428 linhas, e isso foi um dos sinais de decadência ([[antipatterns]]).
