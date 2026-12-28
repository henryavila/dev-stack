# CLI do devstack

Gerado da tabela de comandos de `cmd/devstack`. Não edite à mão: `go test ./cmd/devstack -run TestDocCLI -update`.

| Comando | O que faz |
|---|---|
| `devstack version [--json]` | mostra a versão do devstack |
| `devstack validate [--project <pasta>] [--json]` | confere o devstack.toml e o devstack.lock de um projeto, sem escrever nada |
| `devstack project add <pasta> [--json]` | valida e registra o projeto da pasta |
| `devstack project list [--json]` | lista os projetos registrados |
| `devstack check [--project <pasta>] [--profile <nome>] [--json]` | compara o host com o que um projeto pede e, em prod, o devstack com o devstack.lock, sem mudar nada |
| `devstack install [--json]` | leva o host ao que os projetos registrados pedem; mostra o plano antes |

`--project` vale a pasta atual quando falta. `--profile` escolhe um perfil do projeto; sem ele, vale a base. `--json` escreve o [schema 1](schema/output-1.schema.json).

Códigos de saída: 0, verificado e como o desejado; 1, achou falha; 2, incompleto (também o erro de uso, com a mensagem só no stderr).
