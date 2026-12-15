---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  type: project
---

**Estado em 2026-12-15:** M0 em andamento; leva 4 na `main`; D04 e ADRs do D06 em curso.
- **Levas 1 a 4 na `main`**: gate, verificadores, governança (R3 por passo do `gate.sh`, workflows e lista do `shellcheck disable`; R4 com `gate` reservado), distro `devstack-agent` com o modo `--refresh` (D05-91), assinatura SSH no WSL com o hash do `ssh-keygen.exe` (D05-13), limites pelo shebang e de `.awk`, `tools.sh` validado antes de agir e CI em `ubuntu-26.04` (D05-19).
- **Leva 5 (D04) em curso:** experimento do container e do `bwrap` na branch descartável `exp/d04-ci`. O `bwrap` passa nos runners (24.04 só depois do `ci-userns`); o container ainda está em medição. Faltam os passos ✋2/✋3 do operador (distro descartável). O resultado decide D05-80 e 81 e o runtime do container (N16).
- **ADRs:** 0001–0021 **Propostos**, 0022 Aceito; índice em `docs/adr/README.md`. Os ADRs 0023 (assinaturas Go do D06) e 0024 (analisador do gate) estão em revisão, fora da `main`: entram como primeiro commit da `m0/d06`.
- **Decisões do D05:** 70 decididas, 36 em aberto, em `.ai/plans/2026-12-15-d05-decisoes-em-aberto.md`. As do D06 estão nos ADRs, com "Ainda não implementado (D06)" onde pedem código.
- **Rota:** "Só Claude" (executor e revisor Opus, revisor de contexto novo), decidida pelo operador em 2026-12-15.
- **Pendente do operador:** lista de termos fora do repo; `create.sh --refresh` na distro e prova real da sonda do vsock; hash do `ssh-keygen.exe` no `.versions`; `.github/allowed_signers` e ruleset (D05-01); itens em aberto do 0023/0024.

**Próximo:**
1. Aceite do operador nos itens em aberto do 0023 e do 0024; depois, ondas do D06 na `m0/d06` e PR único para a `main`.
2. Fechar o D04 e levar o resultado aos ADRs 0003, 0012 e 0019; depois o D07 e o D08.
3. Prova real da sonda do vsock; passo a passo do ruleset (D05-01) e o ruleset ligado. Daí em diante as levas fecham por PR, com a aprovação assinada.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
