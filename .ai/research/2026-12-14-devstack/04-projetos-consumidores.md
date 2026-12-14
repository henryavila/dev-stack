<!-- Pesquisa de 2026-12-14 para o plano da devstack: O que os projetos consumidores precisam declarar. Relatório de um agente de investigação, só leitura. Fonte das conclusões em ../../plans/2026-12-14-devstack-escopo.md e ../../plans/2026-12-14-devstack-postmortem-mesh.md. -->

# What the `.devstack` project config has to express, based on the real consumers

Read-only work. I modified no files and printed no secret values. I could not read `app-c/wp-config.php` (the permission check refused it), so the app-c DB details below come from its README.

## 1. app-a: what it needs from a dev machine today

**PHP 8.5** (`composer.json:7`). The `ext-*` entries cover fileinfo, intl, json, ldap, mbstring, mongodb ^2.4.1, pdo, pdo_sqlsrv, redis, simplexml and zip (`composer.json:8-18`). That list is incomplete:
- `config.platform` fakes `ext-intl`, `ext-pcntl` and `ext-posix` at 8.3.0 (`composer.json:372-375`), which hides the pcntl/posix that Horizon needs.
- CI also installs sockets, bcmath, gd, exif, pdo_sqlite, soap and iconv (`.github/workflows`).
- Services add their own extensions: pdo_mysql (mysql), mongodb (mongod), redis (redis).
- The runtime floor is `ext-mongodb` ≥ 2.5.2 (`machine/modules/runtime/ext-mongodb/module.env`).
- **Consequence:** "extensions = union of composer.json" (plan line 20) is not enough. The config needs an explicit list of extra extensions.

**Node:** `^22.22.2 || ^24.15.0 || >=26` (`package.json:6`). Today it is a NodeSource 22 step (`machine/modules/step/node`).

**Python:** a uv project in `tools/python` (needs lxml), plus apt `poppler-utils python3.12 python3.12-venv util-linux` (`machine/manifest/apt-packages.txt`).

**Services** (`machine/modules/service/*/module.env`):

| Service | Port | Start policy | Notes |
|---|---|---|---|
| redis | 6379 | boot | |
| mongod | 27017 | boot | floor 8.0; noble 8.0, resolute 9.0 |
| mysql | 3306 | demand, `IDLE_STOP=30` | only for Telescope/Pulse; `NEEDED_WHEN=env:TELESCOPE_ENABLED=true env:PULSE_ENABLED=true` |
| mailpit | 1025/8025 | boot | |
| nginx | 80/443 | boot | |
| php-fpm | — | one per version | |
| postgres | 5432 | optional | `NEEDED_WHEN=env:DB_CONNECTION=pgsql`; creates role/db from `PGSQL_DB_*` (dev-stack.md:404-407) |
| sshd | 2222 | LAN | this is a machine/profile concern, not app-a's |

The main DB is a remote SQL Server. Gotenberg is the production one on the LAN (dev-stack.md:613-630).

**Sites.** `app-a.test` plus `api.test`, `app-a.localhost`, `api.localhost`, root `public`, template `laravel`. app-a's tree also declares two other projects' sites:
- `site/app-b`: `~/code/app-b/public`, PHP 8.5.
- `site/app-c`: `~/code/app-c/site`, PHP 8.3, template `wordpress`.

**Workers** (user units, one per checkout, `*.service:10`):
- `horizon:listen`
- `reverb:start --port=${REVERB_SERVER_PORT}`
- `npm run dev.all`
- `schedule:work`: one per host, using a flock
- `pulse:work`

Worktree isolation: a checkout whose path contains `/.worktrees/` gets its own `HORIZON_PREFIX`/`REDIS_PREFIX` (dev-stack.md:133-139). This is Laravel-specific.

**Secrets** (`machine/modules/secret/*`), all `CLASS=team` except app-key:

| Item | Destination | Notes |
|---|---|---|
| kit-ia-kit | `dir:.` | PEM |
| composer-http-basic | global `~/.config/composer/auth.json` | outside the project |
| env-aws-dev, env-servico-x, env-sqlsrv-clone, env-sqlsrv-test | subsets of `.env` keys | |
| app-key | `.env` | `CLASS=generated` |

The plan (line 22) replaces all of this with the whole `.env` in the vault.

**One-off steps:**
- `.env` from `.env.example` plus `key:generate` (`step/app-env/step.sh`)
- `composer install`
- `npm ci --engine-strict`
- `uv sync --locked --project tools/python`
- Playwright Chromium, which needs the 26.04 platform override (APRENDIZADOS.md:49)
- kit-ia env (`scripts/install-kit-ia-local-kit.sh` + `ensure-kit-ia-local-env.sh`)
- `storage:link`, done by `doctor --fix`
- Migrations are not an install step. `migrate` starts MySQL by itself through `config/app-dev.php:22`.

