# 0046. Pacote `vaultdisk`: o registro e os caminhos do cofre

- **Status:** Proposto (2026-12-29)
- **Substitui:** nenhum. Acrescenta uma linha à tabela de importação e à de tetos do [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md), muda o teto de `provider/*` do [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) e o formato do `applied.json` do [ADR 0031](0031-cofre.md).
- **Origem:** a revisão do cartão M2-07. O `provider/vault` tinha 2.115 linhas de 2.200, e a correção e o M2-08 não cabiam. A divisão é escolha do executor da correção, a confirmar no aceite.

## Contexto

O `applied.json` dizia "aplicado" do que esta máquina nunca gravou: a chave que a pessoa já tinha e o arquivo do `glob` com outro conteúdo. A captura lia isso como edição e trocava o valor do cofre, sem perguntar. Ele também não lembrava o que saiu do cofre, e a chave retirada voltava.

O registro e a escolha em três vias só veem impressões, e a guarda dos caminhos só vê nomes. Nada disso precisa abrir segredo.

## Decisão

**`internal/vaultdisk`** tem o que o cofre faz no disco sem ver valor: o `applied.json`, a comparação e a escolha em três vias, a lista de pessoas aceita, o caminho sem link, o `git check-ignore` e os temporários que sobraram.

- **Importa** só `host`. Não importa `seal`, `domain`, `provider`, `vaultgit` nem `os`.
- **É importado** só por `provider/vault`.
- **Nenhuma função dele recebe `domain.Secret`, conteúdo aberto nem a chave do HMAC.** Quem faz a impressão é o `provider/vault`.

```go
package vaultdisk // só o provider/vault importa
type Version struct{ Item, From, Sealed, Except string; Marks, Keep map[string]string }
type Record struct{ Applied, Next *Version; Past []string; Seen string; Gone map[string]string; From string; Mode fs.FileMode; Pending *Pending }
type Pending struct{ From, Sealed, Blob string; Record Record } // espera o commit chegar ao remoto
func (r Record) At(sealed string) Record                     // o registro visto desse cofre
func (r Record) Put(p Pending) Record                        // sem Blob, p já vale
func (r Record) In(from string) Record
func (r Record) Known() bool
func (r Record) Keys() []string
func (r Record) Match(have map[string]string, except []string) (*Version, []Change)
func (r Record) Choose(have, want map[string]string, except []string) Choice
func (r Record) Version(v Version, was, have, want map[string]string) Version // com as impressões
func (r Record) Retire(from string, want map[string]string) Record                       // larga o que saiu do cofre
func (r Record) Learn(v Version, have, want map[string]string) Record         // sem gravar nada
func (r Record) Done(v Version) Record
func (r Record) Left(from string) Record
type Choice struct{ Theirs, Clash, Doubt, Gone, Back, Out []string }
type Change struct{ Key, What string }
func Compare(old, now map[string]string) []Change
func Text(diff []Change) string
type Person struct{ ID, Name string; Recovery bool }
type News struct{ Person; Text string }
type Book struct{ Targets map[string]Record; People map[string][]Person }
func Read(fsys host.ReadFS, dir string) (*Book, error)
func (b *Book) Save(fsys host.FS) error
func (b *Book) News(clone string, now []Person) []News
func (b *Book) Accept(clone string, now []Person)

const IgnoreLimit = 10 * time.Second
func IgnoreArgs() []string
type Runner func(ctx context.Context, c host.Call) (host.Result, error)
type Refusal string // recusa sobre o destino
func (r Refusal) Error() string
func Walk(fsys host.ReadFS, base, rel string, folder bool) (bool, error)
func OutsideProjects(fsys host.ReadFS, base, rel string) error
func Exposed(ctx context.Context, fsys host.ReadFS, run Runner, base, rel string) (why string, deny bool, err error)
func Leftovers(fsys host.ReadFS, base, folder string) ([]string, error)
func Sweep(fsys host.FS, base, folder string) error
func Purge(fsys host.FS, name string) error
```

**Formato do `applied.json`** (0600, dono único o `provider/vault`). Por destino:

