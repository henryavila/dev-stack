---
name: devstack-status
description: estado do projeto e próximo passo
metadata:
  node_type: memory
  type: project
  originSessionId: 04badf5a-c2c0-4d9e-b217-a07aec39bf85
  modified: 2026-12-29
---

**Estado em 2026-12-29:** M0 e M1 na `main` (PR nº 2, merge `a180b55`), com a CI verde, inclusive no Windows real. A tag `v0.1.0` não tem release: o job `publicar` falhou com tag anotada; a primeira release é a `v0.1.1`. M2 (`m2/d20`) escrito e auditado, à espera da CI no PR; M3 em curso (`m3/d30`, PHP; `m3/d31`, serviços).
- **Autorização do operador (2026-12-29):** implementar o plano até o fim, com as decisões recomendadas; push, PR e merge na `main` por marco, só com a CI verde (o `governance` fica fora), e uma release por marco. App-a só em branch local. Entrega travada fica com o PR aberto e a seguinte empilha. Rota em [[feedback-rota-so-claude]].
- **M0:** D07 (container 7/7, distro WSL 9/9, medidos aqui em 2026-12-23) e D08 integrados; gate com os testes de shell em paralelo (cerca de 100 s). Os jobs `e2e-linux` e `e2e-wsl` passaram na CI em 2026-12-29.
- **Execução:** `.ai/plans/2026-12-23-execucao-restante.md` dá a ordem; os cartões, o diário e o rastro de cada entrega ficam na pasta que ele cita, fora do repositório.
- **Decisões:** nenhum ADR tem item em aberto. 0001–0021 e 0023–0025 seguem Propostos; o aceite é do operador. O desenho do M1 ao M5 é do orquestrador, por delegação de 2026-12-23. Os ADRs 0026–0039 estão em `.ai/research/` e entram em `docs/adr/` com o código (regra R5).
- **Polkit:** trocado por sudoers com comando exato (ADR 0033), confirmado pelo operador em 2026-12-27.
- **M1:** no container, do `bootstrap.sh` ao site com cadeado em 97 s, e os casos de queda, `check` sem efeito e recusa. Na CI, 30 casos no Windows real. Falta provar: macOS, os sinais, a recusa do UAC, o logoff e a suspensão.
- **Trailer:** todo commit com data de committer a partir de 2026-12-29 leva `Entrega: <id>` (ADR 0030, item 7).
- **Teto:** o `gatelint` está em 1500/1500 linhas: cartão que mexa nele pede ADR de limite.
- **Termos proibidos:** a lista real está nesta máquina e no segredo do GitHub desde 2026-12-25. O gate do condutor usa um termo sentinela; quem confere a lista real são os hooks de commit e de push.
- **Limites de autorização:** distro WSL descartável pode ser criada nesta máquina; mudar o Windows nela (CA, hosts, firewall, `.wslconfig`) pede o OK do operador. No repositório da app-a, ler e trabalhar em branch própria pode; push, merge e PR lá pedem o sim dele.
- **Pendente do operador:** `create.sh --refresh` e sonda do vsock; hash do `ssh-keygen.exe`; política de Actions que libere o `pull_request_target` do `governance.yml` (ADR 0017); `allowed_signers` e ruleset (D05-01); aceite dos ADRs.

**Próximo:** fechar o M2-FINAL, abrir o PR do M2, juntar com a CI verde e lançar a `v0.2.0`; depois o M3; a ordem está na seção 2 do `.ai/plans/2026-12-23-execucao-restante.md`, e as regras que a auditoria ensinou, na seção 7.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
