<!-- Pesquisa de 2026-12-14 para o plano da devstack: Auditoria do machine/ do App-A para a extração. Relatório de um agente de investigação, só leitura. Fonte das conclusões em ../../plans/2026-12-14-devstack-escopo.md e ../../plans/2026-12-14-devstack-postmortem-mesh.md. -->

# machine/ extraction audit (read-only)

All paths below are relative to `~/code/app-a/machine`.

## 1. Architecture map

**Size.** About 21.0k lines of non-test bash (5.2k of it in `modules/`), 18.6k lines of bash tests, 366 lines of PowerShell and 5.1k lines of Go (about 1.6k of it tests). `README.md` is 55 KB.

| Area | Files (LOC) | Purpose |
|---|---|---|
| `lib/` core | `module.sh` 1333, `output.sh` 181, `json.sh` 48, `common.sh` 50, `sudo.sh` 48, `apt.sh` 36, `systemd.sh` 14, `manifest.sh` 21 | Reads modules without executing them (no `source`), validates per type, rejects unknown keys, topo-sorts on `DEPENDS`, keeps enabled state, emits the JSON contract, sudo in a TTY. |
| `lib/` domain | `service.sh` 717, `local-ca.sh` 553, `worker.sh` 521, `secrets.sh` 454, `expose*.sh` 940, `php.sh` 150, `dotenv.sh` 115, `fpm.sh` 87, `node.sh` 23 | Service layer (boot/demand/manual, polkit, idle). CA via mkcert. Workers, team secrets, expose, PHP derivation. |
| Entry points | `install.sh` 299, `doctor.sh` 1496, `bootstrap.sh` 129, `bin/app-cli` 383 | `install\|check\|dry-run --profile=dev\|prod --only --skip`. The doctor aggregates everything. The shim falls back to a text mode. |
| Generic scripts | `service/` (8 scripts), `site/sync.sh` 1600 + `health.sh` 362 + 3 templates, `module/{list,enable,disable,validate}`, `ssh/` (5), `platform/run.sh`, `expose/` (4), `worker/{up,down}`, `secrets/` (7), `system/{apt-packages,runtime-binaries,runtime-versions}` | |
| `modules/` | 8 types, about 60 modules | |
| `server/gotenberg` | about 1.9k | Production only, App-A-specific. Sources `../../lib/common.sh` (`gotenberg.sh:21`). |
| `tui/` | Bubble Tea v2. `model.go` 1037, `view.go` 512, `runner.go` 327, themegen 590 | Hard-codes the `machine/...` script paths (`actions.go:10-28`). |

**Module contract** (`lib/module.sh`):
- There are **8 types** in code (`:65`): service, site, php-ext, runtime, step, expose, secret, platform. "worker" is not a type: workers are `service` modules with `KIND=user`. The plan's "nine" is wrong.
- Common keys: `ID LABEL TYPE PROFILES OPTIONAL DEPENDS PLATFORMS`. Each type adds its own keys (`:80-105`).
- Hooks are detected by file name (`:842`): `check.sh install.sh step.sh health.sh actions.sh runtime.sh repo.sh stop.sh platform.sh`.
- Defaults: `PROFILES=dev`, `PLATFORMS='wsl linux'`, `START=boot`.
- State lives in `~/.config/app-a/modules` (`:656`).
- There is **one module root only**: `MACHINE_MODULES_DIR` or `$REPO/machine/modules` (`:53`).

**Output contract** (`lib/output.sh:97`):
- JSON: `{"schema":1,"script","scope","exit","items":[{id,state:ok|fail|warn|skip|action,label,detail,hint,data}]}`.
- Exit codes: 0 ok, 1 failed, 2 needs the user.
- Common flags: `--json`, `--scope=dev|prod`.
- `M_ITEM_SINK` is a NUL-delimited side channel the doctor uses to collect hook items.

## 2. Coupling audit

Key: **a** = rename only, **b** = moves to the project's `.devstack/`, **c** = needs a new abstraction.

### Structural blockers (these matter most)

