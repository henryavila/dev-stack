---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  type: project
---

**Estado em 2026-12-15:** M0 em andamento; levas 4 e 5 em curso; decisões do D06 tomadas.
- **Levas 1, 2 e 3 na `main`**, com a CI verde: gate, verificadores, governança, distro `devstack-agent`, assinatura SSH no WSL, sonda do vsock (D05-16), termos em cada commit do PR (D05-04/05), `.ai/memory/` na governança (D05-06), pacote exato (D05-28) e user namespace liberado no runner (D05-82).
- **Leva 4 (L4A–L4D) em curso:** o código dos itens decididos do ruleset (seção "Próxima leva de código" do plano do D05).
- **Leva 5 (D04) em curso:** o experimento do container e do `bwrap`. O resultado decide D05-80 e 81 e o runtime do container (N16).
- **ADRs:** 0001–0021 **Propostos**, 0022 Aceito; índice em `docs/adr/README.md`. Sem item em aberto e à espera do aceite do operador: 0001, 0002, 0014, 0015, 0016, 0017, 0018, 0019 e 0021.
- **Decisões do D05:** 70 decididas em 2026-12-15, 36 em aberto, em `.ai/plans/2026-12-15-d05-decisoes-em-aberto.md`. As do D06 (D05-29 a 43, 49, 50, 51, 61, 65 a 68, 73 e os pontos novos D05-96 a 106) estão nos ADRs, com "Ainda não implementado (D06)" onde pedem código.
- **Processo do D06** (seção do plano): ADR 0023 antes dos cartões, PR único a partir da `m0/d06`, fechamento pelo gate e pelo check `gate` no SHA (o hello do D07 reabre o D06), posse de linhas nos ADRs.
- **Rota:** "Só Claude" (executor e revisor Opus, revisor de contexto novo), decidida pelo operador em 2026-12-15.
- **Pendente do operador:** lista de termos fora do repo; prova real da sonda do vsock; `.github/allowed_signers` e ruleset (D05-01).

**Próximo:**
1. ADR 0023 (assinaturas Go do D06, com a interface do `state`) e ADR 0024 (analisador do gate, `golang.org/x/tools/go/analysis`), com o aceite do operador.
2. Ondas do D06 na `m0/d06`, com o cartão de lints; PR único para a `main`.
3. Fechar a leva 4 e o D04; depois, os textos do D04 nos ADRs 0003, 0012 e 0019 e o D07 e o D08.
4. Prova real da sonda do vsock pelo operador, com o modo do D05-91; passo a passo do ruleset (D05-01) e o ruleset ligado. Daí em diante as levas fecham por PR, com a aprovação assinada.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
