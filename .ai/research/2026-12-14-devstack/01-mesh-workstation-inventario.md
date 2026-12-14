<!-- Pesquisa de 2026-12-14 para o plano da devstack: Inventário do mesh-workstation contra o plano. Relatório de um agente de investigação, só leitura. Fonte das conclusões em ../../plans/2026-12-14-devstack-escopo.md e ../../plans/2026-12-14-devstack-postmortem-mesh.md. -->

# mesh-workstation inventory, measured against the devstack plan

I made no changes. I did not run the test suite because it writes under $HOME. Paths below are relative to `~/mesh-workstation`.

## 1. Architecture

- **Entrypoints.** `install` (52 LOC) is a curl-pipe script: clone, then `setup.sh`, then `mesh init`. `setup.sh` (749) runs the menu or computes a default selection, then runs `scripts/lib/install-engine.sh … 2>&1 | tee -a $LOG` (setup.sh:727). `bin/mesh` (302) is a dispatcher over a registry (`scripts/lib/mesh-command.sh`). It also sources `$MESH_IDENTITY_DIR/extensions/mesh.sh` so identity can add `sub_*` commands (bin/mesh:83-98).
- **Model.** Each `topics/<t>/manifest.yaml` is a topic, which holds bundles (the unit of selection), which hold items. Items have a `type` from {custom, brew-formula, brew-cask, apt, npm-global, npx, cargo, pip, git-clone, github-release, go-install, deploy}. Item keys: `platforms` [mac|wsl|linux], `when:` (a named condition in `conditions.sh` or `option.<x>`), `idempotent`, `soft_fail`, `autoupdate`, `uninstall_tier`, `post`, `rollback`. Bundles have `requires_bundles` (topological order, cycle → rc 70), `required`, `default_selected`, `membership: mesh` and `options` (text/select/multiselect/toggle/secret → env var).
  - Schema: `schema/manifest.schema.json`. Cross-reference rules: `validate-manifest.sh` (360).
- **Engine** (`install-engine.sh`, 1427). Per item the cycle is check → install → verify → post → rollback, each bundle and each item in a subshell (header :1-90). It has four extra modes:
  - `--update` (version-aware, gated by category);
  - `--repair` (strongest probe, one repair, continue, rc 67);
  - `--adopt` (read-only marker backfill);
  - `--health` (read-only).
  - Exit codes 64-71.
- **Drivers.** `scripts/lib/installers/*.sh`. A `custom` script is *sourced* and must define `check/install/verify[/repair/rollback]` (installers/custom.sh).
- **State.** `~/.config/mesh/{selections.list,params.env,config.env,state.env}`, plus per-item markers in `~/.local/state/mesh/installed/<topic>__<item>.env` (install-state.sh:1-30).
- **Profiles.** `scripts/data/dx-profiles.yaml` is the only list: removed bundles, removed commands, workstation and server, default and optional.
- **YAML parser.** `yaml-parse.sh` (516) parses a bash 3.2 subset and prints `BUNDLE_<b>_ITEM_<i>_*` for `eval`, with a sentinel `__YAML_PARSE_OK` (yaml-parse.sh:12-17). Plan: drop.
- **TS menu.** `scripts/menu` is blink-tui/React (3.8k src + 2.2k tests) running on a private Node (`menu-node.sh`). Plan: drop.
- **Secrets** (`secret.sh` 904, `secrets*.sh`). git-crypt on <repo-pessoal>. Verbs: init, unlock, add, set, rm, list, doctor, deploy, push, env.
  - Integration types: `file` (with `dest_resolver`, e.g. composer home, secrets-resolve.sh), env-token, and `login` (check command + interactive login command, secret.sh:232-245). Integrations can be scoped by `machines:`.
  - PR #51 (`e5dd242`) is `mesh secret env`: `--path`, `--keys` (names only), `--print` (`%q`-quoted, warning on stderr), `--install/--uninstall`. It writes to a `~/.zshrc.d/98-mesh-secrets.sh` fragment, or else a managed block in the rc (secret.sh:436-606). The runtime file is `~/.local/state/mesh/secrets.env` (0600).
- **Dropped per plan.** `mesh run` (run.sh 766), `auto-update.sh` (928, fired by `auto-update.zsh` at every zsh login), `mesh-status` (1054), `mesh-snap` (800), Syncthing (`syncthing-rest.py` 1086 + runner 278).
- **Other directories.**
  - `windows/`: `install-wsl.ps1`, `wsl-compact.ps1`.
  - `template/`: identity scaffold.
  - `ci/`: Docker Ubuntu 24.04 smoke test.
  - `docs/`: specs and handoffs.

