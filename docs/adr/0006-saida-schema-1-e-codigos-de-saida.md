# 0006. Saída schema 1 e códigos de saída

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Arquitetura, `ui/cli`; Regras de código, "Fonte única" e "A UI não tem regra"; "`check` e prod só leitura (ADR 3)"; O arquivo do projeto, contrato devstack ↔ projeto; M0, D05 item 6, D06 e D08; Provas A4, A11, A16 e A17)

## Contexto

A saída do devstack é lida por gente e por programas:

- o código PHP do App-A chama `devstack ensure --json` e `devstack step run <id> --json` (ADR 0011);
- o devstack chama o `doctor` do projeto e valida a saída dele;
- os hooks do catálogo devolvem itens ao motor (ADR [0005](0005-hooks-como-processo.md));
- a CI e o `deploy.sh` decidem pelo código de saída.

Isso faz do formato uma API entre repositórios, que precisa de versão. O motor antigo já tinha um "schema 1", que o `doctor` do App-A emite hoje: `{"schema":1,"script","scope","exit","items":[{id,state,label,detail,hint,data}]}`, com `state` em `ok|fail|warn|skip|action` e os códigos 0 (ok), 1 (falhou) e 2 (precisa do usuário).

O escopo mantém o nome "schema 1", mas muda o sentido do código 2 (correção da quarta rodada de revisão do escopo). Assim, o schema 1 do devstack não coincide com o do motor antigo (ver a Decisão 10, D05-41).

Falta um código para "não deu para verificar". Sem ele, um `check` que não rodou o código do projeto (sem `bwrap`, ADR [0003](0003-efeitos-executor-so-leitura-e-sandbox.md)) sairia 0 e pareceria verde.

**Precedente neste repositório.** Os verificadores do gate já usam 0, 1 e 2. O `scripts/gate.sh` roda todos os passos e sai 2 se algum passo saiu com código fora de 0 e 1, ou se faltou verificador ou ferramenta ("nada garante que o passo verificou"); senão sai 1 se algum passo achou violação; senão 0. O `scripts/check-terms.sh` só sai 1 pelo caminho que achou ocorrência; qualquer outra falha termina em 2.

## Decisão

1. **Códigos de saída** de todo comando da CLI, de todo hook e do `doctor` do projeto (que o devstack chama e cujo código repassa ao item dele):

   | Código | Significado |
   |---|---|
   | 0 | tudo foi verificado e está como o desejado |
   | 1 | verificou e achou falha |
   | 2 | incompleto: ao menos um item ficou "não verificado" |

2. Um item "não verificado" nunca sai como 0. A CI trata o código 2 como falha.
3. **`--json`** imprime em stdout um documento em **schema 1**. O campo `schema` traz o número da versão.
4. **Schema 1 é API versionada.** Depois que este ADR for aceito, mudança incompatível no schema 1 do devstack (campo obrigatório novo, campo removido ou renomeado, valor de `state` ou código com outro sentido) cria o schema 2, com ADR novo. A regra vale a partir da definição deste ADR, não do formato do motor antigo (Decisão 10).
5. **Uma fonte só:** a saída texto e o `--json` são gerados, em `ui/cli`, do mesmo fluxo de `Event` que o `app` emite. A UI não tem regra; a TUI futura consome os mesmos eventos.
6. **Quem emite schema 1:** todo comando da CLI com `--json`, os hooks (ADR 0005) e o `doctor` do projeto. O devstack valida o schema 1 que recebe de hooks e do `doctor`.
7. **Segredo nunca aparece** no JSON nem no texto (ADR [0004](0004-tipo-secret.md)).
8. O primeiro emissor é `devstack version --json`, do D06.
9. **Envelope** (decidido pelo operador em 2026-12-15, D05-40). Obrigatórios: `schema`, `exit` e `items`. Em cada item, obrigatórios `id` e `state`; opcionais `label`, `detail`, `hint` e `data`. `command` é opcional e fica no lugar do `script` do motor antigo; `scope` sai, porque o perfil de projeto já vem da linha de comando. O `doctor` do App-A ajusta o nome de um campo na migração (Em aberto 2). **Implementado no D06:** `cli.Envelope` e `cli.Item` em `internal/ui/cli`, com `items` sempre lista; conferido por `TestJSONGolden`. Exemplo:

   ```json
   {
     "schema": 1,
     "command": "check",
     "exit": 2,
     "items": [
       {"id": "service/redis", "state": "ok", "label": "redis ativo"},
       {"id": "step/app-key", "state": "unverified", "label": "step.check",
        "detail": "bwrap indisponível", "hint": "instale o bubblewrap"}
     ]
   }
   ```
10. **Número do schema** (decidido pelo operador em 2026-12-15, D05-41): o schema 1 do devstack é uma definição nova, que reaproveita o número porque o motor antigo sai de cena (o `doctor` do App-A migra no M4 e o motor sai no D44). O escopo e a CLI pública ([ADR 0011](0011-cli-publica-como-api.md)) já o nomeiam assim. Na transição, um documento com `"schema": 1` pode estar no formato antigo; o devstack só aceita o `doctor` do App-A depois da migração (Em aberto 2). Só texto.
11. **Valores de `state`** (decidido pelo operador em 2026-12-15, D05-49): `ok`, `fail`, `warn`, `skip`, `action` e `unverified`, que é o "não verificado". No motor antigo, `action` quer dizer que falta uma pessoa agir; aqui o sentido é o mesmo. **Implementado no D06:** `domain.ItemStates()`, que dá o `enum` de `state` no schema gerado (`TestSchema`).
12. **`exit` a partir dos itens** (decidido pelo operador em 2026-12-22, mudando o D05-50): 2 se algum item é `unverified`; senão 1 se algum é `fail` ou `action`; senão 0. `warn` e `skip` não mudam o código. É a mesma regra do `scripts/gate.sh`.
    - **Onde a regra mora** (decidido pelo operador em 2026-12-15, D05-105, regra do código de saída): em `domain`, como função pura; `ui/cli` e os casos de uso a chamam, e a UI continua sem regra (item 5).
    - **Lista vazia** (D05-105): uma lista de itens vazia sai 2, porque nada foi verificado.
    - **Estado inválido** ([ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md)): um item com estado fora da lista do item 11, inclusive `""`, sai 2.
    - **Implementado no D06:** `domain.ExitFor`, função pura, conferida pelo teste de tabela `TestExitFor`. Quem a chama no D06 é o `Output.Close` de `ui/cli` (D06-OUT).
