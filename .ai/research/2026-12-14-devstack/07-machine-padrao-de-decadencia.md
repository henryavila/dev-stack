<!-- Pesquisa de 2026-12-14 para o plano da devstack: O machine/ já repete o padrão do mesh?. Relatório de um agente de investigação, só leitura. Fonte das conclusões em ../../plans/2026-12-14-devstack-escopo.md e ../../plans/2026-12-14-devstack-postmortem-mesh.md. -->

# Is `machine/` decaying the way mesh did? Audit of app-a `machine/`, 2026-12-09..14

Short answer: yes, the early signs are there, though it hasn't reached mesh's state. The high fix count is mostly review rework inside a single task, not old code breaking. The causes behind it are the same ones that wore mesh down: shared shell state, implicit contracts between scripts, god files, and fakes standing in for the real system.

## 1. Velocity vs stability

| Day | + / − lines | fix : feat |
|---|---|---|
| 12-09 | +26,091 / −2,124 | 28 : 18 |
| 12-10 | +1,330 / −104 | 3 : 3 |
| 12-11 | +8,316 / −1,952 | 17 (+6 "APP-T22 fix N") : 6 |
| 12-12 | +14,428 / −1,029 | 41 : 12 |
| 12-13 | +2,246 / −222 | 2 : 2 |
| 12-14 | +1,837 / −41 | 1 : 1 |

- **Repairs of fresh code:** 94 fix commits touch code (not docs or tests). 90 of them repair a file changed less than 48h earlier, and 88 repair one changed less than 6h earlier. So almost every fix patches code that was just written.
- **Files with the most fix commits:** `machine/README.md` 31 (doc/code drift), `modules/README.md` 15, `tui/main_test.go` 13, `doctor.sh` 11 of 17 commits, `tui/model.go` 9, `site/sync.sh` 6 of 8, `lib/module.sh` 6 of 13, `lib/secrets.sh` 4 of 5.

**Causal chains**

1. **Doctor (T41):**
   - `aa07031b0` (feat, 07:27) wrote a 678-line doctor that re-implemented the checks.
   - `36366917b` (15 min later): the scope was not passed to module hooks.
   - `7bd37e963` (+1001/−174) rewrote it to aggregate the scripts that already existed (`install.sh check`, `service/status`, `site/health`).
   - `aa99abf88`: `--fix` ran `service_install` on a unit that was only stopped. That would have recreated MySQL databases and users and rewritten the mailpit unit.
   - `89f9b251b`, `eb8224797`: `--scope=prod --fix` would have installed things.
   - Cause: the card said "for each failed item run that module's install". The hook contract has no side-effect or idempotency classes, so the doctor depends on what every hook implicitly does.
2. **Passwords leaking into traces (T18, 9 review rounds, fix1..fix7 cards):** `aa0adead5` → `810033dad` → `1d128aae8` → `33227c075`.
   - `set -x` is inherited by sourced hooks.
   - The secret travels as a plain shell string.
   - mysql, postgres and redis each have hand-written `_literal/_ident/_sanitize/_sql_script/_dotenv_file` helpers (`modules/service/{mysql,postgres,redis}/install.sh`), so the same leak was fixed three times.
   - It only ended with a shared xtrace guard at `lib/dotenv.sh:102-113`.
3. **Site ACLs:**
   - `c0706675b` (+403 lines in `sync.sh`) switched from chmod to ACLs.
   - `9c4cac764` (13 min later): Ubuntu 26.04's uutils `/usr/bin/test` ignores ACLs, and a failing site deleted a working vhost.
   - `8b9cf5ca9`: rollback and hosts-marker hardening.
   - The stubbed tests passed; only the real test distro (app-test) caught it.
4. **sshd (T22, 10 review rounds):** `2c5eea735` → `ed658b13e` → `f03a54a2b` → redesign card → `47c174fe5` → `6c0f0b160` → `2873013d7` → `ce67a8853`.
   - The card prescribed a drop-in in the system `sshd_config.d`. Parsing someone else's config "vira caça a casos" ("turns into a hunt for cases", per the verdict log).
   - After the redesign, the real system showed that `ss -p` without root does not see the pid, and an empty pid list aborted the script under `set -e`.
   - The test uses a Python `sshd` stub with its own `-T` semantics (`tests/sshd.test.sh:17-45`).
