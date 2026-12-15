---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  type: project
---

**Estado em 2026-12-15:** M0 em andamento; leva 2, sua limpeza e o D05 fechados; gate completo 0.
- **Leva 1:** D01A (`tools.sh`) e D02 (`check-terms.sh`).
- **Leva 2 (só Claude, executor e revisor Opus):** L1FIX, D01B (gate e hooks), D01C (limites, cobertura), D01D (SPEC e não-objetivos), D03A (governança), D03B (distro `devstack-agent`), D03C (assinatura SSH no WSL). Limpeza L2A/L2B/L2C em `2938f0f`.
- **D05 (só Claude, 5 grupos, revisor de contexto novo):** ADRs 0001–0021 **Propostos**, 0022 Aceito (coluna Decisão); 9 regras por caminho novas na tabela do `CLAUDE.md`; índice em `docs/adr/README.md`.
- **Decisões em aberto:** 89 itens em `.ai/plans/2026-12-15-d05-decisoes-em-aberto.md`, com 8 "para decidir primeiro". Um ADR só passa a Aceito quando o operador decide os itens dele.
- **Contagem da função (decisão 19, ADR 0015):** corpo ≤ 60, ou seja, até 62 linhas físicas contando a definição e a `}`; comentários contam.
- **Brechas medidas e registradas em ADR:** a árvore de `internal/` só recusa pacote de topo novo (0002); o cabeçalho de gerado do golangci aceita comentário antes e o `check-limits` não (0015); `terms-verifier` só confere o head (0016); `.awk` e hook sem extensão não medidos (0015).
- **Pendente do operador:** lista de termos fora do repo; `.github/allowed_signers` e ruleset; os itens de D05-01 a D05-26 antes de ligar o ruleset.
- **Não provado no D03B:** vsock até o 9P do Windows, NAT, OSC 52, OOBE do Ubuntu; suítes dependem de `unshare -r`.
- **Próximo:** o operador decide os itens prioritários; depois D04 (experimento do container e do bwrap, que fecha os ADRs 0003 e 0012), D06–D08 na ordem do escopo.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