| Campo | O que guarda |
|---|---|
| `applied.marks` | a impressão do que esta máquina aplicou com certeza: a gravação terminou, ou o destino o mostra |
| `applied.keep` | a do valor do cofre em cada chave em que o destino ficou com o da pessoa |
| `applied.item` | o nome do item no cofre, para reconhecer o renomeado |
| `next` | a intenção, gravada antes da renomeação; sozinha, não diz que algo foi aplicado |
| `gone`, `from` | a impressão do que o cofre deixou de ter, e de qual repositório e escopo |
| `past`, `seen` | os cofres já trocados, e aquele em que um destino inteiro foi achado editado |
| `pending` | o registro que passa a valer se o remoto tiver o cofre que só este clone tem: de qual repositório e escopo, o SHA-256 dele, o nome no git (`blob`) e o registro inteiro. Nada fora dele muda por causa desse cofre |
| `mode` | a permissão que ficou, num disco que não guarda o 0600 |

`people` tem, por clone, o SHA-256 da chave, o nome e se é a de recuperação: sem o nome, não há como dizer quem saiu.

O formato anterior nunca saiu da branch do M2, e não há migração. Um destino dele não diz de que cofre veio e conta como nunca aplicado, que é o lado seguro; se ele tem pessoas aceitas, o arquivo é erro, e a mensagem manda apagá-lo.

O `vaultgit` ganhou, com `run` do tipo `func(context.Context, host.Call) (host.Result, error)`:

- `func Unsent(ctx, run, dir, name string) (blob string, err error)`: o nome, no git, do que o clone tem em `name`, se o remoto não o tem; enviado, é vazio.
- `func Arrived(ctx, run, dir, blob string) (bool, error)`: o remoto tem, ou já teve, o `blob`. Só lê o que o clone sabe do remoto.
- `func Upstream(ctx, run, data, repo, scope string) (Source, error)`: o `<escopo>.age` que o remoto tem.

**Tetos.** "Medido" é depois da mudança.

| Pacote | Medido | Teto antes | Teto novo |
|---|---|---|---|
| `vaultdisk` | 634 | - | 640 |
| `vaultgit` | 355 | 300 | 360 |
| `provider/vault` | 2.220 | 2.200 | 2.350 |
| `provider/*`, sem o `vault` | 2.221 | 4.200 | 3.350 |

As 850 linhas vêm de `provider/*`, o grupo com mais linhas livres. A soma da tabela continua 21.000, igual ao teto total.

## Como entra

Um commit só, com a correção do M2-07: este ADR, a linha no índice, as notas nos ADRs 0002, 0026, 0031 e 0044, a regra `architecture`, o código, `.golangci.yml`, `scripts/gate-packages.txt`, `scripts/limits/ceilings.tsv` e os testes deles.

## Como é verificado

- `scripts/depguard_test.sh`: o grafo permitido passa; o `vaultdisk` que importa `seal`, `domain`, `provider`, `vaultgit` ou `os/exec` falha, e o `vaultdisk` importado por `app`, `cmd`, outro provider, `platform`, `seal`, `vaultgit` e `e2e/suite` falha (regras `vaultdisk`, `ports` e `vaultdisk-importers`).
- `scripts/check-limits-go_test.sh`: o `vaultdisk` passa em 640 e falha em 641; `provider/*` passa em 3.350 e falha em 3.351.
- `internal/vaultdisk` tem testes próprios; a tabela do ADR 0031, item 7, é o `TestCapturaTabela`, em `provider/vault`.

## Consequências

- O `provider/vault` fica com 130 linhas para os verbos de recipients e o `rotated` (M2-08).
- `provider/*` fica com 1.129 linhas livres para o M3 ao M5, contra as 2.200 do orçamento do ADR 0043: faltam 1.071. O M3 traz o `php` e os serviços; o teto volta à mesa na abertura dele.

## Alternativas recusadas

- **Subir o teto do `provider/vault`:** resolvia só o tamanho, que vinha de responsabilidades juntas.
- **Mover para o `vaultgit`:** ele cuida do clone, e o registro é dos destinos.
- **Tirar do `app`:** o ADR 0044 já o deixou com 43 linhas de folga sobre o orçamento.

## Em aberto

Nenhum item.