## 2. Per-bundle verdicts

| Bundle | What it does | Plat | LOC | Tests | Verdict |
|---|---|---|---|---|---|
| foundation/base | core packages; on mac, brew with a custom-prefix ladder | m/w/l | 614 | weak (brew-prefix only) | KEEP D40 |
| identity/identity | gh, wslu, `setup-identity.sh` (gh auth, **SSH keygen, uploads key to GitHub**) | m/w | 478 | 1 | KEEP gh; SSH-key part UNCLEAR |
| personal/personal | clones <repo-pessoal> and runs its install.sh | all | 257 | 2 | Replaced by `profile add` (F6) |
| git/config | `gitconfig.keys` + `gitconfig.removed` tombstones, shell fragments | all | ~300 | 4 | KEEP D41 |
| git/lazygit | links config | all | 83 | – | KEEP |
| git/gpg-signing | opt-in signing | all | 60 | 1 | KEEP |
| shell-terminal/cli-tools | 20 brew formulae on mac; apt + github-release on WSL; **dust/xh/procs** (rust-bins); yazi flavor and herdr plugin; pbcopy-osc52 (mac) | m/w/l | ~1.5k | yes | KEEP D42; **plan list omits forgit, dust, duf, gping, xh, sd, procs, pbcopy** |
| shell-terminal/zsh | zinit, p10k, fzf-tab, completions, rc templates, chsh, drift cleanup, atuin login; `shell-bootstrap` also symlinks `auto-update.zsh` + `mesh-guard.zsh` | all | ~3k | 29 files | KEEP; drop the auto-update and mesh-guard hooks |
| shell-terminal/tmux | tpm, catppuccin, tmux.conf (272) | all | ~600 | yes | Optional (open decision 5); **in workstation-default today** |
| shell-terminal/nvim | neovim + init.lua | all | 171 | – | KEEP |
| shell-terminal/fonts | Nerd Font + WT jq merge (wsl), iTerm2 (mac) | m/w | ~560 | merge test only | KEEP D43 |
| apps/herdr, herdr-app | herdr | all | 63 | 6 refs | Open decision 3; **in workstation-default today** |
| apps/flyenv, flock | – | all | 210 | 0 | DROP |
| ai/claude-code, moshi-hook, claude-mem | – | all | ~650 | yes | DROP |
| ai/mdprobe, atomic-skills | npm-global and npx | all | – | – | KEEP D45; **these need a global Node** |
| ai/rtk | release download, checksum, sha state | all | 239 | yes | KEEP |
| remote-access/ssh | Remote Login (mac), systemd-wsl, openssh-server, sshd snippet | m/w | ~250 | – | KEEP D44 |
| remote-access/tailscale | install + WSL MTU drop-in + fragments; mac MTU is a manual script | m/w | ~280 | 7 refs | KEEP |
| remote-access/mosh | mosh; mac `/etc/paths.d` fix | m/w | 81 | 12 refs | KEEP |
| remote-access/code-server | mac-only, 1286 LOC | m | 1.3k | 8 | DROP |
| syncthing | – | m/w | 257 | 2 | DROP |

**Commands and parts the plan never mentions:**
- `mesh ai` (549 + `ai-*.sh`, an agent launcher with herdr handoff).
- `mesh clean` (14 cache cleaners).
- `wsl-compact.ps1` (sparse vhdx).
- `mesh personal-clone`.
- `ssh-enroll.py` (host-key trust list and peers).
- `mesh config`.
- The uninstall engine (440, `uninstall_tier`, confirmed data purge).
- `mesh upgrade` plus the per-item `autoupdate:` flag.
- The lints L01-L21.
- `shortcuts.json` (758, tmux cheatsheet).
- typora wrappers.
- `MESH_SHARED_IMAGE` mode (shared-image.sh: no personal key, gh login or SSH key on a shared distro).

## 3. Knowledge worth keeping (input for D80 and WSL)

