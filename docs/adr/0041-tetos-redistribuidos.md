# 0041. Tetos redistribuídos para a plataforma e o cofre

- **Status:** Proposto (2026-12-28)
- **Substitui:** nenhum. Muda cinco linhas da tabela do [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) (D05-30) e uma do [ADR 0040](0040-tetos-por-pacote-medidos.md), e reserva o número do `seal`.
- **Origem:** medida do núcleo depois dos cartões M1-22 e M2-01, refeita para `platform/*` depois do M1-PROD e dos adaptadores da `m1/d14`. Decidido pelo orquestrador em 2026-12-28, por delegação do operador.

## Contexto

O adaptador `linux` media 1.952 linhas, e a tabela dá 2.000 para `linux`, `wsl` e `macos` juntos. O que passou da conta foi o conserto depois de queda: arquivos de root, chave do site e `/etc/hosts` no container. O M1-PROD levou o `linux` a 2.012 linhas, com a espera do reload do nginx; somado ao que a `m1/d14` acrescenta ao grupo, são 2.958. O `internal/seal` mede 492 de 500 linhas só com o formato do cofre, e ainda falta o leitor de `.env` e de JSON. Do outro lado, `plan`, `resolve` e a CLI usam uma fração do que receberam.

## Decisão

| Pacote | Medido | Teto antes | Teto novo |
|---|---|---|---|
| `platform/*` | 2.978 | 2.000 | 3.080 |
| `seal` | 492 | 500 (ADR 0031) | 800 |
| `provider/*` | 1.393 em quatro | 4.500, cada um até 700 | 4.000, cada um até 700 |
| `plan` | 72 | 700 | 300 |
| `resolve` | 173 | 500 | 400 |
| `ui/*` | 137 | 600 | 300 |

Em 2026-12-29, 100 linhas passaram de `ui/*` para `platform/*`: a primeira CI no Windows mostrou que falta ao adaptador `wsl` uma unit que repõe o `/etc/hosts` ([ADR 0029](0029-plataforma-wsl.md), item 8). As outras linhas não mudam. A soma fica em 14.980, com 20 de reserva: das 100 linhas que sobravam, 80 foram para `platform/*`. **O teto total segue em 15.000 linhas** (decisão 19).

A linha do `seal` entra na tabela com o pacote, na entrega do cofre. O cartão M3-01 refaz a tabela inteira com os números do fim do M2 (ADR 0032, na entrega do PHP).

## Como entra

Um commit só: este ADR, a linha no índice, a regra `architecture`, `scripts/limits/ceilings.tsv` e o teste que a confere.

## Como é verificado

`scripts/check-limits-go_test.sh` confere cada pacote e cada grupo no teto e uma linha acima, com o número do ADR na mensagem.

## Consequências

- A reserva praticamente acaba, e `platform/*` fica com 102 linhas livres. O próximo pacote que passar do teto tira linhas de outro, ou leva ao operador a pergunta sobre o total.

## Alternativas descartadas

- **Enxugar o `linux`:** o que cresceu foi conserto de queda com teste próprio; tirar é voltar a perder dado.
- **Subir o teto total:** é decisão do operador, e o núcleo mede menos da metade dele.
- **Pôr o leitor de `.env` noutro pacote:** abriria o texto do segredo a mais um importador.

## Em aberto

Nenhum item.
