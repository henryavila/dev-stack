# 0026. Núcleo do M1: tipos, portas, config, resolve, plan, state e executor

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Estende a lista fechada de nomes do [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md) e confirma, com menos métodos, a forma da trava que ele deixou em texto.
- **Origem:** escopo v2, D12; ADRs [0001](0001-modelo-de-recursos-e-providers.md), [0002](0002-dependencias-nucleo-e-teto-por-pacote.md), [0007](0007-toml-schema-precedencia-e-locks.md), [0008](0008-estado-do-host.md), [0010](0010-execucao-install-remove-ensure.md) e [0011](0011-cli-publica-como-api.md). Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Contexto

O D06 entregou os tipos e as portas que o `version` e o contrato de provider usam. O D12 precisa ler o `devstack.toml`, unir pedidos, planejar, aplicar com journal e retomar depois de uma interrupção. Os ADRs dizem o comportamento; faltavam as assinaturas, a biblioteca de TOML e alguns pontos em que duas leituras eram possíveis.

## Decisão

Só existem os nomes exportados listados aqui e no ADR 0023. Nome a mais pede ADR.

### 1. `internal/domain`

```go
// ref.go
type Ref struct {
	Kind ResourceKind
	ID   string
}
func (r Resource) Ref() Ref
func (r Ref) String() string // "service/redis"; é o ID do item na saída (ADR 0006)

// requirement.go
// Requirement é o pedido de um recurso por uma fonte.
type Requirement struct {
	Resource Resource
	By       string // project.id de quem pede
	Key      string // chave do TOML, para a mensagem: "services.redis"
}

// Chaves de Spec com regra própria no resolve e no plan.
const (
	SpecMin   = "min"   // piso da faixa, inclusive
	SpecBelow = "below" // teto da faixa, exclusive
	SpecRun   = "run"   // "started": o serviço tem de estar de pé
)

// plan.go
type Plan struct{ Actions []Action }

// origin.go
type Origin string
const (
	OriginCreated Origin = "created"
	OriginAdopted Origin = "adopted"
)
func (o Origin) Valid() bool

// version.go
type Version struct{ /* não exportado */ }
func ParseVersion(s string) (Version, error) // só dígitos e pontos: "8", "8.0.5"
func (v Version) Compare(o Version) int       // componente ausente vale 0
func (v Version) String() string

type Range struct{ /* não exportado */ }     // [min, below); o valor zero aceita tudo
func ParseRange(s string) (Range, error)
func NewRange(min, below string) (Range, error) // "" deixa o lado aberto
func (r Range) Contains(v Version) bool
func (r Range) Intersect(o Range) (Range, bool) // falso quando a interseção é vazia
func (r Range) Bounds() (min, below string)     // "" no lado aberto
func (r Range) String() string
```

`Command` ganha `CommandValidate = "validate"`, `CommandProjectAdd = "project add"`, `CommandProjectList = "project list"`, `CommandCheck = "check"` e `CommandInstall = "install"`.

**Sintaxe aceita por `ParseRange`:** `8.3` e `8.3.x` (`[8.3, 8.4)`), `8` (`[8, 9)`), `^8.3` (`[8.3, 9)`), `^0.3` (`[0.3, 0.4)`), `~8.3.0` (`[8.3.0, 8.4)`), `>=22`, `<23`, e os dois últimos juntos separados por espaço ou vírgula. `v` antes do número é aceito. `~8.3` é erro porque o npm e o Composer o leem de formas diferentes; a dica é `~8.3.0`. `||`, `-`, `*`, `>` e `<=` também são erro, com a dica de fixar a versão no TOML. O que tem um número só, sem operador, fixa os componentes escritos.

### 2. `internal/host`

```go
// ReadFS ganha:
ReadDir(path string) ([]fs.DirEntry, error)
// FS ganha:
MkdirAll(path string, perm fs.FileMode) error

// Call ganha:
Dir   string   // "" é a pasta do processo
Env   []string // "NOME=valor", por cima do ambiente do construtor; nunca segredo (ADR 0004)
Stdin []byte   // nil fecha o stdin
Root  bool     // roda por sudo; ver o item 3

var ErrRootDenied = errors.New("chamada de root numa porta de leitura")
var ErrNoRoot     = errors.New("sudo pede senha")

// clock.go
type Clock interface{ Now() time.Time }

// lock.go
type Lock interface {
	TryAcquire(ctx context.Context, holder domain.Command) (Lease, error)
}
type Lease interface{ Release() error }
type BusyError struct{ Holder domain.Command }
func (e *BusyError) Error() string
```

