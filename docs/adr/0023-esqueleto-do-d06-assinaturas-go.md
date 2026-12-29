# 0023. Esqueleto do D06: assinaturas Go

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum. Dá a forma em Go ao que os ADRs 0001, 0003, 0004, 0006, 0008, 0009, 0010 e 0011 decidem.
- **Origem:** escopo v2 (seções: Arquitetura › Modelo, Dependência entre pacotes, Regras de código; Marcos M0, D06 e D07); decisões do operador de 2026-12-15, registradas no plano `.ai/plans/2026-12-15-d05-decisoes-em-aberto.md` e nos ADRs donos: D05-29 a D05-43, D05-49 a D05-51, D05-61, D05-65 a D05-68, D05-73 e D05-96 a D05-106 (os pontos N2 a N14 do plano da leva), e os pontos de processo N1 e N15 ("Processo do D06" do mesmo plano)

## Contexto

O D06 é o esqueleto: os tipos de `domain`, as portas de `host`, a interface de provider, `Event`, a saída schema 1, o `testkit` com o harness de contrato e o `cmd` mínimo com `devstack version --json`. A leva roda em ondas paralelas, um cartão por área (D06-DOM, SEC, PORTS, OUT, KIT, CMD, LINT e LIMITS). Sem as assinaturas fixadas antes, cada cartão inventaria a sua, e a arquitetura nasceria dentro do cartão (AP-8). O verificador de governança também recusa, sem ADR novo no PR, a mudança em `internal/domain/**`, na raiz de `internal/host/` ou de `internal/provider/` e no `go.mod`, e também sem mudança em `.claude/rules/` (R5, ADR 0017; ver "Como entra").

Este ADR congela essas assinaturas antes dos cartões (N1). Ele não repete as decisões dos outros ADRs: dá a elas a forma em Go e diz de onde vem cada parte. O que o hello do D07 ainda não usa fica fora e entra depois, por ADR.

## Decisão

Onde um ponto dependia de uma escolha do operador, a Decisão diz o número dela ("Escolhas do operador", no fim). O operador escolheu a recomendação em todas em 2026-12-15.

### Regras gerais

1. **Lista fechada.** Nome exportado que não está aqui não entra no D06; nome não exportado é livre dentro do pacote. Tipo, campo, método ou função exportada nova nesses pacotes pede ADR. O R5 já recusa sem ADR a mudança em `domain` e na raiz de `host` e de `provider`.
2. **Vocabulário (D05-100, AP-5).** Todo tipo nomeado de `domain` com base `string` ou inteira é vocabulário. Os valores válidos são as constantes declaradas em `domain`, e o lint do AP-5 ([ADR 0024](0024-analisador-proprio-do-gate.md)) recusa literal desse tipo fora de `domain`. Por isso, valor que não é vocabulário (id, rótulo, caminho, versão) é `string` sem tipo nomeado. Nos vocabulários de base `string`, o valor zero `""` é inválido. `ExitCode` é o único de base inteira, e o zero dele é o código de sucesso.
3. **Sem estado de pacote (AP-2).** Nenhuma variável de pacote, salvo as duas formas do D05-99: `var ErrX = errors.New(...)` e `var _ I = (*T)(nil)`. A lista dos valores de um vocabulário sai de uma função que devolve um slice novo a cada chamada, nunca de uma `var`.
4. **Pureza (D05-29) e a lista de negação.** `domain` não importa nada do módulo nem os pacotes da lista de negação.
   - **A lista.** É a do D05-29 ([ADR 0001](0001-modelo-de-recursos-e-providers.md)): `os`, `os/exec`, `os/signal`, `net`, `net/http`, `syscall` e `io/ioutil`. A revisão do D06 acrescentou `log/syslog`, `crypto/tls`, `golang.org/x/sys/unix` e `golang.org/x/sys/windows`, os subpacotes de rede `net/rpc` e `net/smtp`, e `go/build` e `go/importer`, que leem a árvore de pacotes do host. Este ADR acrescenta `os/user`, que lê o banco de usuários do host, e `plugin`, que carrega código de fora. O ADR 0001 aponta para esta lista desde o registro das escolhas do operador, que também emendou o D05-35 (escolha 3).
   - **Como casa.** Cada entrada casa o caminho exato do import, como o `pkg$` do `depguard`: `net` recusa `net` e não recusa `net/url` nem `net/netip`, que só tratam texto e endereço. Por isso cada subpacote de rede é uma entrada própria. Onde a árvore inteira fica negada, a lista traz também a entrada com barra, como o `pkg/` do `depguard`: `net/http/` (`httptest`, `httputil`, `cookiejar`, `pprof`, `cgi`, `fcgi`), `net/rpc/` (`jsonrpc`) e `golang.org/x/sys/windows/`.
   - **Onde vale.** Em `domain`, `plan` e `resolve` (D05-29) e em `internal/provider/**` e `internal/platform/**` (regra 6).

   O que não está na lista passa no `depguard`; o D06 usa `errors`, `fmt`, `log/slog` (o `Secret` precisa dos dois últimos) e `time`. A escrita por `fmt.Print*`, `log` e as funções de `slog` que emitem passa no `depguard` e fica com a revisão ([ADR 0024](0024-analisador-proprio-do-gate.md), "O que cada lint deixa passar").
5. **Teto por pacote (D05-30).** O código do D06 cabe na tabela de tetos do ADR 0002: `domain` 700, `host` 250, `provider` (raiz) 150, `app` 1.300 e `ui/*` 600 linhas.
6. **Efeito no host só pelas portas** (ADR 0002, "dependências entram por construtor (`Exec`, `FS`, ...)"; ADR 0003, itens 5 e 6). Vale para `internal/provider/**` (a raiz e cada `provider/<tipo>`) e `internal/platform/**`, inclusive as sondas, que recebem `host.ReadFS`, em todo `.go`, inclusive teste: o teste de provider usa os fakes do `testkit`. Nesses pacotes, a escrita e a leitura do host passam só pelas portas; o IO real fica em `internal/host/real` e em `cmd/devstack`, que montam as portas. Sem isso, um provider escreveria no host com `os.WriteFile` ou `exec.Command` sem passar por porta: o `golangci-lint` de hoje dá 0 achado nesse caso (medido pela revisão). Três mecanismos fecham os caminhos conhecidos, todos do D06-LINT ([ADR 0024](0024-analisador-proprio-do-gate.md)):
   - **A lista de negação da regra 4**, no `depguard`, com fixtures no `scripts/depguard_test.sh`: um provider de mentira que importa `os` e `os/exec` sai 1, e um que importa `net/url` sai 0. O `os.DirFS` cai junto com o `os`.
   - **O L-PORT**, do `gatelint`: recusa as funções de pacotes fora da lista que leem o host por dentro: `filepath.Walk`, `WalkDir`, `Glob`, `EvalSymlinks` e `Abs`, o `ParseFiles` e o `ParseGlob` de `text/template` e de `html/template`, e as outras da tabela do ADR 0024. `filepath.Join`, `Clean` e as funções que só mexem no texto do caminho continuam livres.
   - **O L-CGO**, do `gatelint`: o produto não usa cgo. Em `internal/**` e `cmd/**`, nenhum `import "C"`, nenhum arquivo de fonte que não é Go (`.s`, `.c`, `.syso` e os outros) e nenhuma diretiva `//go:linkname`. O `depguard` não vê o `import "C"`, porque `C` é um pseudopacote. Como o lint acha o cgo com ele ligado e desligado está no ADR 0024. O `check-coverage` liga o cgo só para medir; isso não é uso de cgo pelo código.

   O que os três não fecham está no "O que cada lint deixa passar" do ADR 0024 e fica com a revisão.

   A regra 6 não vale para o módulo inteiro. Os outros pacotes seguem o que os ADRs 0001 e 0002 já dizem: `domain`, `plan` e `resolve` têm a pureza do D05-29 (regra 4); `config` lê o TOML, o `catalog/` e o `packs/` (ADR 0001) e é, com o `cmd`, o único que lê o ambiente (ADR 0002, AP-2); `state` é o dono único do estado do host (ADR 0008) e importa `host` (ADR 0002); `app` orquestra e recebe as dependências por construtor (ADR 0002). Este ADR não acrescenta regra de IO a `config`, `state` e `app`.