| # | Where | What | Class |
|---|---|---|---|
| S1 | 63 files: `REPO_ROOT="$SCRIPT_DIR/../.."` then `source "$REPO_ROOT/machine/lib/common.sh"`; `lib/module.sh:12`; `bin/app-cli:18,92-107`; `doctor.sh:43,120-125`; `tui/actions.go:10-28`; 32 of 34 test suites use `git rev-parse --show-toplevel` + `$ROOT/machine` | The engine root and the project root are the same directory. | **c** (engine root vs project registry) |
| S2 | `lib/module.sh:53,60`; `install.sh:33` | A single module root, so no catalog + per-project overlay. | **c** |
| S3 | `PROVISION_ROOT`/`REPO_ROOT` plus `.env`: `service/ensure.sh:30-35`, `lib/dotenv.sh`, `secrets/compose-env.sh:16-17`, `modules/service/{mysql,postgres,redis}/install.sh`, `steps/{app-env,npm-packages,composer-packages,python-packages}` | Exactly one project's `.env`, `composer.json`, `package.json` and `tools/python`. | **c** |
| S4 | `lib/php.sh:43` | Extensions come from the single `$REPO/composer.json`. | **c** (per-project, per-version union) |
| S5 | `lib/php.sh:36-37` | The CLI default PHP is `m_module_get site/app-a PHP`. | **c** (shims) |
| S6 | `lib/module.sh:562` | `TARGETS` enum is `app-a api`, App-A's deploy targets. `modules/runtime/mongod` has `TARGETS=app-a`. `system/runtime-versions.sh:49` uses `APP_DEPLOY_TARGET`. | **b/c** |

### Laravel/App-A logic inside "generic" scripts

| Where | What | Class |
|---|---|---|
| `lib/worker.sh:212-360,409-510`; `worker/up.sh:51,91-130` (`app_${slug}_horizon:` at :105) | Hard-codes `service/reverb`, `service/schedule`, the `REVERB_*`/`VITE_REVERB_PORT`/`HORIZON_PREFIX`/`REDIS_PREFIX` keys, and a one-`schedule:work`-per-host claim. | **c** (worker hooks: port-env keys, host singleton) |
| `lib/expose.sh`, `lib/expose-ngrok.sh:39,94`, `expose/up.sh:52,84-89` | `artisan serve`, the App-A-only `php artisan serve:ngrok`, the Vite `public/hot` stash, `public/build`. | **c/b** (Laravel pack) |
| `doctor.sh:386-470` | Runs `php artisan doctor --json` and needs `vendor/` and `artisan`. | **c** (project doctor hook) |
| `doctor.sh:794-975` | Global and project Composer `auth.json`. | b/c |
| `doctor.sh:84,542,690,877,1346,1450` | "Forge Recipe / scripts/deploy.sh" hints. | b |
| `system/apt-packages.sh:8,69-166`; `manifest/apt-packages.txt` | `pdftotext`, `python3.12`, "uv for the forge user". | **b** |
| `modules/service/mysql/install.sh:39-162`; `mysql/module.env` `NEEDED_WHEN=env:TELESCOPE_ENABLED… PULSE_ENABLED` | Creates the telescope and pulse databases and users. | **b** (DB provisioning from the project) |
| `modules/service/postgres/install.sh:54-184` | Defaults are `app/app/app`. | a/b |
| `lib/node.sh:5-19`; `steps/toolchains/step.sh:19` | App-A's `package.json` engines range, hard-coded. | **c** (read engines per project) |
| `lib/secrets.sh:11` | `M_SECRET_REPO='<org>/team-dev-secrets'`. | **b** |
| `secrets/kit-ia.sh`; `modules/secret/kit-ia-kit`; `steps/kit-ia-local-env/step.sh:17-18` | The last calls `$PROVISION_ROOT/scripts/install-kit-ia-local-kit.sh`. | **b** |
| `modules/secret/env-*`, `app-key`, `composer-http-basic` | | b |
| `modules/site/{app-a,app-b,app-c}`; `modules/service/{horizon,reverb,pulse,schedule,vite}` + `app-a-*@.service` | | **b** (the units become generic Laravel templates) |
| `modules/step/shell-env/shell.sh:8-15,26-43` | `art`, `cup`, `migrate`, `pu` aliases; Playwright override. | b |
| `modules/step/python-packages` | `tools/python`. | b |
| `modules/runtime/{mongod,ext-mongodb}` | App-A's floors. | b |

### Rename only (a)

- 138 distinct `APP_*` variables across 91 files.
- Paths `~/.local/share/app-a`, `~/.local/state/app-a` (also inside every `*@.service`), `~/.config/app-a`, `/etc/app-a/polkit-services.sha256` (`lib/service.sh:119`), `/etc/ssh/app-a` and `app-sshd` (`modules/service/sshd/install.sh:11,43-45`).
- `AppWindowsSync`, `app-sites`, `app-root-ca` (`modules/platform/wsl/platform.sh:25,82,274`; `windows-sync.ps1:35,50`). Renaming these orphans the scheduled task, CA and hosts block on existing machines, so it needs a migration.
- The "App-A Dev" shortcut (`platform.sh:534-562`; `tui/view.go:55,99`).
- `app-cli` and `app-tui`.
- Go module `github.com/<org>/app-a/machine/tui` (`go.mod:1`).
- The "App-A site" headers in `site/templates/*.conf`.