13. **Erro de uso e falha inesperada** (decidido pelo operador em 2026-12-15, D05-51) saem 2, como o `scripts/gate.sh` faz com opção inválida: nada foi verificado. **Implementado no D06:** o `run` de `cmd/devstack` sai 2 sem argumento, com comando ou flag desconhecidos, com pânico e com erro de escrita, com a mensagem só no stderr (`TestRunUso`, `TestRunErroDeEscrita`, `TestRunPanico`, `TestBinarioReal`).
14. **JSON Schema da saída gerado do código** (decidido pelo operador em 2026-12-15, D05-42): gerado das structs de `ui/cli`, publicado em `docs/` e conferido pela CI contra o gerado (fonte única). **Implementado no D06:** `docs/schema/output-1.schema.json`, gerado por reflexão no `TestSchema` de `internal/ui/cli`, que o `go test` do gate roda e que falha na diferença; regenera-se com `go test ./internal/ui/cli -run TestSchema -update`.

**Decisões de 2026-12-22**

- **Mudança compatível** (decidido pelo operador em 2026-12-22, D05-52): campo opcional novo e valor novo de `state` com regra de código definida não mudam o número do schema. O consumidor ignora o que não conhece.
- **Migração do `doctor` do App-A** (decidido pelo operador em 2026-12-22, D05-86): cartão da decisão 21 no M4, antes da A17-M4. O `doctor` dele já passa no JSON Schema deste ADR ([prova](../../.ai/research/2026-12-22-contrato-motor-antigo/README.md)); falta o sentido novo do código 2.

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| `devstack version --json` em schema 1 | `TestBinarioReal` em `cmd/devstack/main_test.go` e hello do D07 | D06 e D07 |
| `exit` a partir dos itens, inclusive a lista vazia (D05-50, D05-105) | teste de tabela da função de `domain` (`TestExitFor`) | existe desde o D06 |
| Erro de uso sai 2 (D05-51) | `TestRunUso` e `TestBinarioReal` em `cmd/devstack/main_test.go` | existe desde o D06 |
| JSON Schema publicado igual ao gerado (D05-42) | `TestSchema` de `internal/ui/cli`, rodado pelo `go test` do gate (local e CI) | existe desde o D06 |
| Código 2 sem `bwrap` | A11 parte 2 | M3 |
| `check --profile=prod` sai 0 no saudável e 1 com a explicação | A16 | M4 |
| `doctor` do projeto validado em schema 1 | A17 | M3 e M4 |
| Nenhum valor de segredo no JSON | A4 | M2 |
| Hooks de IA em schema 1 com 0, 1 e 2 | `scripts/ai-context-lint_test.sh` e `scripts/adversarial-review_test.sh` (ADR 0013) | existe desde o D08 |
| CI falha com código 2 | qualquer código diferente de 0 derruba o job; o `scripts/gate.sh` já sai 2 | existe na `main` |

## Consequências

- Programas decidem pelo código, sem ler texto. O código 2 separa "está quebrado" de "não sei", e a CI não confunde os dois com verde.
- O formato fica preso à versão: um campo novo obrigatório custa um schema 2 e a migração dos consumidores.
- O `doctor` do App-A muda de contrato no M4: o código 2 deixa de significar "precisa do usuário".

## Alternativas descartadas

- **Só 0 e 1, com "não verificado" como falha.** Perde a diferença entre o defeito e a falta de prova; o operador investiga o projeto quando o problema é o host.
- **Manter o 2 do motor antigo ("precisa do usuário").** Um comando que espera o usuário já está no TTY; o que a CI precisa saber é se houve verificação.
- **Texto como API.** Quebra a cada mudança de frase e é o assert de texto que o escopo proíbe.
- **Manter `script` e `scope` do motor antigo** (D05-40): `script` não diz nada fora do motor em bash, e o perfil de projeto já vem da linha de comando.
- **Começar no schema 2** (D05-41): o número nunca teria dois sentidos, mas o schema seria renomeado em todo o escopo e no contrato com o App-A.
- **Deixar o 1 vencer o 2** (D05-50): uma falha real esconderia que parte do host nem foi vista.
- **`action` sai 0:** um `install` à espera de uma pessoa pareceria verde.
- **`action` sai 2, como no motor antigo:** o 2 diz que a verificação não aconteceu, e ela aconteceu.
- **A regra do código em `ui/cli` ou em `app`** (D05-105): em `ui/cli`, a UI teria regra; em `app`, cada caso de uso a repetiria. Em `domain`, ela é uma função pura testada por tabela.
- **Lista vazia sai 0** (D05-105): um comando que não verificou nada pareceria verde.
- **Erro de uso sai 1** (D05-51): diria que algo foi verificado e falhou.
- **Schema da saída escrito à mão** (D05-42): o doc e o código divergiriam.

## Em aberto

Nenhum item.
