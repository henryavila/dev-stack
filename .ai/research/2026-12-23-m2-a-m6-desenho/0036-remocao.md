# 0036. `project remove` e `remove`

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Cumpre o que os ADRs [0008](0008-estado-do-host.md) e [0010](0010-execucao-install-remove-ensure.md) deixaram para o M4 e acrescenta as flags ao [0011](0011-cli-publica-como-api.md).
- **Origem:** escopo v2, "Remoção", D43; A8 e A14; D05-88. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Decisão

1. **Um conceito:** sobra é o recurso que tem origem no `state` e que nenhum projeto registrado, nem o perfil pessoal, pede.
   - `devstack remove [--apply]` mostra ou tira as sobras.
   - `devstack project remove <id|pasta> [--apply]` calcula as sobras **como se** o projeto não estivesse registrado. Com `--apply`, tira o registro primeiro e depois as sobras: se cair no meio, `remove --apply` termina. Uma worktree sai sozinha; as outras ficam.
2. **O que precisa de flag:**

   | Classe | Flag | Confirmação por item |
   |---|---|---|
   | criado pelo devstack, não é pacote nem dado | só `--apply` | não |
   | pacote apt, PHP, repositório apt | `--include-packages` | sim |
   | banco de dados | `--include-data` | sim |
   | adotado | `--include-adopted`, além da flag da classe | sim |

   Sem terminal, item que pede confirmação não sai: `skip` com o motivo. Não há `--yes`.
3. **Nunca saem:** o que está no `.env` e os outros destinos do cofre, o clone do cofre, a identidade, os logs e o que um step criou. O plano os lista como "fica", com o caminho.
4. **`origins.json` passa ao schema 2:** guarda também o `Spec` (que não tem segredo), para saber remover o que já não está em nenhum TOML. O `state` migra do 1: item sem `Spec` sai só por pedido de quem o tem, e o plano diz isso.
5. **Classe do recurso** vem do provider: `Descriptor` ganha `Class`, com `ClassPlain`, `ClassPackage` e `ClassData`. `RemovalNever` some dos providers `package` e `php`, que passam a remover com `apt-get remove`, **nunca `purge` nem `autoremove`**. Banco: `DROP DATABASE` e `DROP USER`, só o daquele recurso.
6. **Ordem** inversa à de instalar. Falha num item não para os outros. O relatório no fim diz o que saiu, o que ficou e por quê; código 1 se algo falhou. Repetir não é erro.
7. **Conferência antes de tirar:** o provider observa, e o que não está como o devstack deixou (hash do `origins.json`) fica, com aviso. Vale para site, unit e, no M5, `file`.
8. **CA, tarefa do Windows, sudoers, linger e `.wslconfig`** saem quando não sobra nenhum projeto nem perfil. A CA sai do Windows com um UAC. O `.wslconfig` só perde as duas chaves, e só se ainda têm o valor do devstack.
9. **Efeito `destructive`** em toda ação. O `install` continua sem ele.

## Nomes exportados

```go
package domain
type Class string // ClassPlain = "plain", ClassPackage = "package", ClassData = "data"; com Valid()
func Same(want Resource, got State) bool // tudo o que want traz está igual em got
const CommandRemove = "remove"
const CommandProjectRemove = "project remove"

package provider
// Descriptor ganha Class func(r domain.Resource) domain.Class: em "service",
// mysql é pacote e mysql:app é dado, então a classe depende do recurso

package state
type Owned struct{ Resource domain.Resource; Origin domain.Origin; Known bool } // Known falso: veio do schema 1, sem Spec
func (s *Store) Owned() ([]Owned, error)
func (s *Session) RemoveProject(id, dir string) error
func (s *Session) Forget(r domain.Ref) error // depois de remover

package plan
func Leftovers(owned []domain.Ref, want []domain.Resource) []domain.Ref // na ordem inversa

package app
type RemoveInput struct {
	Project                    string // "" é o comando remove
	Apply                      bool
	Packages, Data, Adopted    bool
}
func Remove(ctx context.Context, d Deps, in RemoveInput, emit func(domain.Event))
```

`Observe` de um recurso a remover recebe o `Spec` do `origins.json`; `Apply` com `destructive` recebe o mesmo.

## Como é verificado

`remove_so_o_exclusivo` (A8: dois projetos que dividem o redis), `remove_duas_vezes`, `remove_com_falha_no_meio`, `adotado_fica` (A14: CA, serviço e site iguais feitos por um instalador-fixture) e `adotado_sai_com_flag`, com terminal falso por `script`.

## Consequências

- `remove` sem flag deixa pacotes. É o que se quer.
- Quem apaga a pasta do projeto antes do `project remove` ainda o tira pelo id.

## Alternativas descartadas

- **`--yes`:** apagar banco sem ler é o erro que as regras de remoção evitam.
- **Desfazer pelo journal:** o journal só guarda a última operação (D05-63).

## Em aberto

Nenhum item.