**macOS**
- **LaunchAgent TCC on a `noowners` volume** gives exit 78. Workaround: a rootfs wrapper that `exec`s the binary (launch-wrapper.sh:4-11). The wrapper also waits for the volume to mount (:51-54). **Only dropped bundles use it** (moshi-hook, code-server, syncthing), so it must be copied into the doc before archiving.
- **Ghost `/Volumes/<Name>`.** A LaunchDaemon log path inside the volume is created at early boot; the real disk then mounts as "Name 1" (external-brew-mount.sh:5-13). Cure: `ebm_heal`. **Broken now:** the re-harden step looks for `topics/web/mac/launchdaemon-hardening.sh`, which was deleted (external-brew-mount.sh:175-185).
- **Brew prefix ladder.** detected, then state, then env, then prompt, then default. A custom prefix needs a git clone of Homebrew/brew. compinit refuses group-writable dirs. Use the `eval "$(decide…)"` subshell pattern (foundation/mac/core.sh:4-21, :121, :135-140).
- **sshd PATH.** `/etc/paths.d/60-extbrew` plus a `/usr/local/bin/mosh-server` symlink (mosh-path-fix.sh:2-7).
- **`otool` static dylib probe.** The protobuf 35 bump broke mosh-server while `brew list` still passed (mach-o-resolvable.sh:5-10).
- **Remote Login.** Read it with `launchctl print-disabled system`, no sudo. Capture the output and then match with bash regex; piping into `grep -q` causes SIGPIPE false negatives. `systemsetup` needs Full Disk Access even under sudo (enable-remote-login.sh:4-9, :17-19, :31-38).
- **`gui/<uid>` unreachable over SSH.** Fall back to pgrep (moshi-hook-service-mac.sh:44-50).
- **Tailscale MTU 1200** for the OpenSSH 9.6+ post-quantum KEX. On mac it is a `utun<N>` interface with no persistent fix (scripts/mac-tailscale-mtu-fix.sh:4-19). On WSL it is a systemd drop-in (tailscale-mtu-fix-wsl.sh:2-12).

**WSL**
- systemd does not ship the WSLInterop binfmt rule, so `.exe` fails with "Exec format error"; this breaks fonts, the CA import and WT config (enable-systemd-wsl.sh:32-34). Do not create a duplicate `[boot]` section (:19-22).
- Use absolute `powershell.exe` paths when `appendWindowsPath=false` (configure-windows-terminal.sh:32-35). WT `settings.json` must already exist, so open WT once first (:14-15).
- `.ai/memory/wsl-no-mesh-bootstrap.md` records:
  - `sudo -v` hangs on a pts, so use `sudo -n -v`;
  - the 9P re-entry deadlock with `\\wsl.localhost` from PowerShell;
  - Protected Roots dialog: run it non-elevated;
  - starship `--bin-dir ~/.local/bin`;
  - p10k is absent on a non-TTY, so probe `whence p10k`.

**Third-party installers that edit your rc files**
- zinit always appends to the rc; redirect it with a throwaway `ZSHRC` (install-zinit.sh:6-14).
- atuin appends unconditionally (wsl/install-atuin.sh:13-19).
- atuin lives in `~/.atuin/bin`, which is off PATH (:2-3).

**Shell**
- Run chsh only after `.zshrc` is deployed. Fallback order: `sudo -n chsh`, then `usermod` (LDAP), then interactive. tmux caches `SHELL` (zsh-default-shell.sh:31-34, :48-63, :86-91).
- p10k instant prompt captures any output at startup (auto-update.zsh:14-20).

**TTY under the `| tee` pipe**
- `gh auth login` without a TTY polls immediately and gets `slow_down`, which gh treats as fatal (setup-identity.sh:15-25). The same pipe kills the brew prompt (mac/core.sh:12-14, setup.sh:437).

**Debian names and network**
- `batcat`/`fdfind` (shell-terminal/verify.sh:18-41).
- Corporate-network hangs: one attempt, bounded curl, circuit breaker (install-rust-bins.sh:14-22; docs/2026-08-20-soft-fail-*.md).

## 4. DX patterns

**Copy:**
- **Lifecycle contract.** `verify` is authoritative and never falls back to a passing `check` (custom.sh:34-40). `install()` is mandatory, otherwise `/usr/bin/install` runs instead (custom.sh:18-21).
- **Probe ladder.** verify, then manifest check, then driver check. Probes are functional ("the binary runs", not `dpkg -s`; foundation/wsl/core.sh:24-38). **`check()` is sudo-free** throughout, so doctor never prompts.
- **Markers.** Four drift states (install-state.sh:15-20). `--adopt` and `--health` are read-only. `--repair` reports every failure in one pass.
- **soft_fail.** Timeout, then `followup manual` (a list shown at the end), no marker, a cooldown.
- **Deploy modes.** overwrite/once/managed_block, perms, no-op if identical, keep 5 backups, envsubst `.template`, strip CRLF.
  - Refuse unfilled placeholders (deploy.sh:41-48).
  - An unmarked rc is backed up, and user lines go to `~/.zshrc.local` (deploy.sh:17-21, :440-470).
  - `managed_block` detects orphan markers (managed-block.sh).