`Acquire` com espera e `Join` com token, do texto do ADR 0023, **não** nascem aqui: quem os usa é o `ensure`, no M3 (D33). Antes disso seriam porta sem consumidor (AP-7).

### 3. `internal/host/real`

```go
func NewExec(env []string) *Exec // env é o ambiente base; quem o lê é o cmd
func (e *Exec) Run(ctx context.Context, c host.Call) (host.Result, error)
func NewReadExec(e *Exec, decl []domain.Observation) host.ReadExec
func NewClock() host.Clock
func NewLock(path string) host.Lock
```

- **Programa pelo PATH do `env`** recebido, não pelo do processo.
- **Grupo próprio** (`Setpgid`). No limite ou no cancelamento: SIGTERM ao grupo, 5 segundos, SIGKILL. `Cmd.WaitDelay` de 6 segundos cobre o neto que segura o stdout. Estouro devolve `ErrLimit`; cancelamento, `ctx.Err()`.
- **Código diferente de 0 não é erro:** volta em `Result.Code`. Erro é não ter rodado.
- **Root:** a chamada vira `sudo -n -- timeout --signal=TERM --kill-after=5s <limite>s <argv>`. O devstack não manda sinal ao comando de root: quem o encerra no limite é o `timeout`, que roda como root, e o cancelamento espera o comando acabar ([ADR 0010](0010-execucao-install-remove-ensure.md), "Timeout"; `TestExecRootCancelado`, `TestRootSemSinal`). A árvore inteira só tem encerramento garantido sem root. O 124 do `timeout`, e o 137 depois do limite, viram `ErrLimit`. Os códigos 125 a 127 são erro: o comando não rodou (`TestExecRootNaoRodou`). Chamada de root com `Env` é recusada. Antes, `sudo -n true`: se falha, `ErrNoRoot`, e nada roda. O limite de fora é o da chamada mais 10 segundos.
- **`NewReadExec`** recusa `Root` com `ErrRootDenied`, além do que o ADR 0023 já fixa. O tipo devolvido não implementa `host.Exec`.
- **Arquivos por sistema:** `proc_unix.go` (`//go:build unix`) e `proc_other.go` (`//go:build !unix`), onde `Run` e `TryAcquire` devolvem erro "não suportado". O L-PLAT só aceita isso em `host/real`.
- **Trava:** `flock(LOCK_EX|LOCK_NB)` num arquivo 0600, que guarda o nome do comando dono. Quem perde lê o nome e devolve `*BusyError`. O arquivo nunca é apagado: apagar um arquivo travado abre corrida.

### 4. `internal/config`

```go
type Input struct {
	Dir     string            // pasta do projeto, absoluta
	Files   map[string][]byte // caminho relativo -> conteúdo; ausente não entra
	Profile string            // "" é a base
}
type Project struct {
	ID           string
	Dir          string
	Devstack     domain.Range
	Requirements []domain.Requirement
}
type Problem struct {
	File, Key, Message string
	Line               int  // 0 quando não há
	Warn               bool // aviso não reprova
}
func Files() []string                      // os caminhos que o app tenta ler, em ordem
func Load(in Input) (Project, []Problem)
```

- **`config` não lê arquivo:** o `depguard` só o deixa importar `domain`. O `app` lê por `host.ReadFS` e passa os bytes. O arquivo que não existe não entra no mapa; outro erro de leitura é do `app`, que sai 2.
- **Biblioteca:** `github.com/pelletier/go-toml/v2` v2.4.3, única dependência nova do produto. Dá caminho e linha de cada chave desconhecida e não traz dependência própria. Descartada a `BurntSushi/toml`: lista a chave desconhecida sem a linha.
- **Seções do M1:** `schema`, `project`, `apt`, `runtimes`, `services`, `sites`, `profiles`. As outras do ADR 0007 são recusadas com "a seção X ainda não é suportada nesta versão", e não como chave desconhecida.

