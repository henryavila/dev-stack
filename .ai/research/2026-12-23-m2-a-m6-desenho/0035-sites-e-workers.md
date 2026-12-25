# 0035. Templates de site, workers, packs e worktrees

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Estende os ADRs [0028](0028-plataforma-linux-e-providers-do-m1.md), [0029](0029-plataforma-wsl.md) e [0032](0032-php-e-catalogo.md).
- **Origem:** escopo v2, D32; A2 completa e A13, itens 7 a 10. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Decisão

1. **Templates de site** saem do Go e vão para `catalog/sites/<nome>.conf`: `static`, `laravel` e `wordpress`. O `validate` aceita os nomes que o catálogo tem; o Go não conhece nenhum. A substituição é de uma lista fechada: `{{server_names}}`, `{{root}}`, `{{cert}}`, `{{key}}`, `{{socket}}`. Marca desconhecida é erro num teste que carrega todos.
   - `laravel`: tudo pelo `index.php`; só ele executa; `/.` negado, menos `/.well-known`.
   - `wordpress`: `try_files … /index.php?$args`; PHP negado em `uploads/`; `xmlrpc.php` negado.
   - Os modos de `https` do M1 (`redirect`, `both`, `off`) valem para todos, e entra o `proxy`: só a porta 80, sem certificado, para quando outro termina o TLS na frente. O PHP recebe `HTTPS` certo em cada modo.
   - O site ganha `php`, preenchido pela versão do projeto; site com template que usa `{{socket}}` sem seção `php` é erro.
2. **`[workers.<id>]`:**

   ```toml
   [workers.fila]
   cmd = "php artisan queue:work"
   needs = ["redis"]
   env = { APP_ROLE = "worker" }
   port = { env = "WORKER_PORT", client_env = "WORKER_CLIENT_PORT", default = 8081 }
   singleton = "host"

   [packs.laravel]
   use = ["horizon", "reverb", "schedule", "pulse", "vite"]
   ```

   - **`packs/<nome>.toml`** traz workers prontos e o isolamento; `use` escolhe quais. Um worker do projeto com o mesmo id vence campo a campo.
   - `cmd` é dividido em argumentos por aspas simples e duplas; `$`, `` ` ``, `|`, `;`, `&`, `<` e `>` fora de aspas são erro. Precisa de shell: escreva um script.
   - `needs` só cita `services` declarados. Serviço `demand` ou `manual` em `needs` de worker sobe para `boot`: o worker fica sempre de pé.
3. **Unit de usuário** `devstack-<projeto>[-<slug>]-<worker>.service`, em `~/.config/systemd/user`: `ExecStart` com `mise exec` por caminho absoluto, `WorkingDirectory`, `Environment` só com o que o TOML traz, `Restart=on-failure`, `RestartSec=5`, no máximo 5 quedas em 5 minutos, `WantedBy=default.target`. Segredo nunca entra na unit: o worker lê o `.env`.
   - `loginctl enable-linger` pelo `install`, uma vez.
   - `observa`: texto da unit, habilitada e ativa. Diferente: `rewrite`, que recarrega e reinicia. Só parada: `start`. Unit que caiu 5 vezes é `fail` com as últimas linhas **fora** da saída: o item diz o `journalctl` a rodar.
4. **Worktree.** Cada pasta registrada com o mesmo `project.id` e a mesma pasta git comum é um checkout.
   - **Principal** é a que tem a pasta `.git`; as outras são worktrees, com `slug` = nome da pasta em minúsculas, `[a-z0-9-]`, 30 letras; repetido ganha 4 letras do hash do caminho.
   - A worktree **só** tem workers, steps e cofre. Site, serviço e PHP são do principal, porque o domínio é um só.
   - `isolate` do pack diz o ambiente da worktree: `env = { HORIZON_PREFIX = "{slug}:", REDIS_PREFIX = "{slug}_" }`. O principal não recebe nada.
   - **`singleton = "host"`:** a unit só existe no checkout principal.
   - **Porta:** o principal usa `default`. A worktree recebe a primeira livre acima dele, guardada em `ports.json` no `state`, e não muda depois. `env` e `client_env` recebem o mesmo número em **todos** os workers do checkout: assim o servidor e o Vite concordam sem escrever no `.env`.
   - `project add` numa pasta que é worktree de um projeto registrado passa a contar (no M1, não tinha efeito).
5. **WSL parado:** com systemd e linger, a distro ainda é desligada quando o último terminal fecha. O adaptador `wsl` garante em `%UserProfile%\.wslconfig`, sem tocar no resto do arquivo, `instanceIdleTimeout=-1` em `[general]` e `vmIdleTimeout=-1` em `[wsl2]`, com cópia do arquivo anterior. Só vale depois de um `wsl --shutdown`: o item sai `action`, e **o devstack não o roda**. Chave já presente com outro valor não é mudada: `warn`.
   - **Este item só entra se for preciso:** o M3-35 roda a A2 completa sem ele no runner. Se passar, o M3-36 é dispensado.
6. **Porta `Platform`:** `UserUnit(ctx, name) (UnitState, error)`, `WriteUserUnit(ctx, name string, text []byte) error`, `RemoveUserUnit(ctx, name) error`, `EnableLinger(ctx) error`, `IdleShutdown(ctx) (IdleState, error)` e `DisableIdleShutdown(ctx) error`. No `linux`, os dois últimos respondem "não se aplica".

## Nomes exportados

```go
package domain
type SiteTemplate struct{ Name string; Text []byte }