### Importações por pacote

A coluna "Módulo" segue a tabela do [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) e as regras do `depguard` no `.golangci.yml`. A coluna "Biblioteca" diz o que o D06 usa; não é lista fechada. Em `domain`, vale a lista de negação da regra 4; em `provider/**` e `platform/**`, a regra 6.

| Pacote | Módulo | Biblioteca | Cartão | Fonte |
|---|---|---|---|---|
| `internal/domain` | nada | `errors`, `fmt`, `log/slog`, `time` | DOM, SEC | ADR 0002; D05-29 |
| `internal/host` (raiz) | `domain` | `context`, `errors`, `io/fs`, `time` | PORTS | ADR 0002 |
| `internal/provider` (raiz) | `domain` (escolha 1, opção B) | `context` | PORTS | ADR 0002; D05-37 |
| `internal/app` | `domain`, `host`, `provider`; `config`, `resolve`, `plan` e `state` quando existirem | sem IO | CMD | ADR 0002; D05-31 |
| `internal/ui/cli` | `domain`; `app` é permitido e não é usado no D06 | `encoding/json`, `fmt`, `io` | OUT | ADR 0011 |
| `internal/testkit` | `domain`, `host`, `provider`; só `_test.go` o importa | `testing`, `io/fs` | KIT | ADR 0012 |
| `cmd/devstack` | todos | `flag`, `io`, `os`, `runtime/debug` | CMD | ADR 0002 |
| `internal/host/real`, `state`, `config`, `resolve`, `plan` | — | — | no D06, sem código. Hoje existem: `host/real` tem `FS`, `Exec`, `Clock` e `Lock` (`TestFSContrato`, `TestExecContrato`, `TestClockContrato`, `TestLockContrato`), e há `state`, `config`, `resolve` e `plan` | D07, D12 e seguintes |
| `internal/provider/<tipo>`, `internal/platform/*` | — | sem a lista de negação da regra 4, sem as funções do L-PORT e sem cgo (regra 6) | sem código no D06; a regra do `depguard`, o L-PORT e o L-CGO entram com o D06-LINT | D12, D13 e seguintes |

### `internal/domain` (cartões D06-DOM e D06-SEC)

**Vocabulários.**

```go
package domain

// Effect é o efeito declarado de uma Action (ADR 0003, item 1).
type Effect string

const (
	EffectRead        Effect = "read"
	EffectCreate      Effect = "create"
	EffectStart       Effect = "start"
	EffectRewrite     Effect = "rewrite"
	EffectDestructive Effect = "destructive"
)

func Effects() []Effect      // os cinco, nesta ordem
func (e Effect) Valid() bool // falso para "" (D05-38) e para todo valor fora da lista

// ResourceKind é o tipo de recurso (ADR 0001; D05-35).
type ResourceKind string

const (
	KindPackage   ResourceKind = "package"
	KindTool      ResourceKind = "tool"
	KindPHP       ResourceKind = "php"
	KindService   ResourceKind = "service"
	KindWorker    ResourceKind = "worker"
	KindSite      ResourceKind = "site"
	KindCA        ResourceKind = "ca"
	KindFile      ResourceKind = "file"
	KindVaultItem ResourceKind = "vault-item"
	KindStep      ResourceKind = "step"
)

func ResourceKinds() []ResourceKind // os dez da tabela do ADR 0001, nesta ordem
func (k ResourceKind) Valid() bool

// Removal declara se o provider remove o que cria (ADR 0010, regra 6).
type Removal string

const (
	RemovalTested Removal = "tested" // remove; o harness prova criar e remover
	RemovalNever  Removal = "never"  // declara que não remove
)

func (r Removal) Valid() bool

// ItemState é o estado de um item da saída (ADR 0006; D05-49).
type ItemState string

const (
	ItemOK         ItemState = "ok"
	ItemFail       ItemState = "fail"
	ItemWarn       ItemState = "warn"
	ItemSkip       ItemState = "skip"
	ItemAction     ItemState = "action"
	ItemUnverified ItemState = "unverified"
)

func ItemStates() []ItemState // os seis, nesta ordem
func (s ItemState) Valid() bool

// ExitCode é o código de saída (ADR 0006, item 1).
type ExitCode int

const (
	ExitOK         ExitCode = 0
	ExitFail       ExitCode = 1
	ExitIncomplete ExitCode = 2
)

// Command é o comando da CLI que produziu a saída (campo command do schema 1).
type Command string

const CommandVersion Command = "version"

func (c Command) Valid() bool

// EventKind é o tipo de um Event.
type EventKind string

const EventItem EventKind = "item"

func (k EventKind) Valid() bool
```

`PlatformID` não entra no D06 (escolha 6).

**Regra do código de saída** (D05-105, D05-50). Mora em `domain`, como função pura; `ui/cli` só a chama ("a UI não tem regra", ADR 0006, item 5).

```go
// ExitFor calcula o código a partir dos estados dos itens.
func ExitFor(states []ItemState) ExitCode
```

Em ordem: lista vazia → `ExitIncomplete` (nada foi verificado; D05-105); algum estado inválido, inclusive `""` → `ExitIncomplete`; algum `unverified` → `ExitIncomplete`; senão, algum `fail` ou `action` → `ExitFail`; senão → `ExitOK` (`ok`, `warn` e `skip` não mudam o código). O erro de uso e a falha inesperada saem `ExitIncomplete` (D05-51); quem os decide é o `cmd`, não esta função.

**Recurso, estado observado e ação.**

```go
// Resource é um recurso desejado (ADR 0001).
type Resource struct {
	Kind ResourceKind
	ID   string            // único dentro do tipo
	Spec map[string]string // atributos do tipo; nunca segredo
}

// State é o que o Observe viu de um recurso (ADR 0001).
type State struct {
	Exists bool
	Spec   map[string]string // os atributos do Resource, como estão no host
}

// Action é uma ação do plano (ADR 0001; ADR 0003, item 1).
type Action struct {
	Effect   Effect
	Resource Resource
}

// Validate recusa Effect inválido, inclusive o zero (D05-38), e Kind inválido.
func (a Action) Validate() error

var (
	ErrInvalidEffect = errors.New("efeito inválido")
	ErrInvalidKind   = errors.New("tipo de recurso inválido")
)
```

O valor zero de `Effect` é inválido e `Validate` o recusa; o executor (D12) e o harness chamam `Validate` antes de todo `Apply` (D05-38). Não há construtor obrigatório: uma `Action` literal sem `Effect` cai no `Validate`.

**Declaração de observação** (D05-36). A forma é de `domain`, porque o executor, os fakes e o `host/real` precisam da mesma regra de casar, e ela é pura.