```toml
schema = 1
apt = ["acl"]

[project]
id = "fixture-a"
devstack = ">=0.1 <1"

[runtimes]
node = "22"

[services.redis]
min = "7"
max = "8"          # aceita todo o 8; vira below = "9"

[sites.app]
domain = "fixture-a.test"
aliases = ["www.fixture-a.test"]
root = "public"
template = "static"
https = "redirect"

[profiles.prod]
inherit = false
apt = ["acl"]
```

- **De seção para pedido:**

  | Seção | Pedidos |
  |---|---|
  | `apt = ["x"]` | `package/x` |
  | `runtimes.node` | `tool/node` com `min` e `below` |
  | `services.redis` | `service/redis` com `min`, `below` e `run = "started"` |
  | `sites.<nome>` | `package/acl`, `service/nginx` (`run = "started"`), `ca/local` e `site/<domain>` com `domain`, `aliases` (ordenados, separados por espaço), `root` (absoluto), `template` e `https` |

- **`max` inclui o que começa por ele:** `max = "8.0"` aceita 8.0.35 e recusa 8.1.
- **Validações:** `project.id` casa `^[a-z][a-z0-9-]{0,39}$`; domínio e alias casam `^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.test$`; `root` é relativo e não sai do projeto por `..`; `services` só aceita `redis`; `template` só `static`; `https` só `redirect`, `both` ou `off`.
- **`services.<nome>.start`** só aceita `boot`, que é o padrão; `demand` e `manual` são "ainda não suportado nesta versão" (M3).
- **Perfis,** pelas decisões do ADR 0007: com `inherit = true` (padrão), mapas se fundem por chave e as listas do M1, que são de texto (`apt`, `aliases`), viram a união sem repetição; `disable` desliga seções. O perfil `prod` sem `inherit` vale como `false`; com `true`, é erro. `inherit = false` parte só do `project`.
- **Duas fontes sem valor no TOML:** faixas que não se cruzam são erro que cita as duas; se cruzam, vale a de maior precedência. Com valor no TOML, a que diverge é aviso.
- **Faixa do devstack:** `project.devstack` é conferida pelo `app` contra a versão do binário; fora da faixa é `fail`, e versão que não é de release é `warn`.
- **Fontes do M1, só para `node`:** `.nvmrc`, `.tool-versions`, `mise.toml` (`[tools]`) e `package.json` (`engines.node`), com a precedência do ADR 0007. `lts/*` e `latest` são erro com a dica de fixar no TOML. Fonte que não dá para ler (`||`, por exemplo) é erro só quando ela é a escolhida; com `runtimes.node` no TOML, vira aviso. O `composer.json` entra com o PHP, no M3.
- **Schema:** `docs/schema/devstack-1.schema.json`, gerado num teste com `-update`, como já é o da saída (`internal/ui/cli/schema_test.go`).

### 5. `internal/resolve` e `internal/plan`

```go
package resolve
type Ask struct{ By, Key, Value string }
type Conflict struct {
	Ref  domain.Ref
	Attr string // chave de Spec em conflito, ou "domain"
	Asks []Ask
}
func Merge(reqs []domain.Requirement) ([]domain.Resource, []Conflict)

package plan
func Order(want []domain.Resource) []domain.Resource
func For(want domain.Resource, got domain.State) (domain.Action, bool) // falso: nada a fazer
func Build(want []domain.Resource, got map[domain.Ref]domain.State) (domain.Plan, error)
```

- **União:** mesmo `Ref` vira um recurso só. `min` e `below` se intersectam; outra chave com valores diferentes é conflito, e chave que só um pede entra. Dois `site` que dividem um domínio ou alias são conflito com `Attr = "domain"`. O resultado sai ordenado por tipo e ID, e a união é comutativa; a ordem de aplicar é do `plan.Order`, porque o `resolve` não importa o `plan`.
- **Ordem fixa por tipo:** `package`, `ca`, `tool`, `php`, `service`, `vault-item`, `file`, `site`, `worker`, `step`; dentro do tipo, por ID. Não há campo de dependência: nada no M1 precisa, e o `after` dos steps chega no M3.
- **`For`:** não existe → `create`; tudo que o pedido traz está igual → nada; a única diferença é `run` → `start`; senão → `rewrite`. Chave que só o observado tem é ignorada. `For` nunca devolve `destructive`.
- **`Build`** devolve erro se faltar o estado de algum recurso: ausência de observação não é "não existe".
- **O `Observe` responde nos termos do pedido.** Se a versão instalada cabe na faixa, o provider devolve `min` e `below` iguais aos pedidos; se não cabe, não os devolve e traz `version` com a versão real. Assim o `plan` só compara texto.