- **Tombstone file** for removed config keys (`git/data/gitconfig.removed`).
- **Release fetch.** Tag via the `/releases/latest` redirect (no API limit), checksum, reject `..`, atomic mv, record the sha so rollback cannot delete a foreign binary (install-rtk.sh:14-29).
- **Lints as invariants**, worth porting: L15 bash 3.2, L16 marker case, L21 `grep -q` under pipefail, L06 inline secrets, L09 custom-script contract.
- **One profile list** with a consistency test.

**Avoid:**
- Eval-based YAML.
- Piping the engine through `tee`; it loses the TTY.
- Two logger APIs, one of which (`info`) prints to stdout (log.sh:6-31).
- The 64-71 exit-code zoo.
- Fake idempotency: WT `check` always returns 1 and `verify` always returns 0 (wsl/windows-terminal-config.sh:6-24).
- Self-update on shell login (`438025c` crashed zsh login).
- `deploy_one` defined twice with different signatures (deploy.sh:34, :474).
- Case-sensitive marker grep in secret.sh:482 while managed-block is case-insensitive.
- Leftovers: `--no-mesh` still parsed (setup.sh:58) after its "retire" commit `206c303`; `pecl-install.sh` has no callers; a stale `.worktrees/dx-profiles` that is already merged.

## 5. Tests

- Self-contained bash `*.test.sh` files (`tests/lib/assert.sh`) run by `tests/run-all.sh [filter]`.
  - About 58 unit and 97 integration files (13.7k LOC) plus Python tests.
  - Vitest for the menu.
  - Docker smoke test (`ci/smoke-test.sh`).
  - A manual WSL e2e gate (`tests/e2e/reinstall-shell-wsl-gate.ps1`).
- CI (`.github/workflows/lint.yml`): shellcheck, `bash -n`, manifest validation, the full suite.
- Mac logic is tested off-mac through env stubs (`EBM_FORCE_SUPPORTED`, `LAUNCH_WRAPPER_DRY_RUN`).
- Coverage:
  - strong: engine, yaml-parse, deploy, managed-block, secrets, uninstall, shell-terminal;
  - weak or none: apps, fonts/Nerd Font, foundation, ssh.

## 6. Git log

706 commits from 2026-04 to 2026-12. Only 2 reverts. One of them, `c7756c4`, notes that mdprobe update "is not idempotent".

Churn by commit scope:
- menu: 23 fix + 15 feat — the biggest sink, which supports dropping the TS menu;
- tmux: 12 fix (auto-attach shelved in docs/INACTIVE_FEATURES.md);
- code-server: 11 fix + 5 test;
- engine: 11 fix;
- ci: 14 fix.

Recurring themes: hangs and stalls (npx stdin, soft_fail watchdog holding the pipe, Docker smoke), fnm Node rc 127 in the npm/npx drivers, installers polluting rc files, `set -u` unbound variables, broken pipe. The most recent work was dx-profiles (`e391bd0` removed languages, DBs, web, Docker and TUIOS), the shared distro (`d8d144b`), and the secret env verb (#51).

## Questions the operator must answer

1. **Global Node.** mdprobe and atomic-skills need a global `npm`/`npx`, but D22 gives Node only per project. Which Node runs global tools?
2. **CLI tools list.** Does D42 shrink to the plan's 12, or keep forgit, dust, duf, gping, xh, sd and procs?
3. **tmux and herdr.** Today they are in workstation-default. Should they go default-off?
4. **SSH and identity.** Should SSH keygen plus the GitHub key upload, and `ssh-enroll` (peer trust list), become devstack steps?
5. **Vault types.** The vault needs a `login` integration type and `machines:` scoping (and `dest_resolver`) to replace mesh secrets. The plan lists only env-file, file, glob, json and env-token.
6. **Commands with no home.** Port, drop or leave to the operator: `mesh clean`, `wsl-compact.ps1`, `mesh ai`, `personal-clone`, uninstall/purge, and per-package autoupdate/upgrade?
7. **Shared image.** Is `MESH_SHARED_IMAGE` (a team distro with no personal secrets) a devstack concept?
8. **D80 scope.** The TCC launch-wrapper and the ghost-volume heal (currently broken) live only in code being dropped. Should D80 also record the dead re-harden dependency, and should the mac Tailscale MTU fix be persisted?
9. **mesh-guard.zsh** (redirects `claude` from mesh repos to the identity dir) is not covered by the plan. Keep or drop?
10. **Cleanup.** Should the stale `.worktrees/dx-profiles` and the `--no-mesh` / `pecl-install` leftovers be cleaned before archiving (D81)?
