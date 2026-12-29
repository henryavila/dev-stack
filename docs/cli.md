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
| `devstack identity new --out <arquivo> [--passphrase-file <arquivo>] [--json]` | cria a identidade do cofre e grava em --out a cópia cifrada; pede a senha duas vezes, sem eco (senha com várias linhas ou caractere de controle só por --passphrase-file, um arquivo 0600) |
| `devstack identity import <arquivo> [--passphrase-file <arquivo>] [--json]` | instala nesta máquina a identidade de um arquivo 0600 do identity new; pede a senha uma vez (senha com várias linhas ou caractere de controle só por --passphrase-file, um arquivo 0600) |
| `devstack identity show [--json]` | mostra a chave pública da identidade desta máquina |
| `devstack vault capture [--project <pasta>] [--commit [--push]] [--json]` | leva ao cofre o que mudou nos destinos do projeto; abre o $EDITOR e pergunta o commit e o push; sem terminal, não abre o editor e só grava com --commit |
| `devstack vault edit [--project <pasta>] [--commit [--push]] [--json]` | muda no $EDITOR o que o cofre tem, sem olhar os destinos; pergunta o commit e o push |
| `devstack vault apply [--project <pasta>] [--item <id>] [--force] [--json]` | grava os destinos do cofre de um projeto; o editado à mão só é trocado com --force, que guarda cópia |
| `devstack vault status [--project <pasta>] [--json]` | diz se cada item do cofre está aplicado, editado ou atrasado; sai 1 com rotação pendente; não usa a rede |
| `devstack vault list [--project <pasta>] [--json]` | o mesmo que vault status |
| `devstack vault recipients list [--project <pasta>] [--json]` | lista quem abre o cofre, com a impressão da chave (a chave inteira só no --json); não usa a rede |
| `devstack vault recipients add <nome> <chave> [--identity <arquivo> [--passphrase-file <arquivo>]] [--project <pasta>] [--commit [--push]] [--json]` | põe uma pessoa na lista do cofre; recifra todo o cofre, ou nada; mostra a impressão da chave e pergunta o commit e o push |
| `devstack vault recipients remove <nome> [--identity <arquivo> [--passphrase-file <arquivo>]] [--project <pasta>] [--commit [--push]] [--json]` | tira uma pessoa e lista cada chave que ela podia ler, para trocar; recifra todo o cofre, ou nada; mostra a impressão da chave e pergunta o commit e o push |
| `devstack vault recipients replace <nome> <chave> [--identity <arquivo> [--passphrase-file <arquivo>]] [--project <pasta>] [--commit [--push]] [--json]` | troca a chave de uma pessoa, também a de recuperação; com a mesma chave, só recifra, para quando uma proposta antiga foi juntada; recifra todo o cofre, ou nada; mostra a impressão da chave e pergunta o commit e o push |
| `devstack vault rotated <id>… [--project <pasta>] [--commit [--push]] [--json]` | marca como feita a rotação de cada id do vault status; o que termina em barra vale por prefixo |

`--project` vale a pasta atual quando falta. `--profile` escolhe um perfil do projeto; sem ele, vale a base. A senha da identidade vem do terminal ou de `--passphrase-file`, um arquivo 0600, e nunca de argumento nem do ambiente. No `vault`, `--commit` e `--push` respondem sim às perguntas, e `--item` é o nome do item, com ou sem o projeto na frente. Os verbos de recipients e o rotated valem para o cofre inteiro do projeto da pasta; `--identity` abre com outra identidade, a de recuperação, e o id do rotated que termina em barra vale por prefixo. O editor é o `$EDITOR`, ou o nano. `--json` escreve o [schema 1](schema/output-1.schema.json).

Códigos de saída: 0, verificado e como o desejado; 1, achou falha; 2, incompleto (também o erro de uso, com a mensagem só no stderr).
