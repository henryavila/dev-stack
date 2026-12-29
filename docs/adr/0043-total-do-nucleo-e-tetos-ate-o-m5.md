# 0043. Total do núcleo e tetos por pacote até o M5

- **Status:** Proposto (2026-12-28)
- **Substitui:** os números que mudam: o teto total do [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) e do [ADR 0015](0015-limites-e-cobertura.md) e os tetos por pacote dos ADRs 0002, [0024](0024-analisador-proprio-do-gate.md) (`gatelint`), [0040](0040-tetos-por-pacote-medidos.md), [0041](0041-tetos-redistribuidos.md) e [0042](0042-teto-proprio-do-vault.md). O resto desses ADRs continua.
- **Origem:** medida do núcleo na `m2/d20` e o orçamento do M3 ao M5 (desenho do ADR 0032, item 13, em `.ai/research/2026-12-23-m2-a-m6-desenho/0032-php-e-catalogo.md`).
- **Quem decidiu:** o total é do operador. Ele foi avisado em 2026-12-27 e 2026-12-28 e não respondeu; em 2026-12-27 autorizou o orquestrador a tomar as decisões e relatá-las no fim. Este número foi decidido pelo orquestrador, sob essa autorização, e **confirmado pelo operador em 2026-12-28**.

## Contexto

O núcleo mede 13.602 linhas na base deste cartão e 13.967 com o M2-06, integrado na `m2/d20` enquanto este ADR era escrito, que soma 211 no `app`, 137 no `provider/vault`, 12 na raiz `provider` e 5 no `domain`. Faltam o fim do M2 (captura, edição e pessoas do cofre) e o M3 ao M5, orçados em 6.400 linhas de núcleo pela tabela do item 13 (mais 60 no `gatelint`). O teto de 15.000 (decisão 19) não os comporta.

## Decisão

**Teto total do núcleo: 21.000 linhas.** O que conta como núcleo não muda.

"Medido" é a base deste cartão, sem o M2-06. "Folga" é o teto novo menos o medido com o M2-06 e menos o orçamento; negativa, o orçamento não cabe no teto do pacote.

| Pacote | Medido | Com o M2-06 | Orçamento M3 ao M5 | Teto antes | Teto novo | Folga |
|---|---|---|---|---|---|---|
| `domain` | 725 | 730 | 150 | 800 | 900 | 20 |
| `config` | 1.906 | 1.906 | 900 | 1.910 | 2.700 | -106 |
| `resolve` | 173 | 173 | 150 | 240 | 350 | 27 |
| `plan` | 72 | 72 | 100 | 140 | 150 | -22 |
| `seal` | 1.014 | 1.014 | - | 1.050 | 1.050 | 36 |
| `state` | 845 | 845 | 350 | 900 | 1.100 | -95 |
| `host` | 231 | 231 | 150 | 250 | 400 | 19 |
| `host/real` | 931 | 931 | 200 | 940 | 1.050 | -81 |
| `provider` (raiz) | 41 | 53 | - | 150 | 150 | 97 |
| `provider/*`, sem o `vault` | 2.221 | 2.221 | 2.200 | 2.400, cada um até 700 | 4.200, cada um até 900 | -221 |
| `provider/vault` | 1.382 | 1.519 | - | 1.700 | 2.200 | 681 |
| `platform/*` | 2.978 | 2.978 | 1.200 | 2.980 | 4.100 | -78 |
| `app` | 946 | 1.157 | 900 | 1.300 | 2.200 | 143 |
| `ui/*` | 137 | 137 | 100 | 220 | 250 | 13 |
| **Núcleo** | **13.602** | **13.967** | **6.400** | **14.980** | **20.800** | **433** |
| `gatelint` (fora do núcleo) | 1.499 | 1.499 | 60 | 1.500 | 1.600 | 41 |

A soma da tabela é 20.800 e a reserva, 200. O "cada um" de `provider/*` sobe para 900 porque o `tool` já está em 700 de 700.

Continuam iguais: 400 linhas por arquivo, 60 por função, 150 por hook e cobertura mínima de 90,0%.

O sinal de alerta `crescimento` ([ADR 0030](0030-release-bootstrap-e-preflight.md)) passa a avisar com o núcleo acima de 21.000 linhas; as 5.000 linhas por semana não mudam.

## Como entra

Um commit só: este ADR, a linha no índice, a nota nos ADRs 0002, 0015, 0024, 0040, 0041 e 0042, as regras `architecture` e `gate`, `scripts/check-limits.sh`, `scripts/limits/ceilings.tsv`, o sinal de `scripts/sinais.sh` e `scripts/sinais/git.sh` e os testes deles.

## Como é verificado

- `scripts/check-limits_test.sh`: 21.000 linhas no núcleo passam e 21.001 falham.
- `scripts/check-limits-go_test.sh`: cada pacote e cada grupo no teto e uma linha acima, com o número do ADR na mensagem.
- `scripts/sinais_git_test.sh`: o sinal de crescimento fica `ok` com 21.000 e alerta com 21.001.

## Consequências

- O total comporta o medido e o orçamento (20.367), com 633 linhas até o teto. O fim do M2 (captura, edição e pessoas) não tem número próprio no item 13 e sai dessa sobra.
- Por pacote, o orçamento não cabe em `config`, `plan`, `state`, `host/real`, `provider/*` e `platform/*`: faltam 603 linhas ao todo. Quem passar do teto tira linhas de outro pacote por ADR, ou leva a pergunta ao operador.
- O cartão M3-01, que refaria a tabela com os números do fim do M2, deixa de ter o limite de 15.000; se ele a refizer, é por um ADR novo.

## Alternativa recusada e volta

- **Cortar funcionalidade para ficar em 15.000:** recusada pelo orquestrador; o que entra no produto é do operador, e cortar sem resposta dele mudaria o plano.
- **Para voltar atrás,** o operador recusa este ADR e manda reverter o commit que o trouxe: voltam 15.000 e a tabela anterior. Enquanto o núcleo e cada pacote couberem nos tetos antigos, o gate segue verde; depois disso, a volta pede antes o corte de funcionalidade, escolhida por ele.

**Mudança posterior:** o [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) sobe o teto total para 26.000, com a autorização do operador, e troca os tetos por pacote; os 21.000 deste ADR são história.

## Em aberto

A confirmação do total de 21.000 pelo operador.