**Windows side:** the CA goes into the Root store, the `.test` names (not `.localhost`) into the hosts block, and the LAN ports (2222) into the firewall (dev-stack.md:189-204). Plus `.wslconfig` (idle -1), the Windows Terminal profile with `--cd ~/code`, and the Start Menu shortcut. **The only part the project contributes is its hostnames.**

**Prod preflight:** `APP_RUNTIME_PHP=… machine/install.sh check --profile=prod` (`scripts/deploy.sh:85`). The `prod` profile only checks apt packages, uv, the mongod floor and the ext-mongodb floor. Prod runs on Forge (`php-fpm8.5`).

## 2. Other repos: which ones would consume devstack

| Repo | What it is | Consumer? |
|---|---|---|
| **app-b** | Same remote as app-a (`<org>/app-a`), branch `main`. Laravel 12, Nova, `php ^8.3`, CI on 8.3 with imagick. `DB_CONNECTION=sqlsrv` but **no `ext-pdo_sqlsrv` in composer.json**. Has Horizon/Pulse/Telescope. `auth.json` is **tracked in git**. | **Yes.** Its `.devstack/` would come from `main`. |
| **app-c** | WordPress, runtime in `site/`. PHP 8.3 (README:17,160); the audit recommends staying on 8.3. MySQL 8.0.45 holds the actual site DB, needs wp-cli, rsync and ssh to prod. Secrets: `wp-config.php` (root and `site/`), `config/ure-pro.env`, `config/*.secret.env` (gitignored). Uses `LOCAL_SITE_URL="http://app-c.test"` (`scripts/update-from-prod.sh:63`). | **Yes.** |
| app-t47 | Worktree of app-a (`.git` → `app-a/.git/worktrees/app-t47`); `app-a/.worktrees/ritual-time` is another. | No: these are checkouts of app-a, not projects. |
| app-t20bqa | A `.probe` file and a dangling symlink to `app-t31`. | No, it's junk. |
| app-d | Nuxt static site on Cloudflare Pages plus Python scripts, personal. | Marginal. At most node + uv; useful as a "project with no PHP" test. |
| app-e | Docs and docx Python scripts. | No. |
| flyenv-wsl | Being replaced: the FlyEnv GUI and API don't start services headless (APRENDIZADOS.md:7), and the Homebrew/zsh probe hacks (line 51). | No. Its lessons belong in the `wsl` platform adapter: unprivileged ports 80+, `instanceIdleTimeout=-1`, sparse VHD, absolute `wsl.exe` paths, and the Windows Terminal `--cd`. |

## 3. Conflicts across projects

- **PHP: real.** app-a is 8.5, app-c is 8.3, app-b is ambiguous (8.5 site, 8.3 in composer and CI). D21 is used from day one, with different extension sets per version (8.5 needs sqlsrv and mongodb; 8.3 needs mysqli and gd/imagick).
- **Node: not really.** One Node 24 satisfies app-a. App-b and app-d declare no engines; app-b CI uses 20.x as a hint only. D22 (one install per major version plus shims) could be deferred.
- **MySQL:** one instance is fine (floor 8.0). The conflict is the start policy: app-a wants demand with a 30-minute idle stop, app-c needs it up whenever `app-c.test` is used. The union rule needs to be max(boot > demand) or `needed_when` per site.
- **Redis/Horizon collision:** app-a and app-b both have `APP_NAME="App-A"` and both default the Horizon prefix to `{slug}:` (`config/horizon.php:63`). On the shared Redis their queues would collide.
- **Ports:** Vite picks a free port, Reverb 8080 is app-a only. No conflict.
- **Hostnames:** no collisions.
- **App-c's https:** devstack forces an http→https redirect, but app-c rewrites its DB URLs to `http://` (`update-from-prod.sh:63`). The result is a redirect loop or mixed content unless app-c switches to https or sites get an `https` option.

## 4. Proposed config format

The flat `project.env` plus a modules directory can't express lists of structured items (sites, workers, vault items, steps) without key-naming conventions or around 20 tiny directories (app-a has 16 secret/site/step directories today). The plan also removes the homemade YAML parser.

**Recommendation:**
- A single file, **`.devstack/devstack.toml`**, as what people write.
- The Go binary compiles it to the existing `module.env` tree under `~/.local/state/devstack/projects/<id>/`. That keeps the 34k lines of bash and its tests unchanged.
- **`.devstack/steps/*.sh`** is the only escape hatch. Each script implements `check`/`install`.

**Full example for app-a:**