### Theme (c)

`tui/themegen/main.go:57` reads `resources/css/*/tokens.css` from the App-A DS, and `theme_gen.go` is generated from it. Drop themegen and keep a static palette.

## 3. Production coupling

- **The call.** `scripts/deploy.sh:85` runs `APP_RUNTIME_PHP="$PHP_PATH" bash machine/install.sh check --profile=prod`.
- **What it checks.** The prod steps are `ubuntu-packages`, `uv` and `runtime-versions`. Every piece of data there is App-A's: poppler/pdftotext, python3.12, uv, mongod ≥ 8.0, ext-mongodb ≥ 2.5.2, `TARGETS app-a|api`.
- **App-A's PHP also calls into `machine/`:**
  - `app/Support/Doctor/ShellProvisionStepRunner.php:28-64` runs `install.sh --only=<step>` and reads `modules/step/<id>/step.sh`.
  - `config/app-dev.php:22` with `EnsureServiceRunner.php:63` runs `machine/service/ensure.sh` from a `CommandStarting` listener in local.
  - `DoctorCommand.php:26,90` emits schema 1 for `doctor.sh`.
  - `NginxDocumentRootCheck.php:43,71` hints at `site/sync.sh`.
  - `scripts/tests/test-deploy.sh:113-166` stubs `machine/install.sh`.
  - `server/gotenberg` sources `lib/common.sh`.

**What breaks if `machine/` becomes a pinned external dependency:**
1. **New network dependency at deploy.** The preflight must fetch devstack at the pinned SHA, or it has to be vendored.
2. **Prod needs a non-registry mode.** Prod modules must come from `app-a/.devstack`, and a Forge server has no `project add` registry. devstack needs something like `--project=<dir>`.
3. **Product contradiction.** A public tool for dev machines becomes a production gate, with `--profile=prod` and Forge concepts inside it.
4. **Schema 1 becomes a cross-repo API** between the PHP doctor and devstack. It has to be versioned.
5. **PATH resolution.** `ensure.sh` and the doctor fix runner need devstack resolvable on PATH, including from PHP.
6. **Gotenberg** loses `common.sh`.

**My recommendation:** keep the prod preflight in App-A. `system/*.sh` is about 1k lines plus a small `lib`. Use devstack only on dev machines.

## 4. Tests

- **Size.** 34 `*.test.sh` suites, 18.6k lines, about 3,478 assertions, on a hand-rolled harness: `pass`/`fail`/`assert_eq`/`assert_json`, with JSON checked by `python3 -I`.
- **Isolation.** Fake `sudo`, `systemctl`, `apt-get`, `curl` and `ss` sit first on PATH, with a scratch HOME.
- **Runner.** `tests/run.sh` loops over the suites, caps each at 600 s, fails on any "command not found", and then runs `go test`.
- **Go.** 54 test functions, golden files (`tui/testdata/*.golden`), and a gate test proving the TUI names no module.
- **Not in CI.** No workflow references `machine/tests`, and `ci.yml:54-60` turns shellcheck off. That contradicts the plan's own contract.
- **Fakes only.** Plan 12-09, Progress section: "nenhum critério A1–A14 provado numa distro real" (no acceptance criterion proven on a real distro).
- **App-A-specific suites:** `gotenberg` (170 hits, stays in App-A), `worker` (89), `sites` (39), `stack` (39, validates the real module tree), `secrets` (38), then `php`, `firewall`, `site-health`, `service-mysql`, `doctor`. `sshd`, `system-dependencies`, `lib` and `module` are clean.

## 5. Quality and whether D10 is realistic

**Solid, keep close to verbatim:**
- The `lib/module.sh` descriptor parser. It has an injection test and per-type validation.
- The output/JSON contract and the sink.
- `sudo.sh`, `apt.sh`, `local-ca.sh`.
- The service layer: start modes, polkit, idle-stop, ensure with a lock.
- `site/sync.sh`: one vhost per site on that version's socket, `nginx -t`, a marked hosts block.
- The WSL platform adapter, after the hardening in commit 9b3469040: SYSTEM task, SHA-256 check, heartbeat, a hosts file limited to `.test`.
- The sshd module (its own unit and config).
- The TUI runner, the `app-cli` shim with its text fallback, and the test harness.

