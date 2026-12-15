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

O escopo mantém o nome "schema 1", mas muda o sentido do código 2 (correção da quarta rodada de revisão do escopo). Assim, o schema 1 do devstack não coincide com o do motor antigo (ver "Em aberto" 2).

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
4. **Schema 1 é API versionada.** Depois que este ADR for aceito, mudança incompatível no schema 1 do devstack (campo obrigatório novo, campo removido ou renomeado, valor de `state` ou código com outro sentido) cria o schema 2, com ADR novo. A regra vale a partir da definição deste ADR, não do formato do motor antigo ("Em aberto" 2).
5. **Uma fonte só:** a saída texto e o `--json` são gerados, em `ui/cli`, do mesmo fluxo de `Event` que o `app` emite. A UI não tem regra; a TUI futura consome os mesmos eventos.
6. **Quem emite schema 1:** todo comando da CLI com `--json`, os hooks (ADR 0005) e o `doctor` do projeto. O devstack valida o schema 1 que recebe de hooks e do `doctor`.
7. **Segredo nunca aparece** no JSON nem no texto (ADR [0004](0004-tipo-secret.md)).
8. O primeiro emissor é `devstack version --json`, do D06.

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| `devstack version --json` em schema 1 | teste do `cmd` mínimo e hello do D07 | D06 e D07 |
| Código 2 sem `bwrap` | A11 parte 2 | M3 |
| `check --profile=prod` sai 0 no saudável e 1 com a explicação | A16 | M4 |
| `doctor` do projeto validado em schema 1 | A17 | M3 e M4 |
| Nenhum valor de segredo no JSON | A4 | M2 |
| Hooks de IA em schema 1 com 0, 1 e 2 | ADR 0013 | D08 |
| CI falha com código 2 | qualquer código diferente de 0 derruba o job; o `scripts/gate.sh` já sai 2 | existe na `main` |

## Consequências

- Programas decidem pelo código, sem ler texto. O código 2 separa "está quebrado" de "não sei", e a CI não confunde os dois com verde.
- O formato fica preso à versão: um campo novo obrigatório custa um schema 2 e a migração dos consumidores.
- O `doctor` do App-A muda de contrato no M4: o código 2 deixa de significar "precisa do usuário".

## Alternativas descartadas

- **Só 0 e 1, com "não verificado" como falha.** Perde a diferença entre o defeito e a falta de prova; o operador investiga o projeto quando o problema é o host.
- **Manter o 2 do motor antigo ("precisa do usuário").** Um comando que espera o usuário já está no TTY; o que a CI precisa saber é se houve verificação.
- **Texto como API.** Quebra a cada mudança de frase e é o assert de texto que o escopo proíbe.

## Em aberto

1. **Campos do envelope.** O escopo não os fixa. Recomendação, como mínimo: obrigatórios `schema`, `exit` e `items`; em cada item, obrigatórios `id` e `state`, opcionais `label`, `detail`, `hint` e `data`; `command` opcional no lugar do `script` do motor antigo; `scope` sai, porque o perfil de projeto já vem da linha de comando. Custo: o `doctor` do App-A ajusta o nome de um campo. Risco de manter `script`: o nome não diz nada fora do motor em bash. Exemplo do envelope proposto:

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
2. **Número do schema.** O escopo chama de schema 1 um formato que muda o sentido do código 2 e, com o item 1, renomeia `script` e tira `scope`: pela Decisão 4, isso seria um schema 2 do formato antigo. Opções: (a) o schema 1 do devstack é uma definição nova, que reaproveita o número porque o motor antigo sai de cena (o `doctor` do App-A migra no M4 e o motor sai no D44); (b) começar no schema 2, para o número nunca ter dois sentidos. Recomendação: (a), como o escopo e a CLI pública (ADR 0011) já nomeiam. Custo de (a): durante a transição, um documento com `"schema": 1` pode estar no formato antigo; o devstack só aceita o `doctor` do App-A depois da migração do item 8. Custo de (b): renomear o schema em todo o escopo e no contrato com o App-A.
3. **Valor de `state` para "não verificado".** Recomendação: `unverified`, somado a `ok`, `fail`, `warn`, `skip` e `action`. O sentido exato de `action` no motor antigo se confirma no relatório do D10.
4. **Relação entre `exit` e os itens.** Recomendação, igual ao `scripts/gate.sh`: 2 se algum item é `unverified`; senão 1 se algum é `fail`; senão 0. `warn` e `skip` não mudam o código. Risco de deixar 1 vencer o 2: uma falha real esconde que parte do host nem foi vista.
5. **Erro de uso e falha inesperada.** Recomendação: saem 2, como o `scripts/gate.sh` faz com opção inválida, porque nada foi verificado.
6. **Mudança compatível.** Recomendação: campo opcional novo e valor novo de `state` com regra de código já definida não mudam o número do schema; o consumidor ignora o que não conhece.
7. **Schema JSON de saída gerado do código.** Recomendação: um JSON Schema gerado das structs de `ui/cli`, publicado em `docs/` e conferido pela CI contra o gerado (fonte única), a partir do D06.
8. **Migração do `doctor` do App-A** para o novo sentido do código 2 e os campos acima: cartão da decisão 21 no M4, antes da A17-M4.
