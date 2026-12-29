# 0032. Catálogo embutido, repositórios apt e provider `php`

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Estende os ADRs [0024](0024-analisador-proprio-do-gate.md), [0026](0026-nucleo-do-m1.md) e [0028](0028-plataforma-linux-e-providers-do-m1.md).
- **Origem:** escopo v2, D30 e A3. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Medido em 2026-12-23, no Ubuntu 26.04

- `https://packages.sury.org/php/`, suite `resolute`, tem do 8.0 ao 8.6, com `mongodb`, `redis`, `imagick` e também **`sqlsrv` e `pdo-sqlsrv`** para 8.3 a 8.6. O escopo dizia que o `sqlsrv` viria da Microsoft: não precisa mais. De lá só vem o `msodbcsql18`.
- 8.3 e 8.5 instalam lado a lado, com `php8.5 -m` mostrando `sqlsrv`, `pdo_sqlsrv` e `mongodb`.
- `mise link php@8.5 <pasta>` e um `mise.local.toml` com `[tools] php = "8.5"` bastam para `mise exec -- php`. O arquivo precisa de `mise trust`.

## Decisão

1. **`catalog/` e `packs/` embutidos no binário.** Cada pasta ganha um arquivo Go, `catalog/embed.go` e `packs/embed.go`, com `//go:embed` e `func Files() fs.FS`. Só `cmd/devstack` os importa e passa os bytes ao `config`. O L-AP2a ganha uma exceção: `var` de tipo `embed.FS` com `//go:embed`, só nesses dois pacotes. Os dois entram em `gate-packages.txt`. Constante gerada não serve: o texto de `packs/` traz nomes de framework, que o `NG-framework` recusa em `.go`.
2. **`config.Input` ganha `Catalog map[string][]byte`.** O `config` o lê com o mesmo rigor do `devstack.toml`: chave desconhecida é erro, e um teste carrega o catálogo inteiro.
3. **Repositório apt** em `catalog/repos/<id>.toml` (`uri`, `suite`, `components`, `fingerprint`) e `<id>.asc` (a chave pública, versionada). Nada é baixado para confiar: a chave vem no binário.

   | id | uri | chave (impressão digital) | de onde o cartão a copia |
   |---|---|---|---|
   | `sury` | `https://packages.sury.org/php/` | `15058500A0235D97F5D10063B188E2B695BD4743` | `https://packages.sury.org/php/apt.gpg` |
   | `mongodb` | `https://repo.mongodb.org/apt/ubuntu`, suite `resolute/mongodb-org/9.0`, `multiverse` | `B3B42B6C39E5CDDEC0A27E3CF366D55B602E502D` | `https://pgp.mongodb.com/server-9.asc` |
   | `microsoft` | `https://packages.microsoft.com/ubuntu/26.04/prod`, suite `resolute` | `AA86F75E427A19DD33346403EE4D7792F748182B` | `https://packages.microsoft.com/keys/microsoft-2025.asc` |

   O adaptador grava `/usr/share/keyrings/devstack-<id>.asc` e `/etc/apt/sources.list.d/devstack-<id>.sources`, com `Signed-By`. O e2e confere a impressão digital com `gpg --show-keys`.
4. **Fontes:** `composer.json` entra: `require.php` e `require.ext-*`. A versão é a **maior** de `catalog/php.toml` que cabe na faixa (`versions = ["8.2","8.3","8.4","8.5","8.6"]`). `^8.3` dá 8.6, e o `validate` avisa que mais de uma cabe. O `config.platform` do Composer é ignorado.
5. **Seção `php`:**

   ```toml
   [php]
   version = "8.5"
   extensions = ["pcntl", "sqlsrv"]
   min_ext = { mongodb = "2.5.2" }
   accept_eula = ["msodbcsql18"]
   ```

   - **Extensão → pacote** em `catalog/php.toml`: o padrão é `php<v>-<ext>`; a tabela traz as que vêm no `common`/`cli` (sem pacote próprio) e as de nome diferente (`pdo_mysql` e `mysqli` → `mysql`, `pdo_sqlite` → `sqlite3`, `pdo_sqlsrv` → `pdo-sqlsrv`).
   - `sqlsrv` e `pdo_sqlsrv` pedem o `msodbcsql18`, que tem licença própria. **O devstack não a aceita por ninguém:** sem `accept_eula`, o item é `action` com o endereço da licença.
   - `binary_env` é "ainda não suportado nesta versão" até o M4.
6. **Recurso `php/<v>`,** com `extensions` (conjunto, ordenado, separado por espaço), `min_ext.<nome>` e `run`. O `resolve` ganha a regra: valores de `extensions` se unem; `min_ext.*` fica com o maior. Extensões exigidas por serviço (`pdo_mysql`, `mongodb`, `redis`) entram na versão do projeto que pede o serviço.
7. **FPM:** um pool `devstack` por versão, em `/etc/php/<v>/fpm/pool.d/devstack.conf`: processo com o **usuário da máquina**, `listen = /run/php/devstack-<v>.sock`, dono do socket `www-data`, 0660, `pm = ondemand`, no máximo 10 filhos. Com o usuário da máquina não há ACL em `storage/`. O pool `www` da distro fica como está.
8. **Linha de comando:** `Data/php/<v>/bin/{php,phpize,php-config,php-fpm}` são atalhos para os binários da Sury (scripts de uma linha com `exec`: a porta `FS` não cria link), e `mise link php@<v>` aponta para a pasta. O devstack não mexe no `update-alternatives`.
   - **Quem instala o mise:** no M1 ele entra junto com o `tool/node`, e um projeto só com PHP ficaria sem ele. Passa a existir o recurso `tool/mise` (binário e bloco do shell, `Spec` vazio), que o `config` pede sempre que há `runtimes`, `php`, `steps` ou `workers`. Na ordem por ID, `mise` vem antes de `node`, `python` e `uv`.
