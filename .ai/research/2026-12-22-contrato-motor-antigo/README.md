# Contrato entre a devstack e o motor antigo da app-a

Data: 2026-12-22. Leitura de código dos dois lados, sem mudar a app-a. Base da devstack: `m0/d06` (c883a02) e o schema gerado na `m0/d06-out` (d92cc5d). Base da app-a: a `development` local, com o motor em `machine/`.

**Provado por execução:** `php artisan doctor --json` da app-a (PHP 8.5) saiu 1, com 16 `ok` e 1 `fail`, e o documento passou no JSON Schema da `m0/d06-out` sem erro. **Não provado:** `ensure`, `step run`, `check` e `doctor` da devstack ainda não existem; o que se compara é o que os ADRs prometem.

## Onde os dois se tocam

| Ponto | App-a hoje | Devstack | Quando troca |
|---|---|---|---|
| Subir serviço antes de um comando | `EnsureServiceRunner` chama `machine/service/ensure.sh --port=<n> --json` | `devstack ensure --service=<nome> --json` | D33 cria, D41 troca |
| Rodar um passo | `ShellProvisionStepRunner` chama `machine/install.sh install --only=<passo>` | `devstack step run <id> --json` | D33, D41 |
| Preflight de prod | `deploy.sh` chama `machine/install.sh check --profile=prod` | `devstack check --project . --profile=prod` | D41 |
| Diagnóstico do projeto | `machine/doctor.sh` chama `php artisan doctor --json` | a seção `[doctor]` do TOML chama o mesmo comando | D33, D40 |

A CLI interativa do motor antigo e a TUI dela não são chamadas pela devstack e não a chamam. Elas saem com o motor no D44.

## O que já casa

- O documento do `doctor` da app-a cabe no schema 1 da devstack sem mudança: tem `schema`, `exit` e `items`, cada item tem `id` e `state`, os estados são só `ok`, `warn` e `fail`, e não há `data`. Os campos `script` e `scope` sobram e o schema os tolera.
- O código dele também casa: 1 com algum `fail`, senão 0. Ele nunca sai 2, então o sentido antigo do 2 não o atinge. A migração prevista no "Em aberto 2" do ADR 0006 fica menor do que o texto supõe.
- O `deploy.sh` para com qualquer código diferente de 0, então o 2 da devstack ("não verificado") barra o deploy, como o ADR 0006 quer.

## Divergências

| Id | O quê | Efeito | Recomendação |
|---|---|---|---|
| C1 | **`action` sai 0 na devstack.** No motor antigo, `action` quer dizer "precisa de uma pessoa" (UAC, login, senha) e sai 2. O D05-50 deixou o `action` sem efeito no código, e o ADR 0006 esperava confirmar o sentido dele no D10. | Um `install` que espera o UAC sairia 0, e o ADR define 0 como "está como o desejado". Falso verde. | `action` sai **1**: foi verificado e não está como o desejado. O 2 continua só para "não verificado". Muda `domain.ExitFor`, o ADR 0006 (item 12) e o 0023 antes do PR do D06. Decisão do operador. |
| C2 | **Texto como API no `ensure`.** A app-a mostra "subiu" só quando `detail === 'subiu'`. | Mudar a frase na devstack apaga a mensagem sem erro. O ADR 0006 descarta texto como API. | O item do `ensure` traz `data.changed`, `"true"` ou `"false"`. A app-a passa a ler esse campo já no motor antigo. |
| C3 | **Serviço `manual`.** O `ensure.sh --port` devolve `skip` e força o código 1. Na devstack, `skip` sai 0. | A app-a perderia o aviso de que o banco não subiu. | No `ensure`, serviço pedido que não ficou de pé é `fail`, nunca `skip`. Fixar no ADR 0011. |
| C4 | **Porta contra nome.** A app-a descobre a porta pela conexão do banco; a devstack recebe o nome do serviço. | Trocar driver por nome subiria o MySQL local quando a conexão usa outra porta de loopback, como a de um túnel. | A app-a só chama `ensure` quando a porta é a do serviço declarado. Resolver no cartão do D41, sem flag `--port` na API. |
| C5 | **Forma do `data`.** O `ensure.sh` manda lista (`units`); o schema da devstack só aceita texto. | O leitor da app-a ignora `data`, então nada quebra hoje. Um hook portado do motor antigo seria recusado. | Manter só texto. O D33 não porta `units` como lista. |
| C6 | **`doctor` dentro da sandbox.** Com `doctor.read_only = true`, o comando roda com o sistema só leitura. | O Laravel grava em `storage/` e `bootstrap/cache/`. | Declarar as duas pastas em `doctor.scratch` no D40 e provar na A17. |

## O que muda na app-a agora

Só o C2. Os outros pontos dependem de comandos que a devstack ainda não tem, ou são decisão de contrato do lado da devstack. Criar `.devstack/` na app-a agora não serve: nada lê o arquivo até o D12.
