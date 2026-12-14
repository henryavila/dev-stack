<!-- Pesquisa de 2026-12-14 para o plano da devstack: Post-mortem do mesh pelo histórico do git. Relatório de um agente de investigação, só leitura. Fonte das conclusões em ../../plans/2026-12-14-devstack-escopo.md e ../../plans/2026-12-14-devstack-postmortem-mesh.md. -->

# Mesh post-mortem: findings

Both repos were opened read-only. Counts come from `git log --numstat/-M`, `git archive | wc -l` and grep. One caveat on <repo-pessoal>: `git archive` gets cut short by the git-crypt smudge filter, so its sizes come from cumulative numstat instead.

## Numbers

**Growth of mesh-workstation (ws)**

| Date | Commits | LOC | Note |
|---|---|---|---|
| 04-19 | 8 | 3.5k | |
| 04-30 | 146 | 15.4k | |
| 05-14 | 201 | 22.6k | |
| 05-31 | 354 | 41.6k | |
| 06-15 | 481 | 60.0k | |
| **11-09** | 685 | **92.7k** | peak |
| 12-14 (today) | 706 | 75.1k | −19% from peak, 21× day 1 |

- Commits per month: Apr 146, May 208, Jun 198, Jul 54, Aug 33, Sep 37, Oct 28, Nov 21, Dec 1. So 78% of commits landed in the first 10 weeks.
- Today's ws code: 26.8k shell, 24.8k tests, 10.4k other (mostly TypeScript), 7.8k md.

**Growth of <repo-pessoal> (id)**
- Net lines peaked at 85k (Jul) and are ~62k now.
- Only ~14k of that is code or config. The rest is md, `.ai/`, `.atomic-skills/` and `docs/`, so about 77% is docs or agent state.
- 589 of 794 commits (74%) touch only docs, memory or plans. 489 commits are `docs:`.
- `.ai/memory/PROJECT_STATUS.md` has 1,428 lines, 229 KB, 213 commits and 82 "Session update" blocks.

**Lines written that no longer exist** (added vs deleted, with rename detection)
- ws: 119.3k added, 43.9k deleted, so **37% is gone**.
- id: 153.8k added, 90.8k deleted, so 59% is gone. Most of that is `.atomic-skills` state (90k added, 78k deleted, 250 commits, removed 08-19). Without it, 20% is gone.

**Features built and then removed (ws)**

| Feature | Commits | Lines | Lifetime | Status |
|---|---|---|---|---|
| PHP | 100 | 6.9k added, all deleted | | removed |
| laravel-stack | | 2.4k, all deleted | | removed |
| valet | 31 | 1.3k, all deleted | | removed |
| `topics/web` + `60-web-stack` | | 8.8k | | removed |
| languages | | 5.0k | | removed |
| databases | | 2.0k | | removed |
| TUIOS | 14 | 2.9k added, 2.9k deleted | 10-01 to 11-11 | removed |
| `85-code-server` | | 1.6k | | moved |
| mesh-status / mesh-snap (in id) | 8 each | | 1 day (05-01 to 05-02) | dropped; its spec is 837 lines |

- The single commit `e391bd0` (11-11, "remove the retired bundle and command surface") deleted **19,490 lines**, 7,506 of them integration tests.
- 80 of 327 fix commits (24%) went into paths that were later deleted. 62 fix commits name php, pecl, valet, composer or the databases.

**Fixes and regressions (ws)**
- Commit types: 327 fix (46%), 225 feat, 24 test.
- 33 subjects contain regress, broke, revert, restore, again or still.
- **62 distinct files were fixed 3 or more times inside a 7-day window.**

**Agent involvement (ws)**
- 221 of 706 commits (31%) carry a Claude co-author: 78 in May, 142 in June.
- 152 subjects carry plan or audit IDs (T-104, C17, CP4 A3-F-007, F-A…).
- 80 bodies mention adversarial, review or audit.

**Hotspots (ws)**

By commits:
1. `tests/integration/regression-recent-fixes.test.sh` (48)
2. `bin/mesh` (48)
3. `scripts/lib/install-engine.sh` (44)
4. README (44)
5. `setup.sh` (42)
6. `scripts/runners/auto-update.sh` (30)
7. `bootstrap.sh` (27)
8. `topics/20-terminal-ux/install.wsl.sh` (23)
9. `topics/remote-access/mac/code-server.sh` (22)
10. `install.mac.sh` (22)

By fix commits:
- regression test file 28
- `install-engine.sh` 24
- `setup.sh` 22
- `code-server.sh` 16
- `auto-update.sh` 15
- `10-languages/install.mac.sh`, `lib/deploy.sh`, `ci/smoke-test.sh`, `bin/mesh` 10 each

## Top root causes (ranked)