5. **Worker stop hook:** `532f7175b` → `ec2902ac5` (37 min later). The gate accepted only `stopped`, but `m_service_unit_state` also returns `failed` and `missing`, so the schedule claim was held forever. The unit state is an untyped string vocabulary shared between `lib/service.sh` and `service/stop.sh`.
6. **Windows platform sync:** `d186e4099` (14 files: doctor, `module.sh`, `sync.sh`, platform) → `9b3469040` (33 min later). The SYSTEM scheduled task ran a script from a folder the user can write (privilege escalation). Also, `certutil -store` exits 0 even when the certificate is absent, which no fake modelled.

## 2. Architecture smells

| File | Lines | Functions | Longest function |
|---|---|---|---|
| `site/sync.sh` | 1600 | 72 | `site_install:1344`, 95 lines |
| `doctor.sh` | 1496 | 66 | `doctor_fix_modules:1327`, 134 lines |
| `lib/module.sh` | 1333 | 50 | `m_module_prepare:883`, 211 lines |
| `modules/step/services/step.sh` | — | — | `step_check:486`, 151 lines |

- **Mixed responsibilities:**
  - `sync.sh` does hosts parsing, certificates, ACLs, vhost rendering, rollback and the Windows publish.
  - `doctor.sh` has 14 `doctor_collect_*` functions covering every module type, plus composer auth, TUI build, Windows and PHP.
- **Flat namespace:** `lib/common.sh:14-45` sources 15 libraries (262 functions) into every script. The `source` graph is shallow (entry script → common → 15 libs → sourced step or module hook) but everything is in one namespace. Step and module hooks are sourced into subshells (`install.sh:111-125`, `step/services/step.sh:297-345`). They inherit all lib functions, `M_*` and `APP_*` variables, and xtrace.
- **Globals:** 93 `M_*` globals are assigned in `lib/` and read outside it. Examples: `M_ARGS` in 31 files, `M_JSON` 17, `M_MODULE_RESULT` 10 and `M_MODULE_ERR_MSG` 7 (functions return results through globals).
- **Test seams in production code:** there are 145 `APP_*` environment variables and tests reference 118 of them (e.g. `APP_SSH_OWNER_UID`, `APP_OS_RELEASE_FILE`).
- **Duplication:**
  - `os_release_value` is defined five times (`gotenberg.sh:134`, `apt-packages.sh:50`, `step/uv/step.sh:18`, `step/php/step.sh:21`, `step/playwright-chromium/step.sh:238`).
  - The service key list appears three times in `lib/module.sh` (`:83`, `:118`, `:142`).
  - `assert_*` helpers are redefined in 28 of the 33 suites.
  - Each new module type or key (`LAN`, `platform`) edits `module.sh`, `doctor.sh` and the README at once.

## 3. Tests

- **Size:** 33 suites plus `run.sh`, with 261 heredoc fake writes. There is no shared fake library; each suite builds its own `systemctl`, `sudo`, `ss`, `sshd`, `php` and so on.
- **Behavior vs implementation:** the item, JSON and exit-code checks test behavior. Many others assert exact command lines in the fake's log, e.g. `service.test.sh:476-478` (`sudo systemctl enable --now php8.5-fpm.service`) and `:916-919`.
- **TUI tests:** they run only against 24 hand-written fake scripts in `tui/testdata/root/machine/`. `6052658f0`, `6ac8ca6f7` and `e2764acf4` exist to make those fakes match reality again. No test feeds the real `module/list.sh` JSON to the Go parser.
- **Real-system tests:** only `windows-sync.test.sh` runs anything real (PowerShell 5.1, without elevation), and it skips when PowerShell isn't available.
- **Tests passing while the real thing failed:**
  - The uutils ACL bug (`9c4cac764`), `ss -p` (T22), the two Microsoft signing keys (T11), the sshd drop-in bug (T19) and the wrong root in `install-fpm-home` (`2734835d7`) were all found on the real test distro.
  - On T20A, the test distro's passwordless sudo itself hid a major polkit bug.
  - `run.sh` gained a "command not found" guard because an undefined `assert_eq` left a suite green (T18).
  - `expose.test.sh` hung for 2h46 on a looping stub (T31).
  - The plan's Progress section says: "Testes com scripts falsos; nenhum critério A1–A14 provado numa distro real" ("tests use fake scripts; none of criteria A1–A14 has been proved on a real distro").

## 4. Process