9. **Bloco no `mise.local.toml`** do projeto, com marcas `# devstack:begin` e `# devstack:end`, só quando a versão vem de fonte que o mise não lê. `[tools]` com outro `php` fora do bloco é erro; `[tools]` sem `php` é item `action` com a linha a acrescentar, porque o TOML não aceita a tabela duas vezes. O arquivo tem de estar ignorado pelo git; senão, item `action`. Depois, `mise trust <arquivo>`.
10. **Porta `Platform`,** métodos novos: `Repo(ctx, domain.Repo) (bool, error)`, `AddRepo(ctx, domain.Repo) error`, `PHP(ctx, version string) (PHPState, error)`, `ApplyPHP(ctx, PHPSpec) error`, `PHPBin(version string) string` e `PHPSocket(version string) string`. `PHPState{Installed, Active bool; Version string; Extensions map[string]string}`; `PHPSpec{Version string; Packages, Extensions []string; User string}`. `ApplyPHP` instala, grava o pool, roda `phpenmod` e `php-fpm<v> -t` antes de reiniciar; reprovado, repõe o pool.
11. **Composer:** recurso `tool/composer`, versão 2.11.4, SHA-256 `564e8ef1c09f08d3e3244b652e61379ee5153a8ea014debce0490ac9f81ec8de`, em `Data/bin/composer`. Entra quando há `composer.json` e PHP. O driver "release com SHA" do provider `tool` nasce aqui, com a entrada em `catalog/tools/composer.toml`.
    - **O SHA-256 do catálogo é o do arquivo baixado**, que pode ser um pacote. Para observar, o `Apply` grava `Data/tools/<id>.json` com a versão e o SHA-256 do binário instalado; o `Observe` compara a versão com a do catálogo e o binário com o registro.
    - **`run = false`** no TOML dispensa o `--version`. O composer usa: `tool` vem antes de `php` na ordem, e um `.phar` não roda sem PHP.
12. **`runtimes`** aceita também `python` e `uv`, pelo mise.
13. **Tetos:** o cartão M3-01 mede cada pacote no fim do M2 e regrava `ceilings.tsv`: teto = linhas de hoje mais o orçamento abaixo, sem passar de 15.000 no total (decisão 19, que não muda).

   | Pacote | Orçamento do M3 ao M5 |
   |---|---|
   | `domain` 150 · `config` 900 · `resolve` 150 · `plan` 100 · `state` 350 · `host` 150 · `host/real` 200 | núcleo |
   | `provider/*` 2.200, cada um ≤ 700 · `platform/*` 1.200 · `app` 900 · `ui` 100 · `gatelint` 60 | o resto |

   Se a soma passar de 15.000, o condutor para: cortar funcionalidade ou subir o limite é do operador.

## Nomes exportados

```go
package catalog // e o mesmo em package packs
func Files() fs.FS

package domain
type Repo struct{ ID, URI, Suite, Components, Fingerprint string; Key []byte }
type ToolDef struct {
	ID, Driver, Version       string // Driver: "release" aqui; "apt", "git" e "npm" no ADR 0039
	URL, SHA256, Bin, Archive string // Archive: "", "tar.gz" ou "zip"; Bin: caminho dentro do pacote
	Package, Link, Commit, Dir string // ADR 0039
	Run                       bool   // falso dispensa o --version
}

package config
type Catalog struct {
	Repos []domain.Repo
	Tools []domain.ToolDef
	PHP   PHPCatalog
}
type PHPCatalog struct {
	Versions []string
	Packages map[string]string // extensão -> sufixo do pacote; "" é "já vem"
}
func LoadCatalog(files map[string][]byte) (Catalog, []Problem)

package php // internal/provider/php
func Describe(versions []string) provider.Descriptor // os programas php<v> dependem do catálogo
func NewObserver(ro host.ReadPorts, c Config) provider.Observer
func NewApplier(rw host.Ports, c Config) provider.Applier
type Config struct{ Packages map[string]string; User string }

package tool // muda o do M1
func Describe(defs []domain.ToolDef) provider.Descriptor
func NewObserver(ro host.ReadPorts, defs []domain.ToolDef) provider.Observer
func NewApplier(rw host.Ports, defs []domain.ToolDef) provider.Applier
```

- `config` não importa `provider`: o `cmd` chama `LoadCatalog` e passa os pedaços por closure na `factory`.
- `Observation.Program` não aceita barra. O que mora em `Data/bin` é chamado pelo nome, e o `cmd` põe `Data/bin` na frente do `PATH` base do `Exec`.

## Como é verificado

`dois_php` (A3) no `container-dono`: 8.3 e 8.5 pelos `composer.json`, cada socket responde com a sua versão, `php -v` muda com a pasta num shell novo, `^8.3` dá 8.6 com aviso. Os sites dos dois fecham a A3 com os templates, na `m3/d32` (ADR 0035). `php_upgrade`: extensão desativada e FPM parado aparecem no `check`, e o `install` conserta.

## Consequências

- A versão menor nova da Sury só entra com release do devstack, que muda `catalog/php.toml`.
- Chave de repositório trocada pelo dono também pede release.
- Todo projeto da mesma versão recebe a união das extensões.

## Alternativas descartadas

- **PHP do Ubuntu:** só há 8.5, e a A3 pede 8.3.
- **PHP pelo mise:** compila do fonte.
- **Pool com `www-data`:** pede ACL em cada pasta que o projeto grava.

## Em aberto

Nenhum item.
