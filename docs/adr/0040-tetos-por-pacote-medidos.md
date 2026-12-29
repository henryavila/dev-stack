# 0040. Tetos por pacote, com os números medidos no M1

- **Status:** Proposto (2026-12-28)
- **Substitui:** nenhum. Muda três linhas da tabela do [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) (D05-30), que prevê esta revisão.
- **Origem:** medida do núcleo depois da entrega M1-D12. Decidido pelo orquestrador em 2026-12-28, por delegação do operador.

## Contexto

Os tetos do ADR 0002 não tinham base medida. Com o núcleo do M1 pronto, dois pacotes chegaram ao limite e um usa menos de um quinto do que recebeu. Uma função do `config` ficou numa linha de 205 colunas para caber: o teto passou a piorar o código que devia proteger. O M1-20 acrescenta tipos ao `domain`, que tem 8 linhas de folga, e o M2, o M3 e o M5 acrescentam chaves ao `config`.

## Decisão

| Pacote | Medido | Teto antes | Teto novo | Por quê |
|---|---|---|---|---|
| `domain` | 692 | 700 | 900 | recebe a plataforma (0028) e os tipos do cofre, dos serviços e dos passos |
| `config` | 1.400 | 1.400 | 1.800 | cada tabela nova do `devstack.toml` traz leitura, conferência e mensagem com linha e chave |
| `resolve` | 173 | 900 | 500 | a união ficou pequena; sobra para pacotes de recurso e conflitos novos |

As outras linhas não mudam. A soma da tabela vai de 14.200 para 14.400, e a reserva, de 800 para 600. O teto total segue em 15.000 linhas.

A revisão dos demais pacotes fica para o fim do M2, quando `provider/*` e `platform/*` tiverem número medido.

## Como entra

Um commit só: este ADR, a linha no índice, a tabela em `scripts/limits/ceilings.tsv` e o teste que a confere.

## Como é verificado

`scripts/check-limits-go_test.sh` confere cada pacote no teto e uma linha acima, com o número do ADR na mensagem.

## Consequências

- A mensagem do verificador cita o ADR 0040 nos três pacotes.
- `resolve` acima de 500 linhas volta a pedir ADR.

## Alternativas descartadas

- **Enxugar `domain` e `config`:** o que havia para tirar já saiu na limpeza do M1; o resto é mensagem e validação.
- **Subir o teto total:** o núcleo mede menos de um terço dele.
- **Pacote novo ao lado do `config`:** separa a leitura de um arquivo só, e pediria dependência entre os dois.

**Mudança posterior:** o [ADR 0041](0041-tetos-redistribuidos.md) baixa o `resolve` para 400.

**Mudança posterior:** o [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) troca os números desta tabela e sobe o teto total para 21.000. O [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) sobe para 26.000 e troca os números de novo.

## Em aberto

Nenhum item.