```go
// Observation declara um comando que o Observe do provider pode rodar.
type Observation struct {
	Program string        // nome exato do programa, sem barra; o PATH o resolve
	Prefix  []string      // argumentos com que a chamada tem de começar
	Limit   time.Duration // limite máximo da chamada; obrigatório e > 0 (ADR 0010; D05-68)
}

// Allows diz se argv casa: argv[0] igual a Program e argv[1:] começando por Prefix,
// elemento a elemento. argv vazio, Program vazio ou com barra e argv[0] com caminho
// nunca casam.
func (o Observation) Allows(argv []string) bool

// Match devolve o maior Limit entre os itens da declaração que casam argv, e se
// algum casou.
func Match(decl []Observation, argv []string) (limit time.Duration, ok bool)
```

- O que vem depois do prefixo é livre. O provider escolhe um prefixo cujo resto não muda o host; isso fica com a revisão (ver "Consequências").
- O provider declara o limite junto com o comando (D05-68, registrado no ADR 0010). O `ReadExec` recusa a chamada que não casa nenhum item (`host.ErrUndeclared`) e a que pede `Call.Limit` maior que o limite declarado (`host.ErrOverLimit`).

**Itens e eventos** (ADR 0006, itens 3 e 5; ADR 0011, "Camada de UI").

```go
// Item é um resultado da saída (D05-40).
type Item struct {
	ID     string
	State  ItemState
	Label  string
	Detail string
	Hint   string
	Data   map[string]string
}

// Event é o que o app emite e a UI formata. Texto e --json saem do mesmo fluxo.
type Event struct {
	Kind EventKind
	Item Item // quando Kind é EventItem
}
```

`Item` e `Event` só têm campos de texto e de vocabulário: um `Secret` não cabe neles por tipo (ADR 0004, item 3). `Data` leva valores de texto; outro tipo de valor muda o schema e pede ADR.

**`Secret`** (ADR 0004; D05-39; D05-97). Cartão D06-SEC, arquivo `internal/domain/secret.go`.

```go
// Secret guarda um segredo. Sem String, GoString nem Error.
type Secret struct{ /* não exportado */ }

func NewSecret(value []byte) Secret            // guarda uma cópia
func (s Secret) Reveal() []byte                // o único caminho do valor (D05-97); devolve uma cópia
func (s Secret) Format(f fmt.State, verb rune) // máscara fixa, em todo verbo e flag que chega a ele; %T e %p o fmt resolve antes, sem o valor
func (s Secret) LogValue() slog.Value          // a mesma máscara
func (s Secret) MarshalJSON() ([]byte, error)  // sempre erro
func (s Secret) MarshalText() ([]byte, error)  // sempre erro
```

- A máscara é o texto fixo `[segredo]`, igual para o valor vazio, curto e longo: não vaza o comprimento.
- O `fmt` não chama o `Format` de um campo não exportado. A representação interna é do cartão, com uma exigência: um `Secret` num campo não exportado de struct, impresso com `%v` ou `%+v`, não mostra o valor.
- O valor zero é um segredo vazio: `Reveal` devolve um slice vazio, e a máscara é a mesma.
- `Reveal` devolve `[]byte`, não `string`: a cópia é explícita, e o valor não entra num `+` sem conversão.
- Quem pode chamar `Reveal` e o que é proibido fazer com o resultado é o lint L-SEC ([ADR 0024](0024-analisador-proprio-do-gate.md); D05-98). No D06, só `internal/domain` chama.

### `internal/host` (cartão D06-PORTS)

`host` tem as portas e os tipos de valor das assinaturas delas, sem lógica nem IO (leitura do "só interfaces" do ADR 0001; ver escolha 4).

**Arquivos.**

```go
package host

// ReadFS lê arquivos e não tem método de escrita (ADR 0003, item 6).
type ReadFS interface {
	Stat(path string) (fs.FileInfo, error)
	ReadFile(path string) ([]byte, error)
}

// FS lê e escreve.
type FS interface {
	ReadFS
	WriteFile(path string, data []byte, perm fs.FileMode) error
	Remove(path string) error
}
```

**Processos** (ADR 0010; D05-36, D05-68).

```go
// Call é uma chamada de processo.
type Call struct {
	Argv  []string      // Argv[0] é o programa; nunca leva segredo (ADR 0004, item 4)
	Limit time.Duration // obrigatório e > 0; não há limite padrão (D05-68)
}

// Result é o fim de um processo.
type Result struct {
	Code   int
	Stdout []byte
	Stderr []byte
}

// ReadExec roda só os comandos da declaração de observação de um provider.
type ReadExec interface {
	Observe(ctx context.Context, c Call) (Result, error)
}

// Exec roda qualquer comando.
type Exec interface {
	Run(ctx context.Context, c Call) (Result, error)
}

var (
	ErrNoLimit    = errors.New("chamada sem limite")              // Limit <= 0; recusada antes de rodar
	ErrUndeclared = errors.New("comando não declarado")           // fora da declaração; recusada antes de rodar
	ErrOverLimit  = errors.New("limite acima do declarado")       // Limit maior que o da declaração; recusada antes de rodar
	ErrLimit      = errors.New("limite da chamada estourou")      // a árvore de processos foi encerrada
)
```

- `ReadExec` e `Exec` têm métodos de nomes diferentes de propósito: um `Exec` não satisfaz `ReadExec` por acaso.
- O `ReadExec` de um provider é montado com a declaração dele (`[]domain.Observation`, D05-36) e confere cada chamada com `domain.Match` antes de rodar: sem item que case, `ErrUndeclared`; com `c.Limit` maior que o limite do item, `ErrOverLimit`. Quem o monta é o executor (D12); no D06, só o harness do `testkit`. O construtor fica com a implementação (`host/real`, D12), não com a porta.
- Toda implementação recusa `Limit <= 0` com `ErrNoLimit`, antes de rodar. O encerramento da árvore no limite (D05-69) é do `host/real`, no D12. **Implementado** (`TestExecEncerraArvore`); com root, o encerramento da árvore não é garantido ([ADR 0010](0010-execucao-install-remove-ensure.md)). O `ReadExec` de verdade é o `real.NewReadExec`, e quem o monta é o `cmd`.

**Portas por fase** (ADR 0003, item 6; D05-37).

```go
// ReadPorts são as portas que Observe recebe, em todos os comandos.
type ReadPorts struct {
	FS   ReadFS
	Exec ReadExec
}

// Ports são as portas que Apply recebe.
type Ports struct {
	FS   FS
	Exec Exec
}
```

A implementação de `ReadFS` e de `ReadExec` posta em `ReadPorts` é de um tipo que não implementa `FS` nem `Exec`: a conversão `ro.FS.(host.FS)` falha. O harness confere isso nos fakes; o `host/real` (D12), no real.

Esses são os campos do D06. O M1 acrescenta `Platform`, `Clock`, `Data` e `Home` às duas ([ADR 0028](0028-plataforma-linux-e-providers-do-m1.md), item 1; `TestPortasPorFase`), e o harness as preenche também com a plataforma de mentira.

**Trava global: só texto, sem código no D06** (ADR 0010; D05-66, D05-67, D05-73; escolha 8). Nenhum arquivo do D06 declara a trava: o primeiro consumidor é o `state`, no D12. A forma fica aqui porque a interface do `state` (abaixo, D05-103) depende dela; o ADR do D12 a confirma ou a substitui.

