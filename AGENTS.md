# devstack — roteador para agentes

Este repositório tem **um** contrato de projeto. Claude Code, Codex, OpenCode e qualquer outro agente se adaptam a ele. Nenhum arquivo de ferramenta pode reescrever ou copiar regra.

## Ao iniciar (todas as ferramentas)

Leia, a partir da raiz do repositório e nesta ordem:

1. `CLAUDE.md`: estado, HARD GATES e a tabela de qual regra ler.
2. `.ai/memory/MEMORY.md`: índice da memória. Abra um tópico só quando ele for relevante.
3. Antes de editar: todo `.claude/rules/*.md` cujo `paths:` casa com os arquivos que você vai tocar, mais as regras sem `paths:`, que valem sempre.

Executor de cartão: o cartão manda no escopo, mas não revoga os HARD GATES. Se o cartão contradiz uma regra, pare e diga qual.

## Fonte de verdade

| Tipo | Caminho |
|---|---|
| Entrada e roteamento | `CLAUDE.md` |
| Regras | `.claude/rules/*` |
| Memória | `.ai/memory/*` |
| Planos | `.ai/plans/*` (o escopo vigente está indicado no `CLAUDE.md`) |
| Decisões de arquitetura | `docs/adr/*` (a partir do M0) |

`docs/` é leitura humana. Não crie prompt, plano, handoff nem estado de agente lá.

## Notas por ferramenta

- **Codex / OpenCode:** mesma fonte de verdade. Ferramenta que só existe no Claude (hooks, MCP) não tem equivalente garantido. Diga qual checagem não rodou; não afirme que rodou.
- **Caminhos:** nada de caminho absoluto de máquina em arquivo versionado. A raiz sai de `git rev-parse --show-toplevel`.
- **Repositório público:** antes de escrever em qualquer arquivo versionado, confira que não entra nada da org (ver HARD GATES no `CLAUDE.md`).
