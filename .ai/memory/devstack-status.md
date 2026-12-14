---
name: devstack-status
description: Estado do projeto devstack, com o que está feito e o próximo passo. Reescrever, não acumular.
metadata:
  type: project
---

**Estado em 2026-12-14:**
- **Feito:** escopo v2 fechado em entrevista com o operador. Post-mortem do mesh e oito relatórios em `.ai/research/2026-12-14-devstack/` (01–08).
- **Camada de IA criada:** `AGENTS.md`, `CLAUDE.md`, `.claude/rules/` (só as regras com consumidor) e `.ai/memory/` ligado pelo `autoMemoryDirectory` local.
- **Código:** nenhum ainda.
- **Revisão adversarial:** sete rodadas (Codex, Savant, Opus, Hy4 flash); todos os achados aplicados e registrados no relatório 08. Na sexta, o escopo v2 foi reescrito numa passada só (decisões 25, agentes na distro WSL `devstack-agent` sem interop, e 26, PR de fork não entra); na sétima, o M0 ficou D01–D08 e o M1 D10–D16, na ordem de execução.
- **Nome do repositório pessoal:** neutralizado em toda a árvore (`<repo-pessoal>`); o histórico não é reescrito (decisão 22).
- **Decisões por padrão:** todas confirmadas pelo operador em 2026-12-14. Revisões do plano encerradas.
- **Próximo passo:** o M0, que começa com o sim do operador.
- **Pendências do M0** além do que o escopo lista:
  - hooks `ai-context-lint` e `adversarial-review` (D08), que são código e passam pelo delegate;
  - regras por caminho, escritas junto com cada ADR (D05);
  - antes do D11: cartão no repositório da skill do delegate (orçamento por entrega e bloqueio por issue de sinal).

Este arquivo é reescrito a cada mudança de fase e tem no máximo 30 linhas. No repositório pessoal, o status cresceu até 1.428 linhas, e isso foi um dos sinais de decadência ([[antipatterns]]).