```go
// Lock é a trava global do host. Quem a usa é o state (ADR 0008).
type Lock interface {
	// TryAcquire falha na hora se a trava está ocupada (install, remove; D05-66).
	TryAcquire(ctx context.Context, holder domain.Command) (Lease, error)
	// Acquire espera até limit, que é obrigatório e > 0 (ensure; D05-66).
	Acquire(ctx context.Context, holder domain.Command, limit time.Duration) (Lease, error)
	// Join entra na posse de quem segura a trava, pelo token (chamada aninhada; D05-73).
	Join(ctx context.Context, token LockToken) (Lease, error)
}

// Lease é a posse da trava.
type Lease interface {
	Token() LockToken
	Release() error
}

// LockToken é a posse passada ao processo filho. Opaco.
type LockToken string

// BusyError diz quem segura a trava ocupada.
type BusyError struct{ Holder domain.Command }

func (e *BusyError) Error() string
```

- O mecanismo é `flock(2)` num arquivo do diretório de estado (D05-67): o kernel solta a trava quando o processo morre, e a A18 passa sem limpeza de trava velha.
- O token é emitido quando a posse começa, vale só enquanto ela dura e é o que o `state` entrega ao filho (D05-73). O `Release` de uma posse obtida por `Join` não solta a trava do pai. O canal até o filho (ambiente lido pelo `cmd`, ou descritor herdado) e a implementação são do D12.

**Plataforma** (ADR 0009; D05-104; escolha 6). A porta `Platform` e o vocabulário `PlatformID` não entram no D06. O hello do D07 não usa plataforma: o `version` não depende dela, e o provider de teste só usa o `FS`. A porta nasce com o primeiro adaptador (D12 e D14), por ADR, com a área que ele usa; as sete áreas do ADR 0009 entram, cada uma, com o primeiro provider que a usa.

**Onde mora a detecção** (D05-65, D05-99; escolha 2). Não entra no D06; a forma fica fixada aqui porque o lint de plataforma do D06 depende dela. Cada adaptador tem a sua sonda, no próprio pacote, e o `cmd` as chama na composição:

```go
package wsl // e também linux e macos, em internal/platform/<nome>

// Probe diz se o host é desta plataforma: pelo GOOS e, no wsl, pela versão do
// kernel lida pela porta (D05-65), sem depender do interop do Windows.
func Probe(ro host.ReadFS, goos string) bool
```

- O `cmd` passa `runtime.GOOS` e o `ReadFS` real, pergunta às sondas numa ordem fixa (`wsl`, `linux`, `macos`) e monta o adaptador da primeira que diz sim. A ordem fica no `cmd`, porque o kernel do WSL também é Linux; um teste do `cmd` com o `FS` fake prova a ordem.
- O `cmd` não compara nome de plataforma nem tem arquivo por GOOS, e o lint de plataforma não ganha exceção: a comparação com o GOOS e o caminho do kernel ficam dentro de `internal/platform/`, onde o lint os aceita, e a leitura passa pela porta `ReadFS`, sem build constraint (D05-99).
- Não há pacote novo: os três pacotes já estão no `scripts/gate-packages.txt` e na tabela do ADR 0002. Cada sonda é testável com o `FS` fake do `testkit` nos três GOOS, num host só.
- O tipo que o construtor do adaptador devolve é a porta `Platform`, que entra com ela.

### `internal/provider`, raiz (cartão D06-PORTS)

Forma da opção B da escolha 1: a raiz de `provider` continua importando só `domain`, e o provider recebe as portas pelo construtor (ADR 0002, "dependências entram por construtor").

```go
package provider

// Descriptor é o que se sabe de um provider sem portas.
type Descriptor struct {
	Kind         domain.ResourceKind  // ADR 0001
	Removal      domain.Removal       // ADR 0010, regra 6
	Observations []domain.Observation // D05-36
}

// Observer observa um tipo de recurso. É tudo o que check e prod recebem
// (ADR 0003, itens 5 e 6): sem Apply, o ReadOnlyExecutor não aplica por tipo.
type Observer interface {
	Observe(ctx context.Context, r domain.Resource) (domain.State, error)
}

// Applier aplica ações a um tipo de recurso. Só o executor o chama (ADR 0003, item 2).
type Applier interface {
	Apply(ctx context.Context, a domain.Action) error
}
```

Cada pacote `internal/provider/<tipo>` (do M1 em diante) exporta três funções, e o registro guarda as três:

```go
func Describe() provider.Descriptor
func NewObserver(ro host.ReadPorts) provider.Observer
func NewApplier(rw host.Ports) provider.Applier
```

- `Describe` não recebe porta: o registro e o harness leem o tipo, a remoção e a declaração de observação sem montar nada.
- O `Observer` só existe a partir de `host.ReadPorts`, em todos os comandos, inclusive no `install` (D05-37). Quem tem o `Observer` não tem porta de escrita: a garantia é do tipo do construtor.
- No `install`, o executor monta os dois, o `Observer` com as portas de leitura e o `Applier` com as de escrita, e chama `Apply` só depois de `a.Validate()`.
- O `ReadExec` dado ao `NewObserver` é montado com o `Describe().Observations` do mesmo provider.

### Saída schema 1: `internal/ui/cli` (cartão D06-OUT)

```go
package cli

// Envelope é o documento do schema 1 (ADR 0006; D05-40, D05-41).
type Envelope struct {
	Schema  int             `json:"schema"`            // sempre 1
	Command string          `json:"command,omitempty"` // escolha 7; opcional no schema; o devstack sempre preenche
	Exit    domain.ExitCode `json:"exit"`
	Items   []Item          `json:"items"` // nunca null: sem itens é []
}

// Item é um item do schema 1.
type Item struct {
	ID     string            `json:"id"`
	State  domain.ItemState  `json:"state"`
	Label  string            `json:"label,omitempty"`
	Detail string            `json:"detail,omitempty"`
	Hint   string            `json:"hint,omitempty"`
	Data   map[string]string `json:"data,omitempty"`
}

// Output junta os eventos de um comando e escreve a saída.
type Output struct{ /* não exportado */ }

func NewText(w io.Writer, c domain.Command) *Output
func NewJSON(w io.Writer, c domain.Command) *Output
func (o *Output) Emit(e domain.Event)             // o mesmo tipo do emissor do app
func (o *Output) Close() (domain.ExitCode, error) // escreve o que falta; o código é domain.ExitFor dos itens
```

- **Campos** (D05-40): obrigatórios `schema`, `exit` e `items`; no item, `id` e `state`. `command` substitui o `script` do motor antigo e é opcional no schema, porque hooks e o `doctor` do projeto também emitem schema 1; o devstack sempre o preenche, com `string(c)` do `domain.Command` recebido por `NewText` ou `NewJSON`. No schema, `command` é texto sem `enum`, e `data` é um objeto de valores de texto (escolha 7). `scope` sai. O número é o 1, como definição nova (D05-41). `state` aceita os seis valores de `ItemStates()`, inclusive `unverified` (D05-49).
- **Mesmo fluxo** (ADR 0006, item 5): `NewText` e `NewJSON` recebem os mesmos eventos; os ids dos itens são os mesmos nos dois. O JSON é um documento só, escrito no `Close`, porque o `exit` depende de todos os itens.
- **Erro de escrita:** `Close` devolve o erro; o `cmd` o escreve no stderr e sai 2 (D05-51).
- **JSON Schema gerado** (D05-42): `docs/schema/output-1.schema.json`, gerado das structs `Envelope` e `Item` por reflexão, com a biblioteca padrão, num teste de `ui/cli`. O teste compara o gerado com o arquivo e falha na diferença; para regenerar, `go test ./internal/ui/cli -run TestSchema -update` (a flag é do teste). O `enum` de `state` sai de `domain.ItemStates()`. Não há dependência nova, pacote novo nem gerador fora do teste. O gate já roda `go test`, e a divergência o derruba (fonte única, ADR 0002).