1. **Scope was not governed, and the project rebuilt the very thing its spec warned against.**
   - Day-1 `docs/SPEC.md` (63dbe99) says the predecessor `wsl-dev-setup` died of "Node + Ink + React + 94KB of monolithic bash".
   - Its non-goals were: no fleet management, no mise, readable bash for third-party devs.
   - Mesh then shipped:
     - an Ink + React + TypeScript menu (`scripts/menu`, f0675d4 on 06-01, 12.4k lines added);
     - cross-host `mesh run`, syncthing, tailscale and TUIOS;
     - full PHP, DB and web stacks.
   - The non-goals are still word-for-word in SPEC today, which was edited only 14 times across 706 commits.
   - `INACTIVE_FEATURES.md` holds dormant tmux auto-attach code that still misbehaves.

2. **The architecture was retrofitted three times, each after most features already existed.**
   - v0 (04-19): topic folders plus `bootstrap.sh`.
   - v1 (05-15, f8b7a36): `install-engine` and drivers, after 201 commits and 22.6k LOC.
   - v2 (06-01, 2605a69, fd1329e): YAML manifest, a bash YAML parser and a migration of every topic, after 354 commits and 41.6k LOC.
   - v3 (11-11): the `dx-profiles` contract.
   - Each migration dropped implicit contracts and caused a cluster of regressions: lost `BREW_PREFIX` export, stale fragments after renames, state-dir migration on rename, `bootstrap.sh`→`setup.sh`, `lib/`→`scripts/lib/`.

3. **Coupling runs through global shell state and sourced libraries.**
   - There are 362 `source`/`.` statements and 223 files using `set -u`.
   - Helpers have no namespaces: `log.sh`'s `fail()` shadows `assert.sh`'s `fail()`.
   - <repo-pessoal>'s `install.sh` sources the workstation's internal `env.sh`, `log.sh` and `deploy.sh` by path.
   - 59 ws files reach into identity by hardcoded paths (`$MESH_IDENTITY_DIR/shell/mesh-repos.list`, `sync/syncthing-mesh.yaml`, `code-server/settings.json`, `.git/hooks`…). None of those paths is declared in a schema.

4. **Tests were mostly static greps written after breakage, so they passed while real runs failed.**
   - The first test (4c55f7b, 04-21) is literally "smoke test covering all four recent fixes".
   - There are 793 static `assert_pattern_*`/`contains` asserts. In `regression-recent-fixes.test.sh`, 93 of 102 asserts are presence or absence greps.
   - The "225/225 green" figure quoted in PROJECT_STATUS counts those greps.
   - CI runs on ubuntu-latest only, with no macOS runner, although Mac was a primary target (47 mac-related fix subjects).
   - The first real-machine end-to-end gate (WSL reinstall-shell, ac0f464) arrived on 08-28, after 655 of the 706 commits.
   - PROJECT_STATUS keeps recording "Mac e outros hosts continuam sem teste real" and "Não executado no iTerm2 real".

5. **There are duplicate implementations.**
   - `deploy_one` is defined twice in `scripts/lib/deploy.sh`: line 34 with the sourced API `entry|src_base`, and line 474 with the CLI API `src_rel dst`.
   - There are five-plus ad-hoc loggers: `log.sh`, `secrets.sh`, `auto-update.sh`, `mesh-snap`, `generate-zsh-completions.sh`.
   - The same manifest is parsed twice: a hand-written bash 3.2 YAML parser that emits `eval`'d variables (`yaml-parse.sh`, 32 `eval`s in `validate-manifest.sh`) and the npm `yaml` package in `scripts/menu/src/core/*.ts`. `dx-profiles` likewise exists as both `.sh` and `.ts`.

6. **Agent-driven throughput went up and nobody removed anything.**
   - On burst days (54 commits on 04-22, 38 on 05-19), 9 days carried 283 ws commits.
   - Commits labelled with audit IDs fixed review findings in code that was later deleted.
   - Planning overhead (PROJECT_STATUS, 70 memory files, 76 plan/spec docs in id) grew faster than the code.

## Causal chains

1. **Subshell plus `set -u`** (0061564 → a42f9f8).
   - `decide_brew_prefix()` printed to stdout and also set the global `BREW_DECISION_METHOD`.
   - The caller used `$(...)`, which runs a subshell, so the global was lost, and `set -u` aborted with "unbound variable".
   - 29 static asserts in `brew-prefix-firstclass.test.sh` stayed green.
   - `bootstrap.sh:run_topic` returned 0 on failure, which hid the problem until a real Mac reboot.

2. **Engine refactor broke an implicit env contract** (478e4e1).
   - v1 `setup.sh` exported `BREW_PREFIX`/`BREW_BIN` globally. The v2 engine ran items in subshells without exporting them.
   - Every mac item script that read the bare variables then died under `set -u`.

