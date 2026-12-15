---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  type: project
---

**Estado em 2026-12-15:** M0 em andamento; leva 3 fechada.
- **Levas 1, 2 e 3 na `main`** (b4a1bf4), com a CI verde: gate, verificadores, governança, distro `devstack-agent`, assinatura SSH no WSL, sonda do vsock (D05-16), termos em cada commit do PR (D05-04/05), `.ai/memory/` na governança (D05-06), pacote exato (D05-28) e user namespace liberado no runner (D05-82).
- **ADRs:** 0001–0021 **Propostos**, 0022 Aceito; índice em `docs/adr/README.md`. Os 0014, 0016, 0017, 0018, 0019 e 0021 ficaram sem item em aberto e esperam o aceite do operador.
- **Decisões do D05:** 36 decididas em 2026-12-15, 59 em aberto em `.ai/plans/2026-12-15-d05-decisoes-em-aberto.md`. Todos os 15 de "Antes de ligar o ruleset" estão decididos (D05-02, 03, 07, 09, 13, 14, 17, 19, 23 e 90 a 95).
- **Já escrito:** bootstrap do primeiro commit assinado e principal público do `allowed_signers` no `docs/signing.md` (D05-92/93). A conferência de que o `verify-commit` aceita principal diferente do e-mail do committer é do operador, antes do primeiro `allowed_signers`.
- **Rota:** "Só Claude" (executor e revisor Opus, revisor de contexto novo), decidida pelo operador em 2026-12-15.
- **Pendente do operador:** lista de termos fora do repo; prova real da sonda do vsock; `.github/allowed_signers` e ruleset (D05-01).

**Próximo:**
1. Leva 4, de código: D05-07, 13, 19, 23, 90, 91, 94 e 95, mais os D05-18, 20, 21, 22, 24 e 26 que já estavam na lista. Onde muda cada um: seção "Próxima leva de código" do plano.
2. Prova real da sonda do vsock pelo operador, na distro, depois de atualizar a cópia de root pelo modo do D05-91.
3. Passo a passo do ruleset (D05-01, com os campos do D05-02 e 03) e o ruleset ligado pelo operador. Daí em diante as levas fecham por PR, com a aprovação assinada.
4. D04 e D06 (com o cartão de lints e o `Secret` mascarado). Os rascunhos do D04 e do D06 existem fora do repositório.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