**Debt to rewrite or drop:**
- worker and expose: Laravel hard-coding.
- `secrets/`: the `team.env` sections plus `compose-env` model does not match D30's vault with sources and destinations. It is a rewrite, not a port.
- The PHP, Composer and Forge parts of `doctor.sh`.
- `system/*`: prod-only, App-A data.
- themegen.
- `lib/node.sh`.
- `site/sync.sh` is 1.6k lines and could be split.
- pt-BR-only strings in a public repo.

**Verdict.** "Copy + rename" (D10) is realistic for the core only. As a single gate it fails:
- The rename itself is mechanical (138 variables, 91 files).
- But S1–S5 mean the copied engine still assumes it sits at `<project>/machine` with one `.env` and one `composer.json`.
- D10's gate ("the whole ported suite green") either keeps App-A fixtures, which the forbidden-terms check rejects, or forces D11 into the same step.

Do a re-cut instead:
1. Copy the core.
2. Introduce `DEVSTACK_HOME` (the engine), a multi-root module path (catalog plus each project's `.devstack/modules`), and a project context (`.env`, manifests) **before** porting anything.
3. Port the generic scripts and tests against neutral fixtures.
4. Rewrite worker and expose as a "laravel" catalog pack with declarative hooks.
5. Rewrite secrets per D30.

In practice D10 and D11 merge into one step, and D20 (the project registry) must come before most of D11, not after.

## 6. Multi-version gaps

| | Today | Gap to D21/D22 |
|---|---|---|
| PHP | Already multi-version from Sury. Versions are the union of each site's `PHP=` (`lib/php.sh:16-33`). One FPM per version (`php{php}-fpm`, `lib/service.sh:40-52`), one socket per version, each vhost on its site's version (`site/sync.sh:163`). Today that gives 8.5 and 8.3. | Extensions are one union applied to every version (`modules/step/php/step.sh:~395`), so not per version. The CLI uses `update-alternatives` pinned to `site/app-a`. No shims. Composer comes from apt. No per-project discovery. Moderate work. |
| Node | NodeSource 22.x only, apt with a pin (`modules/step/node/step.sh`, added 12-14). The engines range is hard-coded in `lib/node.sh`. | D22 is a full replacement: tarball plus SHA, a tree per major, shims. The step is only about 200 lines, so the cost is small. |
| MySQL single-instance floor (D23) | Missing. | New. |

## 7. Git history (246 commits touching `machine/`, 12-09 to 12-14)

- **Mix:** 92 fix, 55 test, 42 feat, 29 docs. High churn, most of it from the delegate runner. Includes a WIP checkpoint (`APP-T30: work in progress`).
- **sshd:** redesigned after four rounds of trying to validate the stock config.
- **Windows sync:** the SYSTEM task ran a script from the user's folder (fixed in 9b3469040).
- **Doctor:** a run of fixes on prod `--fix` semantics (89f9b251b, c8d91d868, aa99abf88, eb8224797).
- **Node:** no Node source existed after FlyEnv until 3538e053b.
- **Tests:** moved from `scripts/tests` (4c02d72bc).
- **Theme:** tied to the App-A DS tokens (48ff95d82).

## Questions the operator must answer

1. Does the prod preflight stay in App-A (my recommendation), or must the public devstack carry `--profile=prod` and Forge concepts and become a deploy-time dependency? If the latter: vendored, or fetched at deploy?
2. Will you accept merging D10 and D11, with D20 (project root and registry plus a multi-root module path) done first? That replaces "copy + rename, whole suite green".
3. Do worker and expose become a "laravel" catalog pack (generic Horizon, Reverb, Vite, schedule units with declarative port/singleton keys)? And does `serve:ngrok` stay in App-A?
4. Secrets: is D30 a rewrite (`secrets/*` dropped), with the current `team.env` format abandoned before `team.age` even exists?
5. Language of the public repo: keep the pt-BR messages, or move to English with i18n?
6. Renaming `AppWindowsSync`, `app-sshd` and `/etc/app-a`: is there a migration or cleanup for machines that already have them, or are there none, since every machine is new?
7. Who owns the default CLI PHP and the extension set when two projects ask for the same PHP version with different `ext-*`? The plan says union, but is that per version or global?
8. Should `machine/tests` go into App-A CI now (it is not run today), so the baseline is proven before extraction?
9. Is the schema-1 JSON contract versioned and published as a devstack API (App-A's `DoctorCommand` depends on it)?