### 6. `internal/state`

```go
type Project struct {
	ID        string
	Dir       string
	CommonDir string // pasta git comum; "" fora do git
}
func New(root string, fsys host.FS, lock host.Lock, clock host.Clock) *Store
func (s *Store) Projects() ([]Project, error)
func (s *Store) Origin(r domain.Ref) (domain.Origin, bool, error)
func (s *Store) Lock(ctx context.Context, holder domain.Command) (*Session, error)

func (s *Session) AddProject(p Project) error
func (s *Session) Begin(a domain.Action) (int, error)
func (s *Session) Done(id int, applyErr error) error
func (s *Session) Adopt(r domain.Resource) error
func (s *Session) Finish() error // a operação terminou inteira; poda o journal
func (s *Session) Close() error  // solta a trava; sem Finish, a operação fica incompleta

var ErrProjectID = errors.New("project.id já registrado em outra pasta")
```

- **Escrita só pela `Session`,** que só existe com a trava: quem não travou não tem o método. Depois de uma escrita que falhou, a `Session` não grava mais nada, e só o `Close` vale (`TestAdoptDepoisDeBeginQueFalhou`).
- **Arquivos** em `root` (0700), cada um 0600, com `"schema": 1`: `projects.json`, `journal.json`, `origins.json`; a trava é `lock`. Schema maior que o conhecido é erro, sem tocar no arquivo.
- **`origins.json`** guarda por `Ref`: a origem e o SHA-256 do `Spec` em JSON com chaves ordenadas.
- **Retomada,** ao abrir a `Session`, antes de devolver: `create` com `Begin` e sem `Done` vira "criado"; `start` e `rewrite` sem `Done` mantêm a origem que havia ou, sem nenhuma, "adotado".
- **`Done` com erro** num `create` conta como interrompido: pode ter criado parte. Com `host.ErrNoRoot` o comando não rodou, e a origem fica como era antes do `Begin` (`TestDoneSemRoot`).
- **Poda:** `Finish` deixa só as entradas da operação atual e as incompletas.
- **`project add`:** o mesmo ID em outra pasta que existe só passa se o `CommonDir` for igual e não vazio, ou se o arquivo `.git` da pasta antiga já aponta para dentro de `<CommonDir>/worktrees/` (principal movido e reparado), e então o registro dela recebe o `CommonDir` novo na mesma gravação (`TestBinarioRepoMovido`, `TestBinarioCloneAlheio`). Recusado com a pasta git antiga ausente, a dica manda rodar `git worktree repair`. Os registros do ID cuja pasta não existe mais saem, e os recursos e as origens do projeto continuam (`TestAddProjectPastaQueSumiu`). Só o "não existe" conta: sem permissão, outro erro ou link pendente mantêm o registro. Repetir a mesma pasta com o mesmo ID não muda nada, salvo uma pasta git comum nova, que atualiza o registro; a mesma pasta com um ID novo troca o registro dela (`TestAddProjectTrocaID`). Na união, vale o primeiro registro de cada ID cuja pasta existe: a segunda worktree só tem efeito próprio com os workers, no M3.

### 7. `internal/app`

```go
type ReadDeps struct {
	FS        host.ReadFS
	Git       host.ReadExec // só `git rev-parse`
	Store     *state.Store
	Observers map[domain.ResourceKind]provider.Observer
	Version   string // versão do devstack; "" quando o build não a traz
}
type Deps struct {
	ReadDeps
	Appliers map[domain.ResourceKind]provider.Applier
}
func GitObservations() []domain.Observation

func Validate(ctx context.Context, d ReadDeps, dir string, emit func(domain.Event))
func ProjectAdd(ctx context.Context, d ReadDeps, dir string, emit func(domain.Event))
func ProjectList(d ReadDeps, emit func(domain.Event))
type CheckInput struct{ Dir, Profile string } // Dir já resolvido pelo cmd; Profile "" é a base
func Check(ctx context.Context, d ReadDeps, in CheckInput, emit func(domain.Event))
func Install(ctx context.Context, d Deps, emit func(domain.Event))
```

