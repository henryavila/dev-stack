---
paths:
  - "internal/seal/**"
  - "internal/provider/vault/**"
  - "internal/vaultdisk/**"
  - "internal/vaultgit/**"
---

# Cofre

Vale ao mudar cifra, formato, identidade, destino ou verbo do cofre.

| Decisão | ADR |
|---|---|
| Segredo entra e sai como `domain.Secret`; `Reveal()` só no ponto que grava ou cifra | [0004](../../docs/adr/0004-tipo-secret.md), [0031](../../docs/adr/0031-cofre.md) |
| Nenhum verbo mostra valor: nem na diferença, nem no erro, nem com `--json` | [0031](../../docs/adr/0031-cofre.md) |
| Só é "aplicado aqui" o valor de commit que o remoto tem e cuja gravação terminou, ou que o destino mostra igual à intenção; o resto é dúvida: sem terminal recusa, com terminal pergunta | [0031](../../docs/adr/0031-cofre.md), item 7 |
| Captura ou `apply` de um commit que o remoto não tem não muda o registro: fica em `pending`, que nasce antes de o `.age` ser gravado. "Chegou" (no ramo do cofre, depois da base), "se perdeu" e "espera" têm definição exata e saem só do `vaultgit.Fate` | [0031](../../docs/adr/0031-cofre.md), item 7 |
| Chave ou credencial de uma pessoa e a CA local nunca entram no cofre: pelo caminho no `validate`, pelo conteúdo na captura e no `edit`, sem flag que pule. A regra do nome `id_*` está no `config` e no `provider/vault`, e muda nos dois | [0031](../../docs/adr/0031-cofre.md), itens 3 e 7 |
| A pendência que chega, e só ela, descarta as mais velhas do mesmo destino; o destino visto igual ao cofre do remoto corrige as que esperam | [0031](../../docs/adr/0031-cofre.md), item 7 |
| Destino editado à mão só é sobrescrito por `vault apply --force`, com cópia | [0031](../../docs/adr/0031-cofre.md) |
| Mudar recipients recifra todos os `*.age` antes de gravar qualquer um, e exige uma chave de recuperação | [0031](../../docs/adr/0031-cofre.md) |
| Verbo que grava no cofre inteiro começa pelo `vaultgit.Clean`, e a recifragem não muda registro, pendência nem o que a captura vê | [0031](../../docs/adr/0031-cofre.md), item 7 |
| O arquivo cifrado é lido até o fim antes de usar qualquer byte dele | [0031](../../docs/adr/0031-cofre.md) |

## Antes de mudar

Mudar formato em disco, tipo de item ou regra de sobrescrita pede ADR novo, com a leitura do formato anterior.
