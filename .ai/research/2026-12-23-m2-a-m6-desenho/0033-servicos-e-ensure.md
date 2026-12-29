# 0033. Serviços, bancos, `ensure` e parada por ociosidade

- **Status:** Proposto (2026-12-23)
- **Substitui:** o uso de polkit que o escopo (D31) e os ADRs 0005 e 0012 preveem: a permissão sai só por sudoers. A decisão do operador de 2026-12-22 (polkit testado no e2e do WSL, ADR 0012) fica sem objeto, e **o operador confirma isso ao abrir o M3**. Estende o [0028](0028-plataforma-linux-e-providers-do-m1.md).
- **Origem:** escopo v2, D31 e D33; A10 parte 2 e A13, itens 1 a 6; D05-46, D05-66, D05-72, D05-73. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Medido em 2026-12-23

- **O polkit não sobe no container do e2e** (`Failed to keep CAP_SYS_ADMIN`), como o D04 já tinha visto. Uma regra dele só teria prova no WSL.
- **Sudoers com o comando inteiro** funciona: o `start` exato passa sem senha; `stop` fora da regra, uma unit a mais no fim e outro comando pedem senha. O `=` precisa de `\=` no arquivo.
- `ALTER USER` pelo stdin do `mysql` faz a senha antiga parar de entrar na hora.
- `ss -Hxn` sem filtro mostra o cliente ligado ao socket do MySQL; o filtro `src` não mostra.
- `mongodb-org` 9.0 tem pacote para o 26.04; o 8.0 não tem o servidor.

## Decisão

1. **Definição do serviço** em `catalog/services/<id>.toml`; a tabela fechada do adaptador `linux` sai. `domain.ServiceDef{ID, Package, Unit, Repo, Release, Socket string; Port int; Client string; Extensions []string}` chega ao adaptador pelo construtor: `linux.New(p, defs)`.

   | id | pacote | origem | observação |
   |---|---|---|---|
   | `redis`, `nginx` | os do M1 | Ubuntu | |
   | `mysql` | `mysql-server` (8.4) | Ubuntu | |
   | `postgres` | `postgresql` (18) | Ubuntu | |
   | `mongod` | `mongodb-org` (9.0) | repositório `mongodb` | |
   | `mailpit` | binário v1.35.1, `mailpit-linux-amd64.tar.gz`, SHA-256 `f4c0d62fcb32faa9747037990dc7667a255224055c9ed482511448fd85e94e20` | release | unit do devstack, `DynamicUser=yes`, só em 127.0.0.1 |
   | `sshd` | `openssh-server` | Ubuntu | unit e configuração próprias, porta 2222, só chave; não toca no `sshd` da distro |

   Nenhum deles usa a palavra que o `NG-fleet` recusa em `.go`: os nomes ficam no catálogo. Se um literal for preciso, o cartão para; não se abre exceção.
2. **`[services.<id>]`** ganha: `start` (`boot`, `demand`, `manual`), `idle_stop` (minutos, mínimo 5, só com `demand`), `needed_when` (lista de `env:CHAVE=valor`; basta uma), `create` e `env`.

   ```toml
   [services.mysql]
   min = "8.0"
   start = "demand"
   idle_stop = 30
   needed_when = ["env:TELESCOPE_ENABLED=true"]
   create = [{ database = "env:DB_DATABASE", user = "env:DB_USERNAME", password = "env:DB_PASSWORD" }]
   env = { DB_HOST = "127.0.0.1" }
   ```

   - No `Spec`, `run` vale `started` (`boot`), `demand` ou `manual`. `started`: habilitado e ativo. `demand` e `manual`: instalado e **não** habilitado; estar de pé ou não é indiferente. `idle` leva os minutos.
   - União: `boot` > `demand` > `manual`; `idle_stop`, o maior. Pedido com `needed_when` falso não entra na união.
   - `create` só em `mysql` e `postgres`. O valor é sempre `env:CHAVE`: senha no TOML é erro.