### Caso de uso `version`: `internal/app` (cartão D06-CMD)

```go
package app

// BuildInfo é o que o cmd leu de runtime/debug.ReadBuildInfo (D05-102).
type BuildInfo struct {
	Known    bool   // falso se o binário não trouxe a informação de build
	Version  string // Main.Version do módulo
	Revision string // a configuração vcs.revision; vazia se o build não a trouxe
}

// Version emite o item do version (ADR 0006, item 8; D05-43).
func Version(b BuildInfo, emit func(domain.Event))
```

- O item é `{"id": "version", "state": "ok", "label": "devstack <Version>", "data": {"version": <Version>, "revision": <Revision>}}`. Sem revisão, a chave `revision` não aparece.
- Com `Known` falso, o item sai `unverified`, com o detalhe "build sem informação de versão", e o comando sai 2.
- O `app` não faz IO: recebe os dados e emite eventos.

### `cmd/devstack` (cartão D06-CMD)

```go
package main

func main()                                               // os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
func run(args []string, stdout, stderr io.Writer) domain.ExitCode
func buildInfo() app.BuildInfo                            // runtime/debug.ReadBuildInfo (D05-102)
func providers() []factory                                // o registro (D05-106); vazio no D06

// factory junta as três funções de um provider/* (escolha 1, opção B). Não exportado.
type factory struct {
	describe    func() provider.Descriptor
	newObserver func(host.ReadPorts) provider.Observer
	newApplier  func(host.Ports) provider.Applier
}
```

- **Comandos do D06:** `devstack version` (texto) e `devstack version --json` (schema 1 no stdout, stderr vazio). Sem argumento, com comando ou flag desconhecidos: a mensagem de uso vai para o stderr, nada vai para o stdout, e o código é 2 (D05-51). Pânico ou erro inesperado também sai 2.
- **Versão** (D05-102): `runtime/debug.ReadBuildInfo`, com a versão do módulo e o `vcs.revision`. Não há `-ldflags -X`: ele pediria uma variável de pacote mutável (AP-2).
- **Ambiente:** o `version` não lê nenhuma variável. O `cmd` continua o único lugar, com `config`, que lê ambiente (ADR 0002).
- **Registro** (D05-106): `providers()` é a lista única de providers. Quem compõe é o `cmd`, porque o `app` não pode importar `provider/*` e o `testkit` não importa nem `provider/*` nem `cmd` (ADR 0002). No D06 a lista é vazia: nenhum provider real existe antes do M1. O tipo exportado com que o `app` recebe os providers entra com o primeiro consumidor (D12), por ADR.
- **Teste de contrato** (`cmd/devstack/contract_test.go`): converte cada `factory` num `testkit.Case`, com o recurso de exemplo de uma tabela do teste indexada por tipo, e chama `testkit.Contract`. Provider registrado sem exemplo na tabela faz o teste falhar, antes do harness: sem exemplo, o harness não o exercitaria.

### `internal/testkit` (cartão D06-KIT)

```go
package testkit

// FS é o fake de host.FS, em memória.
type FS struct{ /* não exportado */ }

func NewFS() *FS
func (f *FS) Stat(path string) (fs.FileInfo, error)
func (f *FS) ReadFile(path string) ([]byte, error)
func (f *FS) WriteFile(path string, data []byte, perm fs.FileMode) error
func (f *FS) Remove(path string) error
func (f *FS) ReadOnly() host.ReadFS // de um tipo que não implementa host.FS

// Case é um provider registrado: as três funções do pacote dele e o recurso de
// exemplo que o harness cria e remove.
type Case struct {
	Describe    func() provider.Descriptor
	NewObserver func(ro host.ReadPorts) provider.Observer
	NewApplier  func(rw host.Ports) provider.Applier
	Sample      domain.Resource
}

// Contract roda o harness de contrato (ADRs 0001, 0003, 0010 e 0012; D05-35).
func Contract(t testing.TB, cases []Case, pending []domain.ResourceKind)

// FixtureCase é o provider de teste do hello do D07, do tipo KindFile: cria e
// remove o arquivo do caminho Spec["path"], com o conteúdo Spec["content"].
func FixtureCase() Case
```

O harness, para cada `Case`, com um `FS` novo e instâncias novas dos construtores a cada passo:
1. `Describe().Kind` válido e um `Case` por tipo; `Sample.Kind` igual a ele; tipo de `domain` sem `Case` e fora de `pending` falha; tipo em `pending` com `Case` falha, para a lista só encolher (D05-35; ver escolha 3);
2. `Describe().Removal` válido: o zero falha, e assim o provider sem remoção testada nem declaração (ADR 0010, regra 6);
3. cada `Observation` com `Program` não vazio, sem barra e fora da lista de programas recusados, e com `Limit > 0` (D05-68). A lista recusa os shells (`sh`, `bash`, `dash`, `zsh`, `fish`) e os programas que rodam outro programa (`env`, `sudo`, `doas`, `su`, `xargs`, `nohup`, `nice`, `timeout`, `stdbuf`, `busybox`): com eles, o resto livre depois do prefixo rodaria qualquer comando. A lista é do `testkit`; tirar um nome pede ADR;
4. `Observe` de `NewObserver(ro)`, com as `ReadPorts` dos fakes, deixa o fake igual. O `ReadExec` do D06 aplica a declaração com `domain.Match` (`ErrUndeclared` e `ErrOverLimit`) e não tem resposta para nenhum comando: todo comando declarado dá erro, porque nenhum provider do D06 observa por comando. Hoje o fake de `Exec` responde por roteiro (`testkit.NewExec`, [ADR 0026](0026-nucleo-do-m1.md), item 9);
5. `Apply` de `Action{Effect: EffectRead}` deixa o fake igual; `Apply` de `Action{Effect: EffectCreate}` muda o fake (toda ação que muda o fake declara outro efeito, ADR 0012). Depois do `create`, o harness tira uma cópia do fake; o `Observe` seguinte diz `Exists` e deixa o fake igual à cópia;
6. com `RemovalTested`, `Apply` de `Action{Effect: EffectDestructive}` volta o fake ao estado do começo, e o `Observe` seguinte diz `!Exists`.

**O harness hoje** (`internal/testkit`) faz mais que os seis passos: o `Case` tem `Prepare`, `Script` e `Repairs`; o host de mentira tem a `Platform` e coisas de outro projeto, que nenhuma fase pode mudar; e cada `Observe`, `create`, reparo e remoção se repete com uma falha posta em cada chamada à `Platform` e em cada comando, e o erro tem de voltar. A ação `read`, o `Prepare` e o `Break` ficam de fora dessa repetição. No passo 6, a volta ao começo compara os arquivos e a plataforma: pasta que o `create` fez pode ficar, e também o pacote, a travessia e as listas de pacotes atualizadas. O `service` continua a existir depois da remoção, que só para e desabilita (`TestRemocao`, `TestContratoRemocao`, `TestContratoErroEngolido`).