3. **Engine-wide pipefail created a flaky failure class** (1a5321e, 218c8df).
   - The engine runs drivers under `set -o pipefail`. `fnm list | grep -q` closes the pipe early; fnm panics with exit 101.
   - The result was a ~50% false-negative rate. Earlier point fixes "passed once then regressed".
   - Siblings with the same shape: launchctl (exit 141), php (exit 255).
   - The project eventually added lint L21 and "proved on metal".

4. **Logging through a pipe changed TTY semantics** (feedback memo `tty_detection_under_tee_pipe`).
   - The runner's `bash installer | tee -a $LOG` made `[ -t 1 ]` false.
   - So the chsh fallback (ab82f8c) and atuin login (7a37d0e) never ran on any real machine. The fix was to test with `/dev/tty`.

5. **A shared config file with two writers** (c156b36 → 438025c → 3dfae51).
   - On 06-08 the menu started persisting `CODE_DIR` into `config.env`, which auto-update also sources as its config.
   - Under `set -u` the unset `AUTO_UPDATE_REPOS` array crashed every zsh login.
   - That was found only on a virgin WSL on 08-25, and a follow-up fix was still needed on 10-02.
   - A related case: `log.sh`'s `fail()` silently replaced the counting `fail()` in tests, producing a "lying green" (f0b8ec0).

## What actually worked (keep)

- **A uniform per-item lifecycle.** About 51–63 drivers implement `check/install/verify/repair/rollback`. This maps well to devstack's declarative TOML plus small hooks.
- **The lint suite.** 19 rules, for example L04 no-`eval`-on-cmdsub, L15 bash 3.2 compatibility, L12 no identity paths, L21 no `grep -q` pipes. Each one encodes a real bug class. Port them as Go checks.
- **Schema validation of manifests** (`schema/manifest.schema.json`, `validate-manifest`) and the `dx-profiles` consistency test (53/53).
- **Managed-block markers, idempotency, and soft-fail with a circuit breaker** for downloads (290b201, 4f2bfca).
- **"Proven on metal" loops and the WSL e2e gate.** These found the bugs the static tests missed.
- **The ~70 `feedback_*` memory files.** They are a ready-made catalogue of platform gotchas (bash 3.2, WSL interop, sudo ticket expiry, p10k, pecl, syncthing REST). Treat them as devstack test cases.
- **The cut itself.** The 11-11 profile contract deleted 19.5k lines and was the healthiest move of the whole project.

## Early-warning checklist (each measurable)

1. **Fix ratio.** `fix:` commits as a share of all commits, over a rolling 30 days, above 40%. Mesh was at 48% in April and 52% in May.
2. **Repeat fixes.** Any file fixed 3 or more times within 7 days. Warn at 5 or more such files; mesh reached 62.
3. **Static test share.** Grep-style asserts above 30% of all asserts, or any test file whose name contains "recent-fixes".
4. **Platform without CI.** A platform with real-machine fix commits but no CI runner for it. Mac had 47 fix subjects and 0 macOS runners.
5. **No end-to-end run.** More than 14 days or 100 commits without an end-to-end run on a fresh VM or real host. The first one came at commit 655.
6. **LOC growth against the plan.** LOC more than 3× the size planned in the spec, or growth above 5k LOC per week. The SPEC was not updated alongside.
7. **Retrofitted architecture.** A new architecture layer introduced after more than 30% of planned features exist. Count the migration-script commits.
8. **Non-goal violations.** CI greps the SPEC's non-goals list against new directories or dependencies, for example `package.json` appearing under a "bash only" spec.
9. **Global state.** The number of `source` edges and exported globals across modules, plus duplicate function names (`deploy_one`, `fail`, `warn`). Watch both trends.
10. **Cross-repo paths.** Count paths into the other repo that are not declared in a schema. In mesh that number was 59 files.
11. **Docs against code.** Docs, memory or plan-only commits above 50%, or the status file above 500 lines. In id: 74% of commits, a 1,428-line status file.
12. **Fixes to doomed code.** Fixes landing on features later removed. Track a "fix cost per feature" and kill features whose fix count exceeds their feature count; PHP had 100 commits and was 100% deleted.
13. **Agent bursts.** More than 30 commits per day, or more than 30% agent co-authored, without a matching end-to-end gate.

## Abandonment

- Activity decayed from 208 to 21 to 1 commits per month.
- Every non-generic area (PHP, web, DBs, TUIOS) ended up deleted, and the 11-11 profile cut admitted the scope was wrong.
- The last real work was 12 commits on code-server and Tailscale Serve port edge cases (11-20).
- Status docs show each session closing with "local, sem push" or "no real-host test". Verifying the system had become more expensive than extending it.