3. **Banco** é o recurso `service/<id>:<banco>`. O `Spec` traz o caminho do `.env` e os nomes das chaves, **nunca o valor**.
   - **Serviço parado ou ausente** não pode ser erro de observação: numa máquina limpa ele impediria o `install` inteiro (ADR 0026, laço, passo 3), e um serviço `demand` está quase sempre parado. O `Apply` só termina bem depois de ter entrado com o usuário e a senha, e grava em `Data/service/applied.json` (0600) o HMAC-SHA-256 de banco, usuário e senha, com chave aleatória própria em `Data/service/hmac.key`. Parado, o `Observe` compara com ele: igual, atributos do pedido e `note` = "serviço parado; conferido na última aplicação"; registro diferente, `auth = "desconhecida"`, que leva a `rewrite`; sem registro, não existe.
   - De pé, tenta entrar com o usuário e a senha do `.env`. Entrou: atributos do pedido. Senha recusada: `auth = "recusada"`, que leva a `rewrite`. Usuário ou banco ausentes: não existe.
   - Aplica como administrador do banco, por root: `mysql` pelo socket e `runuser -u postgres -- psql`, com o SQL pelo stdin. Antes, sobe o serviço se está parado e o devolve ao estado em que estava.
   - Entra com arquivo de opções 0600 (`--defaults-extra-file`, `PGPASSFILE`), apagado sempre.
   - Nome de banco e de usuário casam `^[A-Za-z0-9_]{1,48}$`. Senha com NUL ou quebra de linha é recusada; `\` e `'` são escapados, com teste contra o banco real.
   - Remoção: nunca por padrão. É dado.
4. **`env`** escreve as chaves no `.env` do projeto, se ele existe, na linha em que estão ou no fim. Recurso `service/<id>:env:<projeto>`.
5. **Serviço único e versão:** o `Candidate` fora da interseção é erro que cita quem pediu o quê. A versão escolhida vai para `services.json` no `state` (`Session.PinService`, `Store.PinnedService`).
6. **Permissão do `ensure`:** o `install` grava `/etc/sudoers.d/devstack-services`, 0440, uma linha por serviço `demand` ou `manual` e por verbo (`start`, `stop`), com o usuário da máquina e **o comando inteiro**:

   ```
   <usuário> ALL=(root) NOPASSWD: /usr/bin/timeout --signal\=TERM --kill-after\=5s 60s /usr/bin/systemctl start mysql.service
   ```

   Antes de instalar, `visudo -cf` no temporário; reprovado, nada muda. O texto e o argv saem da **mesma função**, para nunca divergirem. `Call` ganha `Granted bool`: pula o `sudo -n true`, e uma saída diferente de 0 com `sudo:` no começo do stderr vira `ErrNoRoot`.
7. **`devstack ensure --service=<id> [--project] [--json]`:** serviço fora do `devstack.toml` do projeto é erro. De pé: `ok`. Parado: trava, sobe, espera a porta aceitar conexão até 30 s. Não instalado: `action`, "rode devstack install". O `ensure` não instala.
8. **Trava com espera e posse:** `Lock` ganha `Acquire(ctx, holder)`, que tenta a cada 100 ms até o prazo do contexto (o `ensure` usa 60 s), e `Join(token string) (Lease, error)`. O `install`, o `step run` e o `doctor --fix` criam 32 bytes aleatórios, gravam o SHA-256 no arquivo da trava e passam o valor ao filho em `DEVSTACK_LEASE`. `Join` só vale com a trava ocupada e o hash igual; terminada a operação, o hash sai. Não é segredo no sentido do ADR 0004: só vale para quem já roda como o mesmo usuário.
9. **Ociosidade:** o timer de usuário `devstack-idle.timer`, a cada 5 minutos, chama `devstack idle`, comando interno, fora da API pública. Para cada serviço `demand` com `idle_stop`, conta conexões estabelecidas na porta e no socket (`ss -Htn` e `ss -Hxn`, sem root). Alguma: grava a hora em `busy.json`. Nenhuma há mais de `idle_stop` minutos: para o serviço, com a trava. Trava ocupada: não faz nada. Erro ao contar é "ocupado": na dúvida, não para.
   - Na tabela de efeitos do ADR 0003, `idle` permite `read` e `rewrite`.
