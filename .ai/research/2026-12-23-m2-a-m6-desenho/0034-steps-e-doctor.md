# 0034. Steps, `step run`, `doctor` e a sandbox

- **Status:** Proposto (2026-12-23)
- **Substitui:** a posição de `step` na ordem fixa do [ADR 0026](0026-nucleo-do-m1.md), item 5. Estende os ADRs [0003](0003-efeitos-executor-so-leitura-e-sandbox.md), [0005](0005-hooks-como-processo.md) e [0011](0011-cli-publica-como-api.md).
- **Origem:** escopo v2, D33; A11 parte 2 e A17-M3; D05-45 a D05-48, D05-80, D05-81. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Decisão

1. **Ordem por tipo** passa a ser `package`, `ca`, `tool`, `php`, `service`, `vault-item`, `file`, `step`, `site`, `worker`. O worker precisa do `vendor/` que um step cria.
2. **`[steps.<id>]`:**

   ```toml
   [steps.composer]
   check = "test -f vendor/autoload.php"
   run = "composer install --no-interaction --prefer-dist"
   effects = ["create", "rewrite"]
   timeout = 15

   [steps.app-key]
   after = ["composer"]
   check = "grep -q '^APP_KEY=base64:' .env"
   run = "php artisan key:generate --force"
   effects = ["rewrite"]

   [steps.navegador]
   script = ".devstack/steps/navegador.sh"
   effects = ["create"]
   ```

   - `run` ou `script`, nunca os dois; `check` é obrigatório com `run` e proibido com `script`. `after` só cita outros steps; ciclo ou nome ausente é erro do `validate`. `timeout` em minutos, padrão 15, máximo 60. `manual = true` tira o step do `install`; `required = false` transforma falha em `warn` e o laço continua.
   - `effects` aceita `create`, `start` e `rewrite`. `destructive` é erro. Sem `effects`, o `step run` recusa (ADR 0007).
3. **Dois contratos:**

   | Forma | Como roda | O que vale |
   |---|---|---|
   | `check`, `run` | `bash -euo pipefail -c '<texto>'` | o código: `check` 0 é feito, 1 é por fazer; o resto é `unverified`. `run` 0 é feito; o resto é `fail`. A saída não é repetida |
   | `script` | `bash <arquivo> check` ou `… run`, com JSON no stdin | saída em schema 1 e códigos 0, 1 e 2 |

   - **Stdin do `script`:** `{"schema":1,"mode":"check","project":"…","dir":"…","step":"…"}`. Por ambiente só `DEVSTACK_PROJECT_DIR`, `DEVSTACK_STEP` e, no `run`, `DEVSTACK_LEASE`.
   - A saída inteira de uma falha vai para `Data/logs/<projeto>-<step>.log`, 0600, e o item diz o caminho. Ela pode ter segredo.
4. **Ambiente:** pasta do projeto, por `mise exec --`, com `Data/bin` e a pasta do PHP do projeto na frente do PATH. Sem sudo: `sudo` dentro de um step falha, e a mensagem diz para virar driver.
5. **Sandbox** para `check`, `script check` e o `doctor` do projeto, com as opções do ADR 0003 (D05-80). Antes, `bwrap <as mesmas opções> true`; falhou, o item é `unverified`. Scratch só dentro do projeto, sem `..` nem link. O socket de um banco só entra se o projeto declara o serviço. O `package/bubblewrap` entra no estado desejado de quem tem `steps` ou `doctor`.
   - `provider/step` monta o argv; o prefixo dele é a observação declarada, então o `ReadExec` aceita `bwrap` com essas opções e nenhum comando solto.
6. **`[doctor]`:** `command`, `read_only`, `scratch` (lista). O `check` só o roda com `read_only = true`; os itens dele entram com o prefixo `doctor/`. Saída que não é schema 1 ou tem mais de 1 MiB é `unverified`, sem repetir o texto.
7. **Comandos públicos:**
   - `devstack step run <id> [--project] [--json]`: trava, `check`, `run` e `check` de novo. Já feito: `ok`, sem rodar.
   - `devstack doctor [--project] [--fix] [--json]`: o `check` mais o `doctor` do projeto. `--fix` só aplica `start`, e o plano que pede outra coisa vira item `fail` com a dica `devstack install`.
8. **Produção:** o perfil `prod` com `steps`, `doctor` ou `workers` é erro do `validate`. Além disso, o `check --profile prod` não monta o `provider/step`: são duas barreiras.

## Como é verificado

`step_na_sandbox` (A11 parte 2: escrita fora do scratch, `systemctl --user start`, `busctl` e o socket do FPM falham, e o retrato do host é igual), `doctor_le_o_banco`, `sem_bwrap` (sai 2), `contrato_nos_dois_sentidos` (A17-M3: um PHP do fixture chama `devstack ensure` e `devstack step run`, e o `doctor` do fixture volta em schema 1).

## Consequências

- Um `check` que precisa escrever fora do scratch não funciona. É de propósito.
- A rede do host fica aberta na sandbox (ADR 0003).

## Alternativas descartadas

- **Exigir schema 1 de todo `run`:** cada `composer install` viraria um script.
- **Repetir a saída da falha na tela:** pode trazer segredo do `.env`.

## Em aberto

Nenhum item.
