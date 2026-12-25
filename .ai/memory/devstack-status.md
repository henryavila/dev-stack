---
name: devstack-status
description: estado do projeto e próximo passo
metadata:
  node_type: memory
  type: project
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-22
---

**Estado em 2026-12-22:** M0; D06 inteiro na `m0/d06`, no PR para a `main` (o merge é do operador).
- **D06:** DOM, SEC, LIMITS, LINT, OUT, PORTS, `action` sai 1, CMD (`devstack version`) e KIT, cada um com gate 0 e revisão de outra família. O `gatelint` está em 1500/1500 linhas: cartão que mexa nele pede ADR de limite.
- **Regra N15:** o D06 fecha pelo check `gate` no SHA do PR; se o hello do D07 falhar, ele reabre.
- **Decisões do D05 e D04:** o operador decidiu em 2026-12-22 todos os itens abertos; o texto está na `m0/decisoes`, com o ADR 0025 (harness do e2e), e vai num PR depois deste.
- **Contrato com o motor antigo da app-a:** `.ai/research/2026-12-22-contrato-motor-antigo/`; o `doctor` dela já passa no schema 1.
- **ADRs:** 0022 Aceito; os outros Propostos, à espera do aceite do operador.
- **Pendente do operador:** `create.sh --refresh` e sonda do vsock; hash do `ssh-keygen.exe`; `allowed_signers` e ruleset (D05-01).

**Próximo:** merge do D06, D07 (e2e no container e no WSL), D08, abertura do M1.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