Os passos 4 a 6 provam o que os lints fecham: o harness vê só o que passa pelas portas, e a regra 6 (a lista de negação, o L-PORT e o L-CGO) recusa os caminhos até o host que os lints conhecem. O que sobra está no "O que cada lint deixa passar" do [ADR 0024](0024-analisador-proprio-do-gate.md): por exemplo `unsafe`, `reflect`, um pacote fora da lista que lê o host por dentro (`time.LoadLocation`, `mime.TypeByExtension`, `crypto/x509.SystemCertPool`) e uma função de leitura fora do L-PORT. Um provider que use um desses passa no harness sem passar pelas portas; a defesa é a revisão.

O `FixtureCase` passa no harness com o `FS` fake. A prova contra o FS real é o hello do D07, no container.

### `internal/state` (D05-103): só interface, sem código no D06

Nenhum arquivo de `internal/state` nasce no D06. A forma abaixo é a que o D12 implementa; o ADR do D12 a confirma ou a substitui. Ela usa a trava, que também é só texto no D06 ("Trava global", acima). O [ADR 0026](0026-nucleo-do-m1.md), item 6, a substitui: hoje há a `Store` e a `Session`.

```go
package state

// New recebe a raiz do estado, que o cmd lê de XDG_STATE_HOME (D05-61), as portas
// e o token do pai, vazio quando não há.
func New(root string, fsys host.FS, lock host.Lock, token host.LockToken) (Store, error)

// Store é o dono único do estado do host (ADR 0008).
type Store interface {
	// TryLock pega a trava global ou falha na hora (install, remove; D05-66).
	// Com token do pai, entra na posse dele por Join (D05-73).
	TryLock(ctx context.Context, c domain.Command) (host.Lease, error)
	// WaitLock espera a trava até limit, obrigatório e > 0 (ensure; D05-66).
	// Com token do pai, entra na posse dele por Join.
	WaitLock(ctx context.Context, c domain.Command, limit time.Duration) (host.Lease, error)
	// Begin e Done gravam cada ação antes e depois de aplicar (journal, ADR 0010).
	Begin(ctx context.Context, a domain.Action) (Entry, error)
	Done(ctx context.Context, e Entry, applyErr error) error
	// Origin diz se o recurso foi criado ou adotado (ADR 0008).
	Origin(ctx context.Context, r domain.Resource) (domain.Origin, error)
}
```

`Entry` e o vocabulário `domain.Origin` ("criado", "adotado") entram com o D12, não no D06.

### O que fica fora do D06

Cresce por ADR, com o primeiro consumidor:
- `Requirement` e `Plan` (ADR 0001): no D12, com `config`, `resolve` e `plan`.
- `Origin`, o estado de unidade (ADR 0002) e o journal: no D12.
- A porta `Clock`; `Call` com stdin, ambiente e pasta; a entrega de `Secret` por stdin ou arquivo 0600 (ADR 0004, item 4); a porta `Platform` e o `PlatformID` (escolha 6); o código da trava (escolha 8).
- Os outros valores de `Command`: um por caso de uso.
- As implementações: `host/real` (FS, `Exec` com grupo de processos e encerramento da árvore, `Lock` com `flock`), os adaptadores de plataforma e as sondas (D05-65), o executor e o `ReadOnlyExecutor`: D07 e D12. Não há tipo `ReadOnlyExecutor`: o papel dele é do `app.ReadDeps` ([ADR 0003](0003-efeitos-executor-so-leitura-e-sandbox.md), item 5). O resto existe ([ADRs 0026](0026-nucleo-do-m1.md), [0028](0028-plataforma-linux-e-providers-do-m1.md) e [0029](0029-plataforma-wsl.md)).
- O help gerado da CLI (ADR 0011): D12.

### Quem implementa

| Parte | Cartão |
|---|---|
| `domain`, menos o `Secret` | D06-DOM |
| `Secret` | D06-SEC |
| raiz de `host` e raiz de `provider` | D06-PORTS |
| `ui/cli` e o JSON Schema | D06-OUT |
| `testkit` e `cmd/devstack/contract_test.go` (integra depois do D06-CMD) | D06-KIT |
| `app` (version) e `cmd/devstack` | D06-CMD |
| analisador do gate ([ADR 0024](0024-analisador-proprio-do-gate.md)) e a regra 6: a lista no `depguard`, o L-PORT e o L-CGO (integra depois do D06-SEC, porque o L-SEC falha fechado sem o tipo `Secret`) | D06-LINT |

### Como entra

- Este ADR e o [ADR 0024](0024-analisador-proprio-do-gate.md) entram só pela branch `m0/d06`, como o primeiro commit dela, junto com:
  - as linhas que apontam para eles nas regras `architecture`, `providers`, `output` e `gate`;
  - `gatelint/**`, `go.mod` e `go.sum` no `paths:` da regra `gate`;
  - os ADRs 0023 e 0024 nas linhas dessas regras na tabela "Regras por contexto" do `CLAUDE.md`.

  Não chegam à `main` antes do PR da leva.
- O motivo é o R5 do verificador de governança ([ADR 0017](0017-governanca-protegida.md)). Para a mudança em `internal/domain/**`, na raiz de `host` e de `provider`, no `go.mod` e para o `.go` novo fora de `internal/` e `cmd/`, ele exige no mesmo PR um ADR novo acrescentado (`estrutura-sem-adr`) e a mudança de ao menos um `.claude/rules/*.md` (`estrutura-sem-regra`). Com os dois ADRs e as linhas das regras no primeiro commit, o PR do D06 cumpre os dois. Se os ADRs chegassem antes à `main`, o PR do D06 não acrescentaria ADR, e o R5 o recusaria.

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Este ADR no PR do D06 | R5 do verificador de governança (ADR 0017) | existe |
| Tabela de importação | `depguard` e `scripts/depguard_test.sh` (ADR 0002) | existe; com a opção B da escolha 1, nenhuma linha muda |
| Efeito só pelas portas (regra 6) | regra do `depguard` para `internal/provider/**` e `internal/platform/**`, com fixtures no `scripts/depguard_test.sh`: um provider de mentira que importa `os` e `os/exec` sai 1; um que importa `net/url` sai 0 | D06-LINT |
| Leitura do host sem porta e cgo (regra 6) | L-PORT e L-CGO do `gatelint`, com fixtures do `analysistest`: `filepath.WalkDir` num provider sai 1 e `filepath.Join` sai 0; `import "C"` em `internal/` sai 1 com cgo ligado e com cgo desligado; um `.s` e um `//go:linkname` em `internal/` saem 1 | D06-LINT |
| Pacotes do D06 | passo "pacotes permitidos" (`scripts/gate-packages.txt`) | existe; os pacotes do produto do D06 já estão na lista; o `gatelint` não está e entra com o D06-LINT ([ADR 0024](0024-analisador-proprio-do-gate.md), item 14) |
| Vocabulários, `ExitFor`, `Validate`, `Allows`, `Match` | testes de tabela de `domain` | D06-DOM |
| `Secret` mascarado; os métodos exportados são exatamente os da lista acima (sem `String`, `GoString` e `Error`) | teste unitário do tipo, com reflexão sobre o conjunto de métodos | D06-SEC |
| Porta de leitura sem escrita; `Observer` sem `Apply`; `ReadExec` recusa o não declarado e o limite acima do declarado; `Item` e `Event` sem `Secret` | testes de reflexão sobre os tipos, sem ler fonte (AP-11), e teste do `ReadExec` do `testkit` | D06-PORTS, D06-DOM, D06-KIT |
| Envelope e JSON Schema | golden do `version --json` e teste que regenera e compara o schema | D06-OUT |
| Harness de contrato | meta-testes do `testkit` com providers de mentira, um por passo que falha, inclusive o `!Exists` depois do `destructive` | D06-KIT |
| Provider registrado sem exemplo | teste de contrato do `cmd` | D06-KIT |
| `version` no binário real | teste que compila `./cmd/devstack` e roda o processo | D06-CMD |
| AP-2, AP-5, `Reveal` e plataforma | analisador do gate ([ADR 0024](0024-analisador-proprio-do-gate.md)) | D06-LINT |
| E2E | hello do D07: `devstack version --json` no container e na VM; o `FixtureCase` cria e remove o arquivo | D07 (N15) |

