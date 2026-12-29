# 0041. Tetos redistribuídos para a plataforma e o cofre

- **Status:** Proposto (2026-12-28)
- **Substitui:** nenhum. Muda seis linhas da tabela do [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) (D05-30) e duas do [ADR 0040](0040-tetos-por-pacote-medidos.md), e reserva o número do `seal`.
- **Origem:** medida do núcleo depois dos cartões M1-22 e M2-01, refeita para `platform/*` depois do M1-PROD e dos adaptadores da `m1/d14`. Decidido pelo orquestrador em 2026-12-28, por delegação do operador.

## Contexto

O adaptador `linux` media 1.952 linhas, e a tabela dá 2.000 para `linux`, `wsl` e `macos` juntos. O que passou da conta foi o conserto depois de queda: arquivos de root, chave do site e `/etc/hosts` no container. O M1-PROD levou o `linux` a 2.012 linhas, com a espera do reload do nginx; somado ao que a `m1/d14` acrescenta ao grupo, são 2.958. O `internal/seal` mede 492 de 500 linhas só com o formato do cofre, e ainda falta o leitor de `.env` e de JSON. Do outro lado, `plan`, `resolve` e a CLI usam uma fração do que receberam.

## Decisão

| Pacote | Medido | Teto antes | Teto novo |
|---|---|---|---|
| `platform/*` | 2.958 (2.012 no `linux`) | 2.000 | 2.980 |
| `seal` | 1.012 | 500 (ADR 0031) | 1.050 |
| `provider/*` | 1.393 em quatro | 4.500, cada um até 700 | 4.000, cada um até 700 |
| `plan` | 72 | 700 | 140 |
| `host/real` | 931 | 800 | 940 |
| `resolve` | 173 | 500 | 240 |
| `config` | 1.903 | 1.800 | 1.910 |
| `ui/*` | 137 | 600 | 220 |

Em 2026-12-28, com o leitor de `.env`, o JSON e as impressões digitais prontos (cartão M2-02), o `seal` mediu 885 linhas e não coube nos 800 da primeira versão deste ADR. O teto dele foi a 950, com as 150 linhas tiradas do `plan` (de 300 para 200) e do `resolve` (de 400 para 350), que usam menos da metade do que têm. No mesmo dia, a correção pedida pela revisão (o phpdotenv até a 5.7.0, o valor que o bash executaria e o limite de tamanho) levou o pacote a 1.012 linhas. O teto foi a 1.050, com 100 linhas tiradas da `ui/*` (de 400 para 300, medidas 137). O `seal` não cresce mais: o que faltar vai para outro cartão.

Ainda no mesmo dia, o `config` recebeu ao mesmo tempo o cofre (M2-04) e o leitor do `devstack.lock` (M1-42), feitos em branches paralelas, e mediu 1.903 linhas para um teto de 1.800. O teto dele foi a 1.910, com 110 linhas tiradas do `resolve` (de 350 para 240, medidas 173).

Com a leitura do terminal (`Prompt` e a chamada com `TTY`) e o `Lstat` (cartão M2-03), o `host/real` mediu 800 linhas de 800. O teto dele foi a 860, com 60 linhas tiradas do `plan` (de 200 para 140, medidas 72). A correção pedida pela revisão (o resto de um segredo colado não pode chegar ao shell, a leitura sem bloqueio e as teclas de controle) levou o pacote a 931 linhas. O teto foi a 940, com 80 linhas tiradas da `ui/*` (de 300 para 220, medidas 137).

Em 2026-12-29, na `m1/d15`, `platform/*` foi a 3.080, com 100 linhas da `ui/*`: a primeira CI no Windows mostrou que faltava ao adaptador `wsl` uma unit que repõe o `/etc/hosts` ([ADR 0029](0029-plataforma-wsl.md), item 8). O [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) já tinha dado 4.100 a `platform/*` nesta entrega, e é o número dele que vale.

As outras linhas não mudam. A soma fica em 14.980, com 20 de reserva: das 100 linhas que sobravam, 80 foram para `platform/*`. **O teto total segue em 15.000 linhas** (decisão 19).

A linha do `seal` entra na tabela com o pacote, na entrega do cofre. O cartão M3-01 refaz a tabela inteira com os números do fim do M2 (ADR 0032, na entrega do PHP).

## Como entra

Um commit só: este ADR, a linha no índice, a regra `architecture`, `scripts/limits/ceilings.tsv` e o teste que a confere.

## Como é verificado

`scripts/check-limits-go_test.sh` confere cada pacote e cada grupo no teto e uma linha acima, com o número do ADR na mensagem.

## Consequências

- A reserva praticamente acaba, e `platform/*` fica com 22 linhas livres. O próximo pacote que passar do teto tira linhas de outro, ou leva ao operador a pergunta sobre o total.

## Alternativas descartadas

- **Enxugar o `linux`:** o que cresceu foi conserto de queda com teste próprio; tirar é voltar a perder dado.
- **Subir o teto total:** é decisão do operador, e o núcleo mede menos da metade dele.
- **Pôr o leitor de `.env` noutro pacote:** abriria o texto do segredo a mais um importador.

**Mudança posterior:** o [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) sobe o teto total para 21.000 e troca os tetos deste ADR, menos o do `seal`. O [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) sobe para 26.000 e troca os tetos de novo, o do `seal` inclusive.

## Em aberto

Nenhum item.
