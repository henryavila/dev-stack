---
paths:
  - "internal/seal/**"
  - "internal/provider/vault/**"
---

# Cofre

Vale ao mudar cifra, formato, identidade, destino ou verbo do cofre.

| Decisão | ADR |
|---|---|
| Segredo entra e sai como `domain.Secret`; `Reveal()` só no ponto que grava ou cifra | [0004](../../docs/adr/0004-tipo-secret.md), [0031](../../docs/adr/0031-cofre.md) |
| Nenhum verbo mostra valor: nem na diferença, nem no erro, nem com `--json` | [0031](../../docs/adr/0031-cofre.md) |
| Destino editado à mão só é sobrescrito por `vault apply --force`, com cópia | [0031](../../docs/adr/0031-cofre.md) |
| Mudar recipients recifra todos os `*.age` antes de gravar qualquer um, e exige uma chave de recuperação | [0031](../../docs/adr/0031-cofre.md) |
| O arquivo cifrado é lido até o fim antes de usar qualquer byte dele | [0031](../../docs/adr/0031-cofre.md) |

## Antes de mudar

Mudar formato em disco, tipo de item ou regra de sobrescrita pede ADR novo, com a leitura do formato anterior.