O D06 fecha pelo gate e pelo check `gate` `success` no SHA final do PR da leva. Se o hello do D07 falhar, o D06 reabre (N15).

## Consequências

- Os cartões do D06 rodam em paralelo sem inventar tipo: a assinatura que não cabe para o cartão e volta para este ADR.
- Mudar uma assinatura depois do D06 custa um ADR novo. É o congelamento do transversal que o escopo pede.
- A regra do código de saída fica num lugar só, pura, e serve também para a saída de hooks e do `doctor` do projeto quando o devstack as validar (M1 em diante).
- Um `Secret` não chega à saída por tipo: `Item` e `Event` não têm onde guardá-lo.
- O prefixo da declaração de observação deixa livre o que vem depois dele. Um prefixo mal escolhido (`sed -n` seguido de `-i`) muda o host; isso fica com a revisão do provider.
- O registro no `cmd` faz do `cmd` o único lugar que conhece todos os providers. Cada provider custa três funções exportadas (`Describe`, `NewObserver`, `NewApplier`).
- A forma da trava e do `state` fica escrita antes do D12, sem código: o D12 a confirma ou a substitui por ADR, sem interface sem uso no meio.

## Alternativas descartadas

- **Cada cartão escolhe a assinatura (N1):** é o AP-8; as ondas paralelas divergiriam.
- **Versão por `-ldflags -X` (D05-102):** pede variável de pacote mutável, que o lint do AP-2 recusa.
- **Regra do código em `ui/cli` ou em `app` (D05-105):** "a UI não tem regra", e no `app` ela não serviria à validação de hooks e do `doctor` do projeto.
- **Lista vazia sai 0 (D05-105):** um comando sem nenhum item verificado pareceria verde.
- **Registro no `app` ou no `testkit` (D05-106):** o `depguard` proíbe os dois de importar `provider/*`.
- **O mínimo do `state` no D06 (D05-103):** sem consumidor até o D12; o cartão D06-STATE sai da leva.
- **As sete áreas da `Platform` no D06 (D05-104):** sem consumidor; cada área viraria interface sem uso.
- **Limite padrão do `Exec` (D05-68):** um padrão global é fácil de esquecer e esconde o processo que trava.
- **Construtor obrigatório de `Action` (D05-38):** uma `Action` literal escaparia; o valor zero inválido não escapa.
- **`Reveal() string` (D05-97):** a `string` do Go não pode ser apagada e entra num `+` sem gesto explícito.
- **`Effect` de base inteira com `iota`:** o zero ficaria igual ao primeiro valor se alguém esquecesse a constante sentinela, e o texto no JSON e nas mensagens pediria uma tabela a mais. Pelo D05-100, os dois seriam vocabulário.
- **Detecção da plataforma comparando nomes no `cmd`, ou no `host/real`** (D05-65, D05-99): no `cmd`, o lint de plataforma precisaria de exceção; no `host/real`, a escolha do adaptador sairia de `internal/platform/`. O pacote raiz novo `internal/platform` continua como opção da escolha 2.
- **JSON Schema por biblioteca de terceiros ou por programa em `cmd/`:** dependência nova ou pacote novo, cada um com ADR; a reflexão da biblioteca padrão num teste basta para duas structs.

## Escolhas do operador (2026-12-15)

Os oito itens abaixo estavam em aberto. O operador escolheu a recomendação em todos em 2026-12-15 ("Aceitar todas"), e a Decisão já tem a forma escolhida. O texto de cada item fica como registro das opções e do custo de cada uma.


1. **Como o provider recebe as portas.** O D05-37, registrado no ADR 0003, diz que "a interface de provider entrega ao `Observe` só portas de leitura" em todos os comandos. A tabela do ADR 0002 e a regra `provider` do `.golangci.yml` dão à raiz de `provider` só `domain`.
   - **Opção A:** a raiz de `provider` importa `host`, e as portas vão em cada chamada: `Observer{Kind(); Observations(); Observe(ctx, ro host.ReadPorts, r)}`, `Provider{Observer; Removal(); Apply(ctx, rw host.Ports, a)}`, registro `[]provider.Provider`.
     - Custo: uma linha da tabela do ADR 0002, a regra `provider` do `.golangci.yml` (mais `internal/host$` no `allow`) e uma fixture do `scripts/depguard_test.sh`.
     - Contradiz o ADR 0002 ("dependências entram por construtor (`Exec`, `FS`, `Clock`, `Lock`, `Platform`)") e o ADR 0001 ("cada provider expõe `Observe()` e `Apply(action)`"), que mudam no aceite.
     - Risco: nada no tipo impede o `Apply` de guardar `rw` num campo que um `Observe` seguinte usa para escrever. Só o passo 5 do harness (a cópia do fake depois do `create`) pega isso, e só no caminho que o harness exercita.
     - Hoje o `golangci-lint` fixado recusa a importação. Medido num clone temporário, com uma interface da raiz de `provider` que recebe `host.ReadPorts`: `internal/provider/p.go:5:2: import '<módulo>/internal/host' is not allowed from list 'provider': fora da tabela de dependência entre pacotes (depguard)`.
   - **Opção B (recomendada; a da Decisão):** a raiz de `provider` continua só com `domain`. Cada `provider/*` exporta `Describe()`, `NewObserver(ro)` e `NewApplier(rw)`, e o registro guarda as três.
     - A versão anterior desta opção tinha um ciclo: o registro precisava de `Kind` e `Observations` antes de ter portas, e só o construtor, que pede portas, devolvia o provider. O `Describe()` sem porta o desfaz.
     - Custo: três funções exportadas por `provider/*` (trinta nos dez), o `factory` do `cmd` e o `Case` do `testkit` com funções em vez de uma interface. Nenhum ADR muda.
     - O D05-37 vale pelo tipo: quem tem o `Observer` não tem porta de escrita.
     - Risco: a declaração do `Describe()` não bater com o que o `Observer` roda. O `ReadExec` do harness é montado com o `Describe()` e recusa o resto.
   - Nas duas opções, quem impede o provider de contornar as portas com `os` ou `os/exec` é a regra 6, não a forma da interface.
   - Recomendação: B. Mantém a tabela do ADR 0002 e o texto dos ADRs 0001, 0002 e 0003, troca uma convenção por tipo e não tem o risco do campo guardado.
   - Sem a decisão, o D06-PORTS, o D06-CMD e o D06-KIT não começam; o D06-DOM, o SEC, o OUT, o LINT e o LIMITS não dependem dela.
