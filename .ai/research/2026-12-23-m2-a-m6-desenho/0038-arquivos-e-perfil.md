# 0038. Provider `file`, perfil pessoal e `profile.lock`

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Cumpre a parte de `files` do [ADR 0007](0007-toml-schema-precedencia-e-locks.md).
- **Origem:** escopo v2, D50; A8b; decisões do operador 11 e 12. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Decisão

1. **`devstack profile add <dono/nome|pasta>`** clona o repositório em `Data/profile` (ou usa a pasta, sem copiar), lê o `profile.toml` da raiz e o registra. Um perfil por máquina; outro só depois de `profile remove`. `profile add` não instala: diz para rodar o `install`.
2. **`profile.toml`** tem `schema = 1` e as seções `apt`, `tools`, `runtimes`, `files`, `vault`, `steps` e `services` (só `sshd`). Mesmas regras do `devstack.toml`. Na união, `By` é `profile`.
3. **`[files.<id>]`:**

   ```toml
   [files.gitconfig]
   src = "git/gitconfig"
   dst = "~/.gitconfig"        # texto ou lista
   mode = "overwrite"          # overwrite | once | managed_block
   perms = "0644"
   template = true
   machines = ["trabalho"]
   ```

   - `src` é relativo ao repositório e não sai dele. `dst` começa por `~/`. Pasta inteira: `src` e `dst` terminados em `/`; arquivos novos entram, os que saíram do repositório são sobra.
   - **`overwrite`:** o arquivo é o do repositório. **`once`:** só cria. **`managed_block`:** só o texto entre `# devstack:begin <id>` e `# devstack:end <id>`; `comment` troca o `#`.
   - **Template:** `{{HOME}}`, `{{USER}}`, `{{DATA}}` e `{{MACHINE}}`. Outra marca é erro. Sem lógica: caminho diferente por máquina é outro `files` com `machines`.
   - **Nomes proibidos em `dst`:** `~/.ssh/id_*`, `~/.gnupg/`, `~/.claude/.credentials.json`, `~/.local/state/devstack` e `Data/identity.txt`. Chave privada não viaja.
4. **Nome da máquina:** `devstack profile add --machine <nome>`; sem a flag, o hostname. Fica no `state`. `machines` também vale nos itens do cofre.
5. **Arquivo que já existe e o devstack não escreveu:** `overwrite` guarda a cópia em `Data/backup/files/<data>/` e grava; ficam as 5 últimas por arquivo. **Arquivo que o devstack escreveu e foi editado depois:** não é tocado; o item sai `warn` com a dica. É a mesma regra do cofre (ADR 0031). O que foi aplicado fica em `Data/files/applied.json`.
6. **`devstack files capture <id>`** leva o que está no `dst` para o `src`, mostra a diferença e não faz commit. Recusa com `template = true`: não dá para saber o que era marca. **`files apply <id> --force`** faz o caminho contrário, com cópia. **`files list`** mostra o estado de cada um.
7. **Remoção:** `overwrite` e `once` saem se o hash bate; `managed_block` tira só o bloco. Editado, fica (A8b).
8. **`profile.lock`:** mesmo formato da seção `[runtimes]` do `devstack.lock`, na raiz do repositório do perfil, escrito por `devstack update --profile`. `runtimes` do perfil valem globalmente: `mise use -g`.
9. **Steps do perfil** rodam na pasta do repositório, com as regras do ADR 0034.
10. **Arquivo que o cofre e o `files` querem** é conflito do `resolve`: a chave é o caminho final.

## Nomes exportados

```go
package config
type ProfileInput struct{ Dir, Machine string; Files map[string][]byte }
func ProfileFiles() []string
func LoadProfile(in ProfileInput) (Project, []Problem) // Project.ID é "profile"

package state
type Profile struct{ Repo, Dir, Machine string } // Repo "" é pasta local
func (s *Store) Profile() (Profile, bool, error)
func (s *Session) SetProfile(p Profile) error
func (s *Session) ClearProfile() error

package provider
type Files interface {
	List(ctx context.Context, want []domain.Resource) ([]domain.Item, error)
	Capture(ctx context.Context, r domain.Resource) (diff string, err error)
	Force(ctx context.Context, r domain.Resource) error
}

package file // internal/provider/file
func Describe() provider.Descriptor
func NewObserver(ro host.ReadPorts) provider.Observer
func NewApplier(rw host.Ports) provider.Applier
func NewFiles(rw host.Ports) provider.Files

package app
type ProfileInput struct{ Source, Machine string }
func ProfileAdd(ctx context.Context, d Deps, in ProfileInput, emit func(domain.Event))
func ProfileRemove(ctx context.Context, d Deps, emit func(domain.Event))
func ProfileShow(ctx context.Context, d ReadDeps, emit func(domain.Event))
type FilesInput struct{ ID string; Force bool }
func FilesList(ctx context.Context, d ReadDeps, emit func(domain.Event))
func FilesCapture(ctx context.Context, d Deps, in FilesInput, emit func(domain.Event))
func FilesApply(ctx context.Context, d Deps, in FilesInput, emit func(domain.Event))
```

- **Recurso `file/<dst absoluto>`,** com `Spec`: `src` (absoluto), `mode`, `perms`, `block` (o id, só em `managed_block`), `comment`, `template`, `machine`, `name` (o id do TOML). Uma pasta vira um recurso por arquivo.
- `ReadDeps` e `Deps` ganham `Files provider.Files`. `Command` ganha `profile add`, `profile remove`, `profile show`, `files list`, `files capture` e `files apply`.

## Como é verificado

`perfil_numa_maquina_limpa`, `arquivo_editado_fica` (A8b), `captura`, `bloco_gerenciado` (texto do usuário em volta não muda, byte a byte), `perfil_e_projeto_juntos` (`remove` do projeto não tira o que o perfil pede).

## Consequências

- Um dotfile editado à mão avisa em todo `install` até ser capturado ou forçado.
- Sem lógica no template: menos bonito, e ninguém precisa depurar.

## Alternativas descartadas

- **Link simbólico para o repositório:** programa que regrava o arquivo troca o link por um arquivo comum.
- **chezmoi:** outro binário e outra linguagem de template.

## Em aberto

Nenhum item.
