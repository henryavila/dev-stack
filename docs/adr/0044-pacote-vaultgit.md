# 0044. Pacote `vaultgit`: o clone do cofre

- **Status:** Proposto (2026-12-28)
- **Substitui:** nenhum. Acrescenta uma linha à tabela de importação e à de tetos do [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) e muda o teto do `app` do [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md).
- **Origem:** o cartão M2-07 levou o `provider/vault` a 2.333 linhas, com teto de 2.200. O operador pediu em 2026-12-28 tudo bem modularizado; a divisão foi decidida pelo orquestrador.

## Contexto

O `provider/vault` juntava duas coisas: abrir e gravar segredo, e cuidar do clone do repositório do cofre com o git. A segunda só vê o arquivo cifrado. O [ADR 0042](0042-teto-proprio-do-vault.md) recusou um segundo pacote porque ele abriria o `seal` a mais um importador; este não importa o `seal`.

## Decisão

**`internal/vaultgit`** tem o que só fala com o git do cofre: o endereço do repositório, a pasta do clone, clonar, atualizar, dizer por que o pull foi recusado, o git endurecido e a leitura do `<escopo>.age`.

- **Importa** só `domain` e `host`. Não importa `seal`, `provider` nem `os`.
- **É importado** só por `provider/vault`.
- **Nenhuma função dele recebe `domain.Secret` nem conteúdo aberto.** O que ele lê do clone está cifrado ou é público.

```go
package vaultgit // só o provider/vault importa
func Dir(data, repo string) (string, error) // a pasta do clone
type Source struct{ Sealed []byte; Dir, Sum, Why string } // com Why, o arquivo não está lá
func Read(fsys host.ReadFS, data, repo, scope string) (Source, error)
type Git struct{ /* não exportado */ }
func New(rw host.Ports) Git
func (g Git) Refresh(ctx context.Context, repo string) error // clona ou faz pull --ff-only
```

O M2-07 acrescentou o que o commit do cofre pede, também sem conteúdo aberto: `File` e `ErrNotFile` (lê um arquivo comum do clone), `Source.None`, `Ready`, `Uncommitted`, `Commit` e `Push`. As correções dele acrescentaram o que diz se um arquivo do clone chegou ao ramo do cofre, se perdeu ou ainda espera: `Unsent`, `Fate`, com `Blob` e `State`, `Upstream` e `Seen`. As definições estão no [ADR 0031](0031-cofre.md), item 7, e os nomes, no 0046. Com isso o pacote mede 390 linhas, e o teto dele passa a 390 pelo [ADR 0046](0046-pacote-vaultdisk.md). O rascunho aberto não passa por ele: quem o lê é o `provider/vault`.

O M2-08 acrescentou o que recifrar o cofre inteiro pede: `func (g Git) Clean(ctx, repo string) (string, error)`, a pasta do clone sem nada por gravar nem enviar; `func (g Git) Save(ctx, files []Source) ([]string, error)`, que grava os arquivos já cifrados e devolve os nomes para o `Commit`; `func Cloned(fsys host.ReadFS, data, repo string) (string, error)`; `func Scopes(fsys host.ReadFS, dir string) ([]string, error)`; `func (g Git) Proposals(ctx, dir string) ([]string, error)`, os outros ramos do remoto com arquivo do cofre; e `func (g Git) Written(ctx, dir, name, file string) ([]string, error)`, o que `file` era nos commits que gravaram o `name` de agora. O teto passa a 500, pelo ADR 0046.

**Tetos.** "Medido" é depois da mudança.

| Pacote | Medido | Teto antes | Teto novo |
|---|---|---|---|
| `vaultgit` | 199 | - | 300 |
| `provider/vault` | 1.358 | 2.200 | 2.200 |
| `app` | 1.157 | 2.200 | 2.100 |

As 300 linhas vêm da reserva de 200 do ADR 0043 e de 100 do `app`, que era o pacote com mais folga sobre o orçamento daquele ADR (143) fora o próprio `provider/vault`. A soma da tabela passa a 21.000, igual ao teto total: a reserva acabou.

## Como entra

Um commit só, sem mudar comportamento: este ADR, a linha no índice, as notas no ADR 0002, a regra `architecture`, o código movido, `.golangci.yml`, `scripts/gate-packages.txt`, `scripts/limits/ceilings.tsv` e os testes deles.

## Como é verificado

- `scripts/depguard_test.sh`: o grafo permitido passa; o `vaultgit` que importa `seal`, `provider` ou `os/exec` falha, e o `vaultgit` importado por `app`, `cmd`, outro provider, `platform`, `seal` e `e2e/suite` falha (regras `vaultgit`, `ports` e `vaultgit-importers`).
- `scripts/check-limits-go_test.sh`: o `vaultgit` passa no teto e falha uma linha acima; o `app` passa em 2.100 e falha em 2.101.
- `internal/vaultgit` tem testes próprios, com um git de mentira.
- Que nada dele recebe conteúdo aberto é conferido na revisão; o `gatelint` já recusa `Reveal()` fora de `seal` e `provider/vault`.

## Consequências

- O `app` fica com 43 linhas de folga sobre o orçamento do M3 ao M5, sem contar o que falta do M2. Os verbos do cofre gastam mais do que isso: o orçamento do `app` volta à mesa na abertura do M3.
- Sem reserva, o próximo teto maior tira linhas de outro pacote ou muda o total, que é do operador.

## Alternativas recusadas

- **Subir o teto do `provider/vault`:** o tamanho vinha de duas responsabilidades juntas.
- **Subpacote `provider/vault/git`:** um `provider/*` não importa subpacote do próprio (ADR 0002).

**Mudança posterior:** o [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) sobe o teto total para 26.000 e troca o teto do `app` e os demais.

## Em aberto

Nenhum item.