2. **Onde mora a detecção.** O D05-65, registrado no ADR 0009, diz que "o `cmd` detecta o WSL pelo kernel" e que "a detecção entra com a escolha do adaptador no `cmd`"; o D05-99 recusa nome de plataforma fora de `internal/platform/` e só dá a exceção de build constraint a `internal/host/real`. Opções:
   - (a) **sondas por adaptador** (recomendada; a da Decisão): `Probe` em cada `internal/platform/{linux,wsl,macos}`, chamadas pelo `cmd` numa ordem fixa. Não há pacote novo, linha nova no `scripts/gate-packages.txt` nem regra nova no `depguard`, e a frase do ADR 0009 vale como está: o `cmd` escolhe, cada adaptador se reconhece. Custo: a ordem (`wsl` antes de `linux`) é conhecimento de plataforma no `cmd`, coberto por um teste do `cmd` com o `FS` fake; a sonda do `linux` também diz sim no WSL, e só a ordem os separa;
   - (b) pacote raiz novo `internal/platform`, com `Detect(ro host.ReadFS, goos string)`, chamado pelo `cmd`: a ordem fica dentro de `internal/platform/`. Custo: uma linha no `scripts/gate-packages.txt`, uma regra do `depguard`, uma linha na tabela do ADR 0002, as linhas contando nos 2.000 de `platform/*` (D05-30), e a frase do ADR 0009 lida como "o `cmd` chama a detecção";
   - (c) o `cmd` compara os nomes: pede ao lint uma exceção que o D05-99 não dá;
   - (d) no `host/real`, com arquivos por GOOS: põe a escolha do adaptador, que é conhecimento de plataforma, na implementação das portas.

   Não bloqueia o D06: o lint implementa o D05-99 como está, e as três opções (a), (b) e (d) cabem nele.
3. **Tipo ↔ provider com nenhum provider** (D05-35). O D05-35, registrado no ADR 0001, manda o harness comparar a lista de providers com a enumeração de tipos de `domain` e falhar na diferença. A enumeração tem os dez tipos do ADR 0001, e o registro do D06 é vazio; os dez providers só existem no M5. Comparar os dois falharia em todo marco até lá. Opções:
   - (a) a lista `pending` da Decisão, passada pelo teste de contrato do `cmd`, só encolhe: tipo pendente que ganha provider falha, até sair da lista. No D06 ela tem os dez. Custo: o D05-35, na Decisão do ADR 0001, ganha a exceção "salvo os tipos da lista `pending`", e o ADR 0001 muda no aceite; a lista pede revisão quando cresce, num `_test.go` que não é caminho de governança;
   - (b) a enumeração de `domain` cresce com cada provider, por ADR, e o `FixtureCase` usaria um tipo fora da enumeração. Custo: o ADR 0001 perde a tabela dos dez tipos como enumeração;
   - (c) a comparação só entra quando os dez existirem. Risco: o achado da revisão do escopo (`worker` sem provider) volta em silêncio até o M5.

   Recomendação: (a), com a emenda do D05-35 no ADR 0001.
4. **"Só interfaces" em `host`.** O ADR 0001 diz que `host` tem "só interfaces". As portas do D06 precisam de tipos de valor (`Call`, `Result`, `ReadPorts`, `Ports`) e de erros (`ErrNoLimit`, `ErrUndeclared`, `ErrOverLimit`, `ErrLimit`); a trava, no D12, traz `LockToken` e `BusyError`. Recomendação: ler "só interfaces" como "sem implementação nem IO", e o ADR 0001 passa a dizer isso no aceite. A alternativa, pôr esses tipos em `domain`, encheria `domain` de detalhe das portas.
5. **O hello prova a detecção?** Se o operador quiser que o `version --json` diga a plataforma detectada, para o hello provar a detecção no container (`linux`) e na VM (`wsl`), a porta `Platform`, as sondas e o `host/real` do `ReadFS` entram no D06, num cartão a mais, e o item do `version` ganha a chave `platform`. Isso também desfaz a recomendação do item 6. Recomendação: não; a detecção entra com o adaptador, no D12 e no D14.
6. **`Platform` e `PlatformID` no D06.** O D05-104, registrado no ADR 0009 ("Porta mínima no D06"), fez a porta nascer no D06 com o que o hello usa. O hello não usa nada dela: o `version` não depende de plataforma, e o provider de teste só usa o `FS`. Uma `Platform` só com `ID()` é porta sem consumidor (AP-7). E o `PlatformID` em `domain`, com os nomes `linux`, `wsl` e `macos`, contradiz o isolamento do ADR 0009 (nome de plataforma só em `internal/platform/`) e obriga a exceção de `domain` no L-PLAT ([ADR 0024](0024-analisador-proprio-do-gate.md), escolha 3). Opções:
   - (a) tirar a `Platform` e o `PlatformID` do D06 (recomendada; a da Decisão). A porta e o lugar do vocabulário de plataforma entram com o primeiro adaptador (D12 e D14), por ADR. **Reabre o D05-104**, decidido como "porta mínima no D06": o critério dele ("só com o que o hello usa") dá uma porta vazia, e (a) segue o critério e muda só o "no D06". Custo: a frase do D05-104 no ADR 0009 muda no aceite; a exceção de `domain` no 0024-3 some;
   - (b) manter o decidido: `Platform{ID()}` em `host` e `PlatformID` em `domain`. Custo: uma porta sem uso até o D12 e a exceção de `domain` no L-PLAT.

   Recomendação: (a).
7. **`command` e `data` no envelope.** O schema 1 é também a saída de hooks e do `doctor` do projeto (ADR 0005; o D05-40 deixou `command` opcional por isso). Com `Envelope.Command` do tipo `domain.Command`, vocabulário fechado (no D06, só `version`), o validador da saída de hook (M1) que decodificar em `Envelope` acharia `command` fora do vocabulário, e um `enum` no JSON Schema recusaria a saída do hook. `Data` é `map[string]string`: um hook que emite número, booleano ou objeto em `data` não cabe. Opções:
   - (a) `Command string` no `Envelope`, sem `enum` no schema, preenchido com `string(c)` pelo `ui/cli`; `Data` continua só com texto, e o schema 1 o diz (recomendada; a da Decisão). O D05-41 define o schema 1 agora; mudar `data` depois é schema 2. O motivo de manter `data` em texto é o ADR 0004, item 3: um `Secret` não cabe em `map[string]string`, e caberia num `map[string]any`, onde o L-SEC (a) não o vê. Custo: o hook converte número e booleano para texto;
   - (b) manter `domain.Command` no `Envelope` e criar no M1 um segundo tipo de envelope para os hooks: dois tipos Go para o mesmo schema, que podem divergir;
   - (c) `Data` como `map[string]any` ou `json.RawMessage`: o hook fica livre, e o `Secret` deixa de ser barrado pelo tipo.

   Recomendação: (a).
8. **Trava no D06.** `Lock`, `Lease`, `LockToken` e `BusyError` seriam código do D06 sem consumidor até o D12 (AP-7): o `state` não tem código no D06 (D05-103), e nada do hello trava. E o `Store.Lock(ctx, c)` do rascunho anterior não recebia o limite, embora o `ensure` espere com limite (D05-66). Opções:
   - (a) a trava sai do código do D06 e fica neste ADR só como texto, ao lado da interface do `state`, que depende dela; o `Store` troca o `Lock` por `TryLock(ctx, c)` e `WaitLock(ctx, c, limit)`, com o limite obrigatório (recomendada; a da Decisão). Custo: a forma só é conferida pelo compilador no D12;
   - (b) a porta entra em código no D06, com o `Store` corrigido do mesmo jeito. Custo: interface sem uso por um marco, e o D12 muda código em vez de texto se a forma não servir.

   Recomendação: (a).

## Em aberto

Nenhum item.