- **Nenhum caso de uso devolve erro:** todo resultado vira item, e o código sai de `domain.ExitFor`. Falha que impediu a verificação é `ItemUnverified`.
- **`Check` não recebe `Applier`:** só leitura por tipo (ADR 0003).
- **`check` e `validate` olham um projeto só:** o de `--project`, ou o da pasta atual (D05-71). Não leem nem escrevem o estado; o conflito entre projetos é do `install`, que une o registry inteiro.
- **Efeitos por comando** (D05-44): uma função não exportada devolve o conjunto do comando; antes de todo `Apply` o executor chama `Action.Validate` e recusa efeito fora do conjunto, com item `fail`.
- **Nada a listar ou instalar** (nenhum projeto registrado) é um item `skip`, código 0: lista de itens vazia sairia 2.

**Laço do `Install`:**
1. Trava. Ocupada: um item `fail` com o comando dono, e termina.
2. Lê os projetos do registry, `config.Load`, `resolve.Merge`. Problema que não é aviso ou conflito: itens `fail`, nada é aplicado.
3. **Mostra o plano antes de mudar algo:** observa todos, chama `plan.Build` e emite o item `plan`, `ok`, com uma linha por ação no `detail` e a contagem por efeito em `data`. Erro de observação aqui é `unverified`, e nada é aplicado. Este plano serve para mostrar; quem decide é o passo 4.
4. Para cada recurso, na ordem: observa; `plan.For`. Nada a fazer: `Adopt` se não há origem, item `ok` com `data.changed = "false"`.
5. Há ação: confere o efeito, `Begin`, `Apply`, `Done`, **observa de novo** e chama `plan.For`. Sem diferença: item `ok` com `data.changed = "true"`. Com diferença: item `fail`, "aplicado, mas o host não ficou como o pedido".
6. Erro ou diferença para o laço. Cada recurso que sobrou vira `skip`, "não aplicado: parou em <ref>".
7. Tudo certo: se alguma ação foi aplicada, observa todos de novo; o que deixou de estar como o pedido sai `fail` com o ID `confere/<ref>`, e o que não deu para observar sai `unverified`, sem `Finish` (`TestInstallConfereNoFim`). Sem nenhum dos dois: `Finish`. Sempre: `Close`.

A observação que decide é feita uma a uma, e não só no começo, porque aplicar um recurso muda o que o seguinte vê: instalar o pacote do nginx já sobe o serviço.

- **Pasta registrada que não existe mais** sai `warn` e não impede o resto: vale a primeira pasta seguinte do mesmo ID que existe, e o aviso diz qual; sem ela, o projeto é pulado. A dica manda registrar a pasta nova (`TestInstallPastaQueSumiu`, `TestInstallWorktreeQueSumiu`). Pasta sem permissão ou ilegível impede o `install`.
- **`ErrNoRoot`** vira item `action` (código 1) com a dica `rode sudo -v e repita`. **`domain.ErrNeedsUser`** (falta algo que só a pessoa faz, como aceitar o UAC) também vira `action`, com a dica `faça o que falta e rode devstack install de novo` (`TestInstallParaNoMeio`, `TestOrigemDoQueEsperou`).
- **Sem confirmação interativa no M1:** o `install` só faz `create`, `start` e `rewrite`, e nenhum apaga dado. O plano aparece no passo 3.

### 8. `cmd/devstack`