- **Verdict log (`~/.atomic-skills/delegate/runs.jsonl`):**
  - Rework loops: T22 took 10 review rounds, T18 9, T31 5, T30 4.
  - T40, T41, T43 and T46 hit the 3-round cap and spawned `-FIN`/`-DOC` follow-up cards.
  - Codex and Antigravity were out of quota, so Claude Sonnet did most reviews. On T30, "11 majors do Codex descartados" (Codex's 11 major findings were discarded) because of how the review card was framed.
  - On 12-14, parallel executor runs shared a working directory and mixed `wsl-node`/`wsl-t73` commits into the `wsl-tests` branch.
- **Was there an architecture?** Only at the macro level. The plan (`.ai/plans/2026-12-09-wsl-apt-stack.md:45-145`) defines module types and the script contract. The internals were invented per card: secret handling, shared helpers, fakes, how the doctor aggregates, the state vocabulary.
- **Cards caused duplication:** they said "Do not touch `machine/modules/service/` … (other tasks are writing them)" (`cards/APP-T22.md`). That turned extracting shared code into copying it.
- **Cards made fakes the only check:** they banned real `sudo`, `systemctl` and `sshd`, so executors could only verify against fakes. Real proof was manual, on app-test, and mostly on 12-09 only (T10–T16). Later verdicts say the real-system proof was deferred, e.g. "prova real de user units fica para a app-test".
- **Cards dictated design:** the T22 drop-in and T41's "run install" were both prescribed by the card and both had to be redone.

## 5. Verdict

**Healthy enough to serve as the behavior spec**
- The module model and the A1–A14 acceptance criteria in the plan.
- The script contract: exit 0/1/2, schema-1 items, `--json` (`lib/output.sh` and `lib/json.sh` had only 5 and 3 commits).
- `module.env` read without `source` and validated key by key.
- The DEPENDS topological order.
- The edge-case knowledge in fix commit bodies:
  - uutils `test` ignores ACLs.
  - `certutil -store` exits 0 even when the certificate is absent.
  - `ss -p` without root does not see the pid.
  - Ubuntu 26.04 `ssh.socket` owns the listen port.
  - Microsoft has two signing keys; the Sury key needs pinning.
  - A stopped service must be started, not reinstalled.
  - Prod `--fix` never installs.
  - Secrets are masked in client errors.

**Would bring mesh-like decay if ported as-is**
- The structure of `doctor.sh` and `site/sync.sh`.
- The flat `common.sh` namespace and globals used as return values.
- Hooks as sourced bash functions with implicit side effects.
- Per-module secret and SQL helpers.
- `APP_*` test seams in production code.
- Per-suite fakes and the TUI's fake scripts.
- Stringly-typed unit states.

Port the behaviour (contract plus edge cases), not the shape.

## Lessons for devstack's architecture and process

1. **Freeze the structure before the first card.** Write an ADR with a package map: a `Module` interface with `Check` / `Plan` / `Apply` / `Health`. `Plan` must declare its side effects (create, start, rewrite, destructive). Cards implement against this map and never invent structure. A structural change is its own card, reviewed by a human.
2. **Typed core.** States, item IDs and module keys are Go enums or structs defined once. The schema is generated from them and shared by CLI, TUI and docs. CI fails when two key lists or schema copies diverge.
3. **No global mutable state.** Pass dependencies explicitly (an `Exec`/`FS`/`Clock` interface), not environment-variable seams. Production code may not read `*_TEST*` or override variables.
4. **One secret type.** It never formats to a string, is redacted in logs and errors, and is passed to clients via stdin or a file, never argv. A lint bans `fmt` of a raw secret.
5. **Doctor and repair only compose existing `Check`/`Apply`.** `--fix` may run only actions whose declared side effects are allowed for the scope. Prod is check-only, enforced by type, not by convention.
6. **Hard size limits in CI:** at most 400 lines per file and 60 per function, with one responsibility per package. Exceeding a limit blocks the merge.
7. **Shared fakes.** One fake package per external tool (`systemctl`, `apt`, `ss`, `sshd`, `certutil`), each with contract tests that run against the real binary in a container or VM nightly. Interaction tests may not assert exact argv unless the argv is the contract.
8. **Real-system gate.** Each acceptance criterion is an automated end-to-end test on a fresh Ubuntu 26.04 VM or WSL image. A card touching a criterion's area isn't "done" until that test is green. Fakes alone never close a card.
9. **Card scope rule.** Parallel cards may extract to a shared package through a dedicated "shared-lib" card queued first. "Don't touch X" must never force a copy; a duplication detector in the gate (as jscpd does in app-a) blocks it.
10. **Rework budget.** More than 2 fix rounds on a card means stop and do a design review, not round 3. Record the cause (spec gap, architecture gap, fake divergence, executor error) in the verdict.
11. **Single source for docs.** CLI help, schema and README tables are generated from code. 31 of the fix commits touched the README, which shows how much hand-maintained docs drifted.
12. **No shared working directories.** Every executor run gets its own worktree, checked by the runner, which refuses a dirty or shared cwd.
