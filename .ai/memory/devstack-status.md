---
name: devstack-status
description: estado do projeto e próximo passo
metadata:
  node_type: memory
  type: project
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-25
---

**Estado em 2026-12-25:** M0; D06 na `main` pelo PR nº 1; e2e do D07 na `m0/decisoes`, enviada ao GitHub, cujo PR abre depois dos cartões do M0.
- **D06:** integrado na `main` em 2026-12-25 (merge `8c63aba`, a pedido do operador), com gate 0 e revisão de outra família em cada cartão. Regra N15: se o hello do D07 falhar, ele reabre. O `gatelint` está em 1500/1500 linhas: cartão que mexa nele pede ADR de limite.
- **Decisões:** nenhum ADR tem item em aberto. Os 36 do D05 e os dois do D04 são do operador (2026-12-22). O ADR 0025 item 9, o D08 (ADR 0013) e o desenho do M1 ao M5 são do orquestrador, por delegação do operador em 2026-12-23. 0001–0021 e 0023–0025 seguem Propostos; o aceite é do operador.
- **Execução:** `.ai/plans/2026-12-23-execucao-restante.md` dá a ordem; os cartões ficam fora do repositório, na pasta que ele cita. Quem conduz é um modelo menor, que não desenha.
- **D04 fechado:** H1, H2 e H3 medidos; Podman sem root no container; polkit testado no WSL e no runner (o ADR 0033 troca o polkit por sudoers; o operador confirma ao abrir o M3).
- **e2e (D07):** ADR 0025, suíte Go única que roda dentro do ambiente; o shell cria e destrói o container ou a distro descartável. Medido em 2026-12-23: container 7/7 (Podman sem root), distro WSL 9/9, com `e2e/linux/run.sh` e `e2e/windows/run.sh`. O job `e2e-linux` ainda não rodou na CI.
- **D08 e M1 a M6:** desenhados e com cartões, sem código. Os ADRs 0026–0030 e 0031–0039 estão em `.ai/research/2026-12-23-m1-desenho/` e `…-m2-a-m6-desenho/` e só entram em `docs/adr/` com o código (regra R5). Os do M2 em diante supõem nomes que o M1 vai criar: o `conduzir.sh base` confere.
- **Termos proibidos:** a lista real existe nesta máquina desde 2026-12-25 (arquivo padrão, montada pelo orquestrador a pedido do operador); árvore, commits novos e PR 1 deram 0. O segredo `FORBIDDEN_TERMS` foi gravado no GitHub em 2026-12-25, mas o `terms-verifier` só roda quando a política de Actions liberar o `governance.yml`. O gate das levas ainda usa um termo sentinela: quem confere a lista real é o pre-push.
- **Limites de autorização:** distro WSL descartável pode ser criada nesta máquina; mudar o Windows (CA, hosts, firewall, `.wslconfig`) nela pede o OK do operador. cada marco pede o sim do operador.
- **Pendente do operador:** `create.sh --refresh` e sonda do vsock; hash do `ssh-keygen.exe`; política de Actions que libere o `pull_request_target` do `governance.yml` (ADR 0017); `allowed_signers` e ruleset (D05-01); aceite dos ADRs.

**Próximo:** cartões do M0, fechar o M0, abrir o M1.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
