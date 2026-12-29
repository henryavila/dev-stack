# 0048. Total do núcleo em 26.000 e tetos por pacote até o M5

- **Status:** Proposto (2026-12-29)
- **Substitui:** os números que mudam: o teto total do [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) e os tetos por pacote dos ADRs 0043, [0044](0044-pacote-vaultgit.md) (`app`) e [0046](0046-pacote-vaultdisk.md) (`vaultgit`, `vaultdisk`, `provider/vault` e `provider/*`), o do `seal` ([0041](0041-tetos-redistribuidos.md)) e o da raiz `provider` ([0002](0002-dependencias-nucleo-e-teto-por-pacote.md)). O resto desses ADRs continua.
- **Origem:** medida do núcleo na `m2/d20` e o que o M3 já escrito nas outras branches gastou do orçamento do [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md).
- **Quem decidiu:** o operador autorizou a subida em 2026-12-29 ("Pode subir"). A divisão por pacote é do cartão M2-TETO3.

## Contexto

O núcleo mede 17.036 linhas na base deste cartão. Juntando a ele o M3-CONFIG e o M3-14, mede 18.335 (medido numa junção de teste das três branches). Dos 6.400 que o ADR 0043 orçou para o M3 ao M5, esses dois cartões gastaram 1.299 e faltam 5.101; com o que falta, o núcleo vai a cerca de 23.400, acima do teto de 21.000. O gasto também passou do previsto por pacote: a trava de serviços sozinha usou 305 das 350 linhas do `state`.

O operador disse em 2026-12-28 que o total não é o problema; arquivo e função curtos são.

## Decisão

**Teto total do núcleo: 26.000 linhas.** O que conta como núcleo não muda. Continuam iguais: 400 linhas por arquivo, 60 por função, 150 por hook e cobertura mínima de 90,0%.

"Medido" é a base deste cartão. "Na junção" é a junção de teste com o M3-CONFIG e o M3-14. "Orçamento" é o do ADR 0043, inteiro, porque nada do M3 está na base. "Folga" é o teto novo menos o medido e o orçamento; negativa, o orçamento não cabe no teto do pacote.

| Pacote | Medido | Na junção | Orçamento M3 ao M5 | Teto antes | Teto novo | Folga |
|---|---|---|---|---|---|---|
| `domain` | 745 | 745 | 150 | 900 | 950 | 55 |
| `config` | 1.940 | 2.131 | 900 | 2.700 | 2.700 | -140 |
| `resolve` | 173 | 220 | 150 | 350 | 400 | 77 |
| `plan` | 72 | 72 | 100 | 150 | 200 | 28 |
| `seal` | 1.046 | 1.046 | - | 1.050 | 1.150 | 104 |
| `state` | 845 | 1.150 | 350 | 1.100 | 1.500 | 305 |
| `host` | 231 | 241 | 150 | 400 | 450 | 69 |
| `host/real` | 931 | 1.048 | 200 | 1.050 | 1.300 | 169 |
| `provider` (raiz) | 118 | 118 | - | 150 | 200 | 82 |
| `provider/*`, sem o `vault` | 2.221 | 2.221 | 2.200 | 2.940, cada um até 900 | 4.600, cada um até 900 | 179 |
| `provider/vault` | 2.592 | 2.592 | - | 2.620 | 2.800 | 208 |
| `vaultgit` | 493 | 493 | - | 500 | 520 | 27 |
| `vaultdisk` | 640 | 640 | - | 640 | 660 | 20 |
| `platform/*` | 3.080 | 3.080 | 1.200 | 4.100 | 5.000 | 720 |
| `app` | 1.772 | 1.789 | 900 | 2.100 | 2.600 | -72 |
| `ui/*` | 137 | 137 | 100 | 250 | 250 | 13 |
| `manifest` | - | 401 | (do `config`) | - | 450, na junção | - |
| `tomlindex` | - | 211 | (do `config`) | - | 270, na junção | - |
| **Núcleo** | **17.036** | **18.335** | **6.400** | **21.000** | **25.280**, e 26.000 com os dois de baixo | |

As 720 linhas entre a soma desta branch (25.280) e o total ficam reservadas, por nome, para o `manifest` (450) e o `tomlindex` (270), que estão na `m3/d30` (ADRs 0045 e 0047). As linhas deles na tabela entram na junção. O `gatelint`, fora do núcleo, continua em 1.600.

As folgas negativas de `config` e `app` não impedem o que está escrito hoje. A do `config` é coberta pelo `manifest` e o `tomlindex`, que levaram para pacotes próprios parte do trabalho orçado nele. A do `app` fica em aberto: quem passar do teto tira linhas de outro pacote por ADR.

**Junção.** Os ADRs 0033 (`state` a 1.150 e `provider/*` a 4.150), 0045 (`config` a 2.300 e `resolve` a 300) e 0047 (`config` a 2.250 e `provider/*` a 3.980) mudam a mesma tabela em outras branches. **Este ADR prevalece sobre os números deles:** ficam `state` 1.500, `provider/*` 4.600, `config` 2.700 e `resolve` 400. As linhas `manifest` (450) e `tomlindex` (270) e tudo o mais que esses ADRs decidem continuam.

O sinal de alerta `crescimento` ([ADR 0030](0030-release-bootstrap-e-preflight.md)) passa a avisar com o núcleo acima de 26.000 linhas; as 5.000 linhas por semana não mudam.

## Como entra

Um commit só: este ADR, a linha no índice, as notas nos ADRs 0002, 0015, 0024, 0030, 0040 a 0044 e 0046, as regras `architecture` e `gate`, `scripts/check-limits.sh`, `scripts/limits/ceilings.tsv`, o sinal de `scripts/sinais.sh` e `scripts/sinais/git.sh` e os testes deles.

## Como é verificado

- `scripts/check-limits_test.sh`: 26.000 linhas no núcleo passam e 26.001 falham.
- `scripts/check-limits-go_test.sh`: cada pacote e cada grupo no teto e uma linha acima, com o número do ADR na mensagem.
- `scripts/sinais_git_test.sh`: o sinal de crescimento fica `ok` com 26.000 e alerta com 26.001.

## Consequências

- O total comporta o medido na junção e o que falta do orçamento (23.436), com 2.564 linhas até o teto. Os tetos por pacote somam mais que isso: a margem está distribuída neles.
- O `vaultgit` e o `vaultdisk` ficam com 27 e 20 linhas livres: um verbo ou campo novo do cofre pede divisão ou outro ADR.

## Alternativa recusada e volta

- **Ficar em 21.000 e cortar funcionalidade:** o operador autorizou a subida.
- **Para voltar atrás,** reverte-se o commit que trouxe este ADR: voltam 21.000 e a tabela anterior. Depois que o núcleo ou um pacote passar dos tetos antigos, a volta pede antes o corte de funcionalidade, escolhida pelo operador.

## Em aberto

Nenhum item.
