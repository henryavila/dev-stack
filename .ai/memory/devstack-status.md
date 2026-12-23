---
name: devstack-status
description: estado do projeto e próximo passo
metadata:
  node_type: memory
  type: project
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-22
---

**Estado em 2026-12-22:** M0; D06 no PR nº 1 para a `main`; leva do D07 em curso.
- **D06:** completo na `m0/d06`, com gate 0 e revisão de outra família em cada cartão; o merge é do operador. Regra N15: se o hello do D07 falhar, ele reabre. O `gatelint` está em 1500/1500 linhas: cartão que mexa nele pede ADR de limite.
- **Decisões:** os 36 itens em aberto do D05 e os dois do D04 foram decididos pelo operador em 2026-12-22 e estão nos ADRs. Nenhum ADR tem item em aberto; 0001–0021 seguem Propostos e o aceite é do operador.
- **D04 fechado:** H1, H2 e H3 medidos; Podman sem root no container; polkit testado no WSL e no runner.
- **e2e (D07):** ADR 0025, suíte Go única que roda dentro do ambiente; o shell cria e destrói o container ou a distro descartável.
- **D08:** não começou.
- **Limites de autorização:** distro WSL descartável pode ser criada nesta máquina; mudar o Windows (CA, hosts, firewall, `.wslconfig`) nela pede o OK do operador. M4 a M6 pedem o sim do operador.
- **Pendente do operador:** `create.sh --refresh` e sonda do vsock; hash do `ssh-keygen.exe`; `allowed_signers` e ruleset (D05-01); aceite dos ADRs.

**Próximo:** fechar o D07, D08, abertura do M1.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
