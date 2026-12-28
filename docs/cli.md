# CLI do devstack

Gerado da tabela de comandos de `cmd/devstack`. Não edite à mão: `go test ./cmd/devstack -run TestDocCLI -update`.

| Comando | O que faz |
|---|---|
| `devstack version [--json]` | mostra a versão do devstack |
| `devstack validate [--project <pasta>] [--json]` | confere o devstack.toml de um projeto, sem escrever nada |
| `devstack project add <pasta> [--json]` | valida e registra o projeto da pasta |
| `devstack project list [--json]` | lista os projetos registrados |

`--project` vale a pasta atual quando falta. `--json` escreve o [schema 1](schema/output-1.schema.json).

Códigos de saída: 0, verificado e como o desejado; 1, achou falha; 2, incompleto (também o erro de uso, com a mensagem só no stderr).
