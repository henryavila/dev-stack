# 0027. Verificador de consumidor

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum
- **Origem:** escopo v2, decisão 16, "Governo do escopo" e D11. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Contexto

Uma funcionalidade só entra quando um consumidor real precisa dela, e chega com o e2e que prova a necessidade (AP-7). O escopo pede que a CI confira, sem dizer como ela sabe que o teste existe, que passou naquele SHA e que cita o mesmo consumidor.

## Decisão

1. **`docs/consumers.md`** tem uma tabela com uma linha por necessidade: `| <id> | <projeto neutro> | <necessidade> | <marco> |`. O id casa `^[a-z0-9]+(-[a-z0-9]+)*$` e não se repete. Já é caminho de governança (R2).
2. **PR de funcionalidade** é o que muda `.go` que não é teste em `internal/provider/<tipo>/` ou `internal/platform/<nome>/`, ou qualquer arquivo de `catalog/` ou `packs/`. Os outros não precisam de nada, e o verificador sai 0 dizendo isso.
3. **O corpo do PR de funcionalidade** traz pelo menos um par de linhas, na ordem: `Consumidor: <id>` e `Prova: <ambiente>/<caso>`, por exemplo `Prova: container/redis_responde`.
4. **O caso do e2e cita o consumidor:** `e2eCase` ganha o campo `consumers []string`. Ao fim de cada caso que passou, a suíte imprime `caso <ambiente>/<nome> consumidores=<id>[,<id>]`. Caso que falhou não imprime.
5. **O job `consumidor`** fica no `e2e.yml`, com `needs` dos jobs do e2e e `if: always()`, para falhar em vez de ser pulado quando o e2e falha. Ele baixa as saídas do e2e **do próprio run**, que é do SHA do PR, e chama `scripts/check-consumer.sh --body <arquivo> --cases <arquivo> --base <commit>`.
   - O corpo vem do `GITHUB_EVENT_PATH`, lido com `jq` para um arquivo; nunca interpolado num `run:` (seria injeção de shell).
   - Fora de `pull_request`, o job sai 0.
   - Editar só o corpo não dispara o workflow (`edited` não está nos eventos). Quem corrige o corpo roda o job de novo pela interface; o `GITHUB_EVENT_PATH` de um rerun é o antigo, então o job relê o corpo por `gh api` com o token só de leitura e `pull-requests: read`.
6. **Códigos:** 0 passou ou não se aplica; 1 id ou caso ausente, ou o caso não cita o id; 2 não deu para ler o corpo, a tabela ou os casos.
7. **Leitura:** as duas linhas do par são seguidas e começam na primeira coluna; linha `Consumidor:` ou `Prova:` sem a outra é achado, e todo par tem de passar. O CR do fim da linha, os brancos do fim do par e os brancos a mais depois de `Consumidor:` são tirados; byte nulo não é descartado. A tabela é uma só, com o cabeçalho começado por `id`; linha de tabela fora do formato ou tabela vazia saem 2. Mais de uma merge-base entre a base e o `HEAD` sai 2. PR que não é de funcionalidade sai 0 sem ler os arquivos.

O verificador não prova que o teste exercita a necessidade. Isso é pergunta obrigatória da revisão.

## Como entra

Primeiro commit da `m1/d11`, com a linha no índice e uma linha na regra `testing` ("caso do e2e que prova funcionalidade cita o consumidor") e outra na `gate`. Ele autoriza o `if: always()` novo no workflow (R3).

## Como é verificado

`scripts/check-consumer_test.sh`, com fixtures: PR sem funcionalidade (0), completo (0), sem as linhas (1), id que não existe (1), caso que não rodou (1), caso que cita outro id (1), corpo ilegível (2), tabela com id repetido (2); e ainda os casos do item 7, arquivo apagado ou renomeado, só teste mudado, base inválida e texto hostil no corpo.

## Consequências

- O autor do PR escreve duas linhas a mais; o e2e vira a fonte do que está provado.
- Um PR que mexe num provider só para refatorar também precisa citar um consumidor. É aceito: o provider existe por causa de um.

## Alternativas descartadas

- **Procurar o nome do teste no fonte:** prova que o texto existe, não que rodou (AP-11).
- **Trailer no commit em vez do corpo:** o merge juntaria vários; o PR é a unidade que se aprova.

## Em aberto

Nenhum item.