```toml
schema = 1
[project]
id = "app-a"                       # registry key; NOT the git remote (app-b shares it)
devstack = ">=0.3,<0.4"           # dev range; exact pin lives in .devstack/devstack.lock

[php]
version = "8.5"
extensions_from = "composer.json"
extensions = ["pcntl","posix","sockets","bcmath","gd","exif","pdo_sqlite","sqlsrv"]
min_ext = { mongodb = "2.5.2" }

[node]
engines_from = "package.json"     # engine picks a major that satisfies it

[python]
uv_project = "tools/python"

apt = ["poppler-utils","util-linux"]

[services]
redis   = {}
mongod  = { min = "8.0" }
mailpit = { env = { MAIL_MAILER="smtp", MAIL_HOST="127.0.0.1", MAIL_PORT="1025", MAIL_ENCRYPTION="null" } }
mysql   = { min = "8.0", start = "demand", idle_stop = 30,
            needed_when = ["env:TELESCOPE_ENABLED=true","env:PULSE_ENABLED=true"] }
postgres = { optional = true, needed_when = ["env:DB_CONNECTION=pgsql"],
             create = { user="env:PGSQL_DB_USERNAME", password="env:PGSQL_DB_PASSWORD", db="env:PGSQL_DB_DATABASE", default="app-a" } }

[[sites]]
id = "app-a"
domain = "app-a.test"
aliases = ["api.test","app-a.localhost","api.localhost"]
root = "public"                   # relative to the main checkout
template = "laravel"

[worker_defaults]
isolate = { path_contains = "/.worktrees/", env = { HORIZON_PREFIX="{slug}:", REDIS_PREFIX="{slug}_" } }

[[workers]]
id = "horizon";  cmd = "php artisan horizon:listen"; needs = ["redis"]
[[workers]]
id = "reverb";   cmd = "php artisan reverb:start --host=0.0.0.0 --port=${REVERB_SERVER_PORT}"
port = { bind_env = "REVERB_SERVER_PORT", client_env = "REVERB_PORT", default = 8080, write_env_on_move = true }
[[workers]]
id = "vite";     cmd = "npm run dev.all"
[[workers]]
id = "schedule"; cmd = "php artisan schedule:work"; singleton = "host"; needs = ["redis"]
[[workers]]
id = "pulse";    cmd = "php artisan pulse:work"; needs = ["mysql","redis"]

[vault]
repo = "<org>/team-dev-secrets"
file = "team.age"
items = [
  { id="env",       kind="env-file", path=".env", example=".env.example" },
  { id="composer",  kind="json", path="~/.config/composer/auth.json", key="http-basic", scope="global" },
  { id="kit-ia-kit", kind="glob", path="<kit path>/*.pem" },
]

[[steps]]
id="composer";   after=["php","vault"]; check="test -f vendor/autoload.php";              run="composer install --no-interaction --prefer-dist"
[[steps]]
id="npm";        after=["node"];        check="test -f node_modules/.package-lock.json";  run="npm ci --engine-strict --no-audit --no-fund"
[[steps]]
id="python";     after=["python"];      run="uv sync --locked --project tools/python"
[[steps]]
id="app-key";    after=["composer"];    check="grep -q '^APP_KEY=base64:' .env";           run="php artisan key:generate --force"
[[steps]]
id="playwright"; after=["npm"];         script=".devstack/steps/playwright-chromium.sh"
[[steps]]
id="kit-ia-env";  after=["app-key"];     script=".devstack/steps/kit-ia-local-env.sh"; required=false
[[steps]]
id="storage-link"; after=["composer"];  check="test -L public/storage";                    run="php artisan storage:link"

[doctor]
command = "php artisan doctor --json"   # must emit devstack output schema 1

[profiles.prod]                          # `devstack check --profile=prod`
apt = ["poppler-utils","python3.12","python3.12-venv","util-linux"]
tools = ["uv","npm"]
php = { binary_env = "FORGE_PHP", min_ext = { mongodb = "2.5.2" } }
services = { mongod = { min = "8.0" } }
```

How it divides:
- **Declarative:** php, node, python, apt, services, sites, workers, vault, profiles.
- **Escape hatch:** `steps.run`/`script`. Rule: idempotent, no sudo, cwd is the checkout.
- **Engine-only knowledge:** templates `laravel`/`wordpress`/`static`, service catalog ids, vault kinds. Nothing named "app-a" stays in the engine.

**Short example for app-c:**