- `--project` vale a pasta atual quando falta.
- Comandos: `version`, `validate [--project <pasta>]`, `project add <pasta>`, `project list`, `check [--project <pasta>] [--profile <nome>]`, `install`. Todos com `--json`.
- Uma tabela não exportada descreve cada comando (nome, flags, uma linha de ajuda); o `usage` e o texto versionado `docs/cli.md` saem dela, e um teste com `-update` compara.
- O `cmd` lê `PATH`, `HOME`, `XDG_STATE_HOME`, `XDG_DATA_HOME`, `XDG_CACHE_HOME`, `USER`, `LANG`, `EDITOR`, `TERM` e `SSH_AUTH_SOCK`, e os passa por construtor. O ambiente base do `Exec` leva só os sete primeiros, mais `LC_ALL=C.UTF-8`. O `EDITOR` escolhe o editor do cofre (sem ele, `nano`), e o `TERM` vai só para o processo que recebe o terminal (`TestBinarioVaultEditor`). O `SSH_AUTH_SOCK` vai só para o `git commit` do cofre, que a pessoa pode assinar com o agente de chaves (`TestBinarioVaultAmbiente`).
- O `PATH` desse ambiente começa por `<Data>/bin`, e o que o devstack instala vence o do sistema (`TestAmbienteDosProcessos`). `<Data>` é `$XDG_DATA_HOME/devstack` ou, sem caminho absoluto ali, `$HOME/.local/share/devstack`.
- **Sinal:** o primeiro SIGTERM, SIGINT ou SIGHUP cancela o contexto; o SIGINT e o SIGHUP que o pai mandou ignorar continuam ignorados, e o SIGTERM sempre cancela. No comando que só lê, o segundo sinal encerra o devstack na hora. No `install`, não: ele avisa que espera a ação em andamento terminar (`TestInstallSinal`, `TestInstallInterrompidoNoApply`).

### 9. `internal/testkit`

```go
type Step struct {
	Call   host.Call // compara Argv, Dir e Root; Limit só tem de ser > 0
	Result host.Result
	Err    error
}
func NewExec(steps []Step) *Exec      // implementa host.Exec; roteiro em ordem
func (e *Exec) Read(decl []domain.Observation) host.ReadExec
func (e *Exec) Rest() []Step           // o que não foi chamado
func NewClock(now time.Time) *Clock    // implementa host.Clock
func (c *Clock) Advance(d time.Duration)
func NewLock() *Lock                   // implementa host.Lock
```

Chamada fora do roteiro devolve erro com o argv, nunca resultado vazio.

## Como entra

O primeiro commit da `m1/d12` traz este ADR, a linha no índice e, nas regras: `architecture` ("Use só os nomes exportados que os ADRs 0023 e 0026 listam"), `config-state` (seções do M1, sessão com trava, arquivos do estado) e `testing` (o contrato fake × real cobre `Exec`, `Lock` e `FS`). O `go.mod` muda no cartão M1-05.

## Como é verificado

| O quê | Prova |
|---|---|
| Faixas, união, ordem e plano | tabelas e propriedades em `domain`, `resolve` e `plan`; cobertura ≥ 90% |
| `Exec` real encerra a árvore | teste que cria neto com `sleep` e confere que ele morreu |
| Fake igual ao real | a mesma tabela de casos contra o `testkit` e o `host/real` |
| Trava | dois processos de verdade no teste; o morto solta |
| Retomada (A18) | caso `install_interrompido` do e2e no container: SIGKILL entre `Apply` e `Done` |
| Schema e ajuda | testes que comparam com o versionado |

## Consequências

- O `plan` fica trivial, e a tradução da faixa vai para o provider, que tem contrato contra o real.
- Uma observação a mais por ação aplicada. Em troca, o `install` nunca diz "ok" sem ter visto.
- O usuário precisa de `sudo` válido antes do `install`. Regra de sudoers do produto só no M3, com o `ensure`.

## Alternativas descartadas

- **Plano inteiro antes de aplicar:** a observação do começo fica velha no meio do `install`.
- **Campo de dependência entre recursos:** sem consumidor no M1.
- **`config` lendo arquivo:** fere a tabela do ADR 0002.
- **Encerrar root mandando sinal pelo processo comum:** o sinal chega ao `sudo`, e o SIGKILL o mata com o comando de root ainda vivo ([ADR 0010](0010-execucao-install-remove-ensure.md)).
- **Estado num arquivo só:** cada escrita regravaria tudo, e um formato novo migraria tudo junto.

## Em aberto

Nenhum item.