10. **Porta `Platform`:** `PrepareService(ctx, id) error` (põe o repositório apt do serviço, se há; sem ele a `Candidate` viria vazia e a faixa não poderia ser conferida antes de instalar), `WakeService(ctx, id) error` e `StopService(ctx, id) error` (o `start` e o `stop` **exatos** da regra de sudoers, com `Granted`; o `StartService` do M1 roda `enable --now`, que a regra não libera e que habilitaria um serviço `demand`), `Ready(ctx, id) (bool, error)`, `Connections(ctx, id) (int, error)`, `Grants(ctx) ([]byte, error)`, `AdminSQL(ctx, id string, sql domain.Secret) error`, `GrantServices(ctx, user string, ids []string) error` e `EnsureUserTimer(ctx, name string, everyMinutes int, argv []string) error`. `internal/platform/linux` e `internal/provider/service` entram na lista do `Reveal()`.

## Nomes exportados

Além dos da Decisão:

```go
package domain
type ServiceDef struct { // na forma do item 1, mais:
	Version, SHA256, URL string // só de Release; Candidate de um release é a Version
}
const SpecIdle = "idle"
const CommandEnsure = "ensure"
const CommandIdle = "idle" // fora da ajuda e de docs/cli.md

package host
Call.Granted bool
Lock.Acquire(ctx context.Context, holder domain.Command) (Lease, error)
Lock.Join(token string) (Lease, error)
Lease.Token() (string, error) // cria o token na primeira chamada e grava o hash

package state
func (s *Store) Wait(ctx context.Context, holder domain.Command) (*Session, error) // Lock com espera
func (s *Store) Join(ctx context.Context, token string) (*Session, error)
func (s *Session) Token() (string, error)
func (s *Session) PinService(id, version string) error
func (s *Store) PinnedService(id string) (version string, ok bool, err error)
func (s *Session) SetBusy(id string, at time.Time) error
func (s *Store) Busy(id string) (at time.Time, ok bool, err error)

package app
type EnsureInput struct{ Dir, Service, Lease string }
func Ensure(ctx context.Context, d Deps, in EnsureInput, emit func(domain.Event))
func Idle(ctx context.Context, d Deps, emit func(domain.Event))
```

`ReadDeps` ganha `Platform host.ReadPlatform`; `Deps`, `Platform host.Platform` e `Clock host.Clock`. `config.Catalog` ganha `Services []domain.ServiceDef`. O argv do sudoers sai de uma função não exportada de `internal/platform/linux`.

## Como é verificado

No `container-dono`: `servicos_respondem`, `banco_do_env`, `ensure_concorrente` (dez ao mesmo tempo), `conflito_de_versao`, `start_e_ociosidade` (relógio adiantado em `busy.json`, não espera de 30 minutos), `senha_rotacionada` (A10 parte 2), `sudoers_exato` (o usuário não sobe nem para outra unit), `ensure_aninhado`.

## Consequências

- O usuário da máquina sobe e para esses serviços sem senha. Só esses, só isso.
- Um cliente ligado e parado mantém o serviço de pé.

## Alternativas descartadas

- **Polkit:** prova só no WSL, um pacote a mais e uma regra em JavaScript para manter.
- **Sudoers com curinga:** `systemctl start *` sobe qualquer unit.
- **Ativação por socket:** o MySQL não aceita, e o proxy do systemd esconderia a origem da conexão.

## Em aberto

Nenhum item.
