---
paths:
  - "catalog/**"
  - "packs/**"
---

# Hooks do catálogo e dos packs

Vale ao criar ou mudar recurso declarativo ou hook em `catalog/` e `packs/`.

| Decisão | ADR |
|---|---|
| Prefira o driver em Go (apt, release do GitHub com SHA, mise, serviço, arquivo); escreva hook só onde não há driver | [0005](../../docs/adr/0005-hooks-como-processo.md) |
| Rode o hook como processo separado; nunca o carregue por `source` ou `.` | [0005](../../docs/adr/0005-hooks-como-processo.md) |
| Leia a entrada de env ou JSON e emita a saída em schema 1, com os códigos 0, 1 e 2 | [0005](../../docs/adr/0005-hooks-como-processo.md) |
| Mantenha o hook bash com no máximo 150 linhas e limpo no shellcheck | [0005](../../docs/adr/0005-hooks-como-processo.md) |
| Não use sudo no `check` | [0005](../../docs/adr/0005-hooks-como-processo.md) |
| Escreva no projeto só as saídas do step; nunca escreva em `~/.local/state/devstack` | [0005](../../docs/adr/0005-hooks-como-processo.md) |

## Antes de mudar

Mudar entrada, saída, códigos, teto de linhas ou a regra de sudo do hook pede ADR novo que substitui o 0005, e esta regra muda no mesmo commit (`keeping-rules-current`).