```toml
schema = 1
[project]
id = "app-c"
[php]
version = "8.3"
extensions = ["mysqli","curl","gd","imagick","intl","mbstring","xml","zip"]
tools = ["wp-cli","rsync","openssh-client"]
[services]
mysql = { min = "8.0", start = "boot" }
[[sites]]
id="app-c"; domain="app-c.test"; root="site"; template="wordpress"; https="redirect"   # requires https LOCAL_SITE_URL
[vault]
repo = "<team vault>"
items = [
  { id="wp-config", kind="file", path="site/wp-config.php" },
  { id="ure",       kind="file", path="config/ure-pro.env" },
  { id="secrets",   kind="glob", path="config/*.secret.env" },
]
[[steps]]
id="db-from-prod"; manual=true; run="./scripts/update-from-prod.sh --apply"   # needs a personal SSH key to prod
```

## 5. The contract between devstack and a project

**devstack reads:**
- `.devstack/devstack.toml`, `.devstack/devstack.lock`, `.devstack/steps/*`
- the files the config names: `composer.json`, `package.json`, `.env` (for `needed_when` and the `env:` references)

**devstack writes into the project:**
- only the vault destinations (`.env`, `site/wp-config.php`, …) and the outputs of steps
- `.env` keys only when declared: mailpit env, a Reverb port move (today these are implicit, dev-stack.md:150-154 and 596)
- ACLs on the site root (`setfacl`, dev-stack.md:494-503)

**Writes outside the project** (vault `scope="global"`: composer `auth.json`) need a merge-by-key rule and a check for two projects claiming the same key.

**State** goes to `~/.local/state/devstack`, never into the project. Today `storage/dev-stack/run.mode` is written inside the project.

**Pinning:**
- `devstack.lock` = tag + SHA + schema.
- Dev accepts the range declared in the `devstack` key under `[project]`.
- Prod requires an exact match.
- The engine refuses a schema it doesn't support.

**Prod:** `deploy.sh` would run a pinned fetch (tag + SHA verified) and then `devstack check --profile=prod --project . --php "$PHP_PATH" --json`. Only the check, no install, and the Go TUI is not needed on the server.

**Coupling that crosses the boundary today:**
1. app-a's app code calls engine paths:
   - `config/app-dev.php:22` (`machine/service/ensure.sh`)
   - `app/Helpers/EnsureServices/EnsureServiceRunner.php:63`
   - `app/Support/Doctor/ShellProvisionStepRunner.php:28-29,64` (`machine/install.sh install --only=<step>`)
   - the hint strings in `NginxDocumentRootCheck.php:43,71`, which still mention FlyEnv
   
   These need a stable public CLI (`devstack ensure --port=3306 --json`, `devstack step run <id>`) on PATH, not repo paths.
2. The engine calls back into the project (`machine/doctor.sh` → `php artisan doctor --json`). This becomes the declared `[doctor]` hook.
3. app-a declares other repos' sites (`site/app-b`, `site/app-c`). Each repo has to own its own.
4. Laravel-specific logic in the engine: the `/.worktrees/` prefix isolation, Reverb's two ports, the Mailpit `.env` writes, and postgres reading `PGSQL_DB_*`. All of these move into config fields.
5. Project identity: app-a and app-b share one remote, and worktrees are checkouts. **Identity = registered path + `project.id`.** Worktrees are worker instances only.
6. `machine/server/gotenberg`, the sshd/polkit setup and the Windows Terminal belong to app-a or the personal profile, not to project config.

## Questions the operator must answer

1. Should the config be TOML compiled by Go into `module.env` (my recommendation), or the plan's `project.env` plus modules dirs?
2. app-b: should its site run PHP 8.3 (composer and CI) or 8.5 (today's module)? And will `.devstack/` land on `main` before app-b is registered, or should we allow a local config for a repo without one?
3. App-c: can `LOCAL_SITE_URL` move to `https://app-c.test`, or do sites need `https=off`? Who owns app-c's vault, and does `wp-config.php` go into it?
4. Union rule for MySQL `start` when app-c (always on) and app-a (demand) are both registered?
5. Should app-b get its own `HORIZON_PREFIX`/`APP_NAME` to avoid colliding with app-a on the shared Redis, and does app-b run workers at all?
6. Is the PHP extension list explicit plus composer, or should devstack also read CI workflows? (Composer is missing pcntl, gd, sockets, and pdo_sqlsrv for app-b.)
7. Node: defer D22 (per-major Node plus shims) until a project really pins a different major?
8. Pinning: when projects pin different devstack ranges on one machine, who wins? Is prod pinned exactly and dev by range?
9. Should global writes from a project config (composer `auth.json`) be allowed, or should they move to the personal profile?
10. `auth.json` is tracked in git on app-b `main`. Rotate it and untrack it as part of the vault migration?
11. Should app-d (no PHP) be registered as the "Node/uv-only project" test case, or stay out?
