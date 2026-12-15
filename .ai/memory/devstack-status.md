---
name: devstack-status
description: "Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular."
metadata:
  type: project
---

**Estado em 2026-12-15:** M0 em andamento; leva 2 e sua limpeza fechadas e na main, gate completo 0.
- **Leva 1:** D01A (`tools.sh`) e D02 (`check-terms.sh`).
- **Leva 2 (só Claude, exceção M0-LEVA2, executor e revisor Opus):** L1FIX (limpeza da leva 1), D01B (`gate.sh`, hooks pre-commit/pre-push, CI com `--ci`), D01C (`check-limits`, `check-coverage`, shfmt 3.15.0), D01D (SPEC e `check-nongoals`), D03A (`check-governance` + workflow), D03B (distro `devstack-agent`; token conferido pelo operador fora da distro), D03C (assinatura SSH no WSL).
- **Contagem da função (decisão 19):** linhas entre a definição e a `}` final, comentários incluídos.
- **Pendente do operador:** criar a lista de termos fora do repo (sem ela o gate local sai 2); commitar `.github/allowed_signers` e ligar o ruleset (check obrigatório, branch atualizada ou merge queue, origem do check); decidir `.ai/memory` como governança, convenção "disable justificado" contra o R3, termo em mensagem de commit/tag ou nome de ref (o pre-push só confere a árvore), push na main sem conferência de termos na CI.
- **Limpeza da leva 2 (fechada, `2938f0f`):** L2A (pre-push só exclui o remoto de destino, recusa objeto não-commit; check-coverage com alvo fixo; PowerShell; modos 755/644), L2B (CgoPkgConfig, container/wp, symlink quebrado; `kind` fora por falso positivo), L2C (R4 com aspas, YAML não suportado falha fechado, testdata .sh; `appendWindowsPath` pela primeira ocorrência).
- **Limites aceitos:** pre-push mede "novo" pelas refs de rastreio locais; R4 recusa `needs: [` multilinha com `]` raso; `.awk` não medido pelo check-limits (ADR no D05).
- **Não provado no D03B:** vsock até o 9P do Windows, NAT, OSC 52, OOBE do Ubuntu; suítes dependem de `unshare -r`.
- **Próximo:** D05 (ADRs das ferramentas e regras por caminho do gate), depois D04, D06–D08 na ordem do escopo.

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas ([[antipatterns]]).
