# 0042. Teto próprio para o provider do cofre

- **Status:** Proposto (2026-12-28)
- **Substitui:** nenhum. Muda a regra da linha com `/*` do [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) (D05-30), a linha `domain` do [ADR 0040](0040-tetos-por-pacote-medidos.md) e a linha `provider/*` do [ADR 0041](0041-tetos-redistribuidos.md).
- **Origem:** medida do `provider/vault` no cartão M2-05. Decidido pelo orquestrador em 2026-12-28, por delegação do operador.

## Contexto

O `internal/provider/vault` mede 1.292 linhas (1.094 só de código) com observar, aplicar e atualizar o clone, e o teto é 700 por subpacote de `provider/*`. O tamanho vem do que protege o dado: caminho sem link, queda entre a gravação e o registro, edição local que nunca se perde. Os cartões M2-06, M2-07 e M2-08 ainda escrevem nele. Um segundo pacote exigiria abrir o `seal`, que mexe com segredo aberto, a mais um importador.

## Decisão

**Linha própria.** O subpacote com linha exata na tabela segue só ela: fica fora da soma do grupo `/*` e do limite de cada um, com a linha dele declarada antes ou depois da do grupo. Sem linha própria, nada muda.

| Linha | Medido | Teto antes | Teto novo |
|---|---|---|---|
| `provider/vault` | 1.292 | 700 (o de cada um em `provider/*`) | 1.700 |
| `provider/*`, sem o `vault` | 2.221 | 4.000, cada um até 700 | 2.400, cada um até 700 |
| `domain` | 725 | 900 | 800 |

As outras linhas não mudam. **A soma da tabela continua em 14.980 e o teto total, em 15.000 linhas** (decisão 19).

## Como entra

Um commit só: este ADR, a linha no índice, as regras `architecture` e `gate`, `scripts/check-limits.sh`, `scripts/limits/ceilings.tsv` e o teste que os confere.

## Como é verificado

`scripts/check-limits-go_test.sh`: o `vault` passa em 1.700 e falha em 1.701; o mesmo tanto noutro subpacote é achado contra 700; o `vault` cheio não entra na soma do grupo, que passa em 2.400 e falha em 2.401; a linha própria antes ou depois da do grupo dá o mesmo resultado; o `domain` passa em 800 e falha em 801.

## Consequências

- O `vault` fica com 408 linhas livres para os cartões M2-06, M2-07 e M2-08.
- A mensagem do verificador cita o ADR 0042 no `vault`, no `domain` e em `provider/*`, na soma e em cada um.
- O total de 15.000 não comporta o orçamento do M3 ao M5 (ADR 0032, item 13). Essa pergunta vai ao operador na abertura do M3.

## Alternativas descartadas

- **Segundo pacote para o cofre:** abriria o `seal`, que mexe com segredo aberto, a mais um importador.
- **Enxugar o `vault`:** o tamanho vem do que protege o dado; tirar é voltar a poder perdê-lo.
- **Subir o teto total:** é decisão do operador, e a soma da tabela cabe nos 15.000 atuais.

**Mudança posterior:** o [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) sobe o teto total para 21.000 e troca os números desta tabela. A linha própria continua valendo. O [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) sobe para 26.000 e troca os números de novo.

## Em aberto

Nenhum item.
