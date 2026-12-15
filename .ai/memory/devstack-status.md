---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  type: project
---

**Estado em 2026-12-15:** M0 em andamento; leva 3 fechando.
- **Levas 1 e 2 e D05:** gate, verificadores, governança, distro `devstack-agent` e assinatura SSH no WSL na `main`; ADRs 0001–0021 **Propostos**, 0022 Aceito; índice em `docs/adr/README.md`.
- **Leva 3** junta as L3A (sonda do vsock no `verify.sh`, D05-16), L3B (termos em cada commit do PR, mensagens, refs, cabeçalhos e título e descrição do PR, D05-04/05), L3C (`.ai/memory/` na governança, D05-06), L3D (`gate-packages.txt` com pacote exato e grafo do `go list`, D05-28) e L3E (user namespace liberado no runner antes do gate, D05-82). Mais um commit só de documentação com as decisões e os textos atrasados.
- **CI:** o job `gate` estava vermelho desde a leva 2 (o runner não libera user namespace sem privilégio e quatro casos da suíte do ambiente da distro falhavam). A L3E corrige.
- **Decisões do D05:** 21 decididas em 2026-12-15 (8 prioritárias, o D05-82 e um lote de 12 pela recomendação); 74 em aberto em `.ai/plans/2026-12-15-d05-decisoes-em-aberto.md`. ADR só vira Aceito quando todos os itens dele forem decididos.
- **Ratificado:** a extensão do verificador de termos aos cabeçalhos e ao título e descrição do PR (ADR 0016).
- **Limite registrado:** `GOMODCACHE` de ambiente dentro da raiz com symlink para `testdata/` e `go.sum` forjado escapa do passo de pacotes no hook local; na CI sai 2 (ADR 0002).
- **Pendente do operador:** lista de termos fora do repo; `.github/allowed_signers` e ruleset (D05-01), depois da prova real da sonda do vsock na distro.

**Próximo:**
1. Push da leva 3 com a CI conferida verde.
2. Decisões restantes do ruleset: D05-02, 03, 07, 09, 13, 14, 17, 19 e 23, mais os novos D05-90 a 95 (nome `gate` no R4, atualizar a cópia de root do `verify.sh`, bootstrap da assinatura, principal público do `allowed_signers`, edição do `gate.sh` no R3, `defaults: shell:` no `ci.yml`).
3. Próxima leva de código: D05-18, 20, 21, 22, 24 e 26.
4. D04 e D06 (com o cartão de lints e o `Secret` mascarado). Os rascunhos do D04 e do D06 existem fora do repositório.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