package config
type Worker struct {
	ID        string
	Argv      []string
	Needs     []string
	Env       map[string]string
	Port      *WorkerPort
	Singleton bool
}
type WorkerPort struct{ Env, ClientEnv string; Default int }
type Pack struct{ Name string; Workers []Worker; Isolate map[string]string }
// Project ganha Workers []Worker e Isolate map[string]string; Catalog ganha Templates e Packs

package state
// Project ganha Slug string: "" é o checkout principal
func (s *Session) Port(project, slug, worker string, from int, free func(int) bool) (int, error)
func (s *Store) Ports() (map[string]int, error)

package host
type UnitState struct{ Exists, Enabled, Active, Failed bool; Text []byte }
type IdleState struct{ Applies, Disabled bool }

package worker // internal/provider/worker
func Describe() provider.Descriptor
func NewObserver(ro host.ReadPorts) provider.Observer
func NewApplier(rw host.Ports) provider.Applier

package resolve
type Checkout struct{ Slug string; Ports map[string]int }
func ForCheckout(reqs []domain.Requirement, c Checkout, isolate map[string]string) []domain.Requirement
```

- **`Spec` do worker:** `argv` (JSON de uma lista, para não dividir de novo por espaço), `dir`, `env.<NOME>`, `singleton`. Unit de usuário é comandada por `systemctl --user`, sem root.
- `ForCheckout` tira da worktree o que é só do principal, troca `{slug}` e põe as portas. Com `Slug` vazio só põe a porta padrão.

## Como é verificado

No container: `a3_sites` (os dois sites, 8.3 e 8.5, cada um na sua versão), `templates_php` (os dois templates nos quatro modos de `https`; `/.env` dá 403 ou 404), `workers_do_pack` (com uma aplicação Laravel mínima, instalada por step), `duas_worktrees` (prefixos diferentes no redis, `schedule` só uma vez, portas diferentes), `worker_cai`. No Windows: `a2_completa`, com 10 minutos sem terminal.

## Consequências

- Uma worktree não tem endereço `.test` próprio.
- A distro não desliga sozinha: consome memória até o `wsl --shutdown`.

## Alternativas descartadas

- **`flock` para o `schedule`:** duas units, uma parada sem explicação.
- **Escrever a porta no `.env`:** o `.env` é do cofre.
- **Um template por arquivo Go:** o gate recusa os nomes, e com razão.

## Em aberto

Nenhum item.
