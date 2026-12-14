<!-- Pesquisa de 2026-12-14 para o plano da devstack: Inventário do <repo-pessoal> e migração dos segredos. Relatório de um agente de investigação, só leitura. Fonte das conclusões em ../../plans/2026-12-14-devstack-escopo.md e ../../plans/2026-12-14-devstack-postmortem-mesh.md. -->

# <repo-pessoal>: what's in it and how it moves to devstack

The investigation was read-only. I printed no secret values; key names and structure only. Repo: `~/<repo-pessoal>`, 794 commits, `main` matches `origin/main` (last commit 2026-11-12), worktree clean.

## 1. Structure

| Path | What it is |
|---|---|
| `AGENTS.md` | Points to `CLAUDE.md` |
| `CLAUDE.md` | Status contract (`.ai/memory/PROJECT_STATUS.md`) and repo-routing rules. **All AI governance for both repos lives here**; mesh-workstation has none (`CLAUDE.md`:47-51). It also holds the `atomic-skills` status gate. |
| `README.md` | 26 KB, still titled "dotfiles"; has sections on Claude sync, SSH keys and `once`/`managed_block` |
| `deploy.map` | `src \| dst \| mode \| perms`. Modes: `overwrite` (default; makes `.bak-<ts>` and refuses an unmanaged rc file), `once`, `managed_block`. Default perms 0644. Defined at `deploy.map`:9-30. |
| `install.sh` | Glue only. Sources `~/.config/mesh/config.env`, then workstation `env/log/deploy.sh`, then `deploy_map` (:56), then installs the template-check pre-commit hook (:61), then `mesh secret deploy` (:67-69) |
| `extensions/` | Plugins for the mesh CLI: `mesh.sh`, `code-server` (impl is 1148 lines), `tableplus.sh` (314) plus `tableplus_sync.py` (801), and `ai.sh` with private defaults (`MESH_AI_AGENT=grok`, per-agent flags such as `--dangerously-skip-permissions`) |
| `claude/` | 3 ADRs, `manifest/{shared.json,mcps-user.sh,oauth-mcps.md,snapshots/}`, `stignore/`, `scripts/` (snapshot/replicate/promote, plus the deprecated claude-mem sync) |
| `codex/config.toml` | Codex config, deployed with mode 0600 |
| `code-server/` | `settings.json` and `extensions.txt`, read by the workstation's `topics/remote-access/mac/code-server.sh` |
| `config/` | htop, lazygit, btop, eza, nvim, claudebar, `mesh-status.conf.example`, `autoupdate.default.{maquina-trabalho,mac,example}`, `tuios-{hosts,peers}.json` (dead since cafa795) |
| `git/` | `gitconfig.local` (name, email, delta, credential helpers) and `gitignore_global` |
| `iterm2/font.json` | Font size 20 and ligatures |
| `shell/` | zshrc/bashrc `.local`, `p10k.zsh`, `aliases.sh`, `mesh-guard.zsh`, `auto-update.zsh`, and 4 `*.list` files (ai-pinned, mesh-repos, personal-repos, zinit-uninstall) |
| `ssh/` | `config` (hosts mac, mac-ts, maquina-trabalho, maquina-3, maquina-3-wsl), `authorized_keys` (46 lines), `peers.list` |
| `sync/syncthing-mesh.yaml` | mac is the hub; **`folders: []`** (:47), so it syncs nothing |
| `scripts/auto-update.conf` | Stale: still points at `dev-bootstrap`/`dotfiles` |
| `tests/` | 7 live suites (tableplus, claude-sync, dx-profile, code-server-impl, …) and about 14 `.deferred-phase-7b` |

**Runtime footprint on this machine:**
- `~/.config/mesh/`: `config.env`, `params.env`, `selections.list` (14 bundles), `removals.list`, `mesh-status.conf`.
- `~/.local/state/mesh/`: `installed/*.env` stamps, **`secrets.env`** (0600, the deployed token store), `tableplus/import.tableplusconnection`.
- `~/Sync/mesh-status/maquina-trabalho.json`.
- `~/.local/state/dotfiles/mesh-history/`: about 40 mesh-snap JSON files.

## 2. Secrets

- **`.gitattributes`:1-5** (block managed by mesh): `secrets/** filter=git-crypt`, with `secrets/manifest.yaml` and `secrets/.gitattributes` excluded. That `secrets/.gitattributes` file does not exist.
- `filter.git-crypt.required=true` is set in `.git/config`.
- **This machine (`maquina-trabalho`) is UNLOCKED.** `.git/git-crypt/keys/default` is present and the files are cleartext in the worktree. The git-crypt binary is at `/home/linuxbrew/.linuxbrew/bin/git-crypt`.
- **Encrypted files:** `secrets/composer/auth.json`, `secrets/npm/npmrc`, `secrets/secrets.env`, `secrets/tableplus/library.json`.
- **Manifest format** (`secrets/manifest.yaml`): `integrations.<id>: {tier, type: file|env-token, source, dest_path | dest_resolver+dest_file, perms, key, description, machines:[…]}`. The `machines:` filter is in `secrets-manifest.sh`:9.
- **Resolvers** (`mesh-workstation/scripts/lib/secrets-resolve.sh`:67): composer-home, npm-home, xdg-config, home.
- **Env-token store:** `secrets/secrets.env` holds `export K=v` lines and is deployed to `~/.local/state/mesh/secrets.env` (`secret.sh`:45). It is loaded via `mesh secret env --install`.

| Item | Contents (structure only) | Class |
|---|---|---|
| composer-auth | `http-basic` for 7 paid Filament-ecosystem hosts, plus `github-oauth` for github.com | Mixed: http-basic **could be team**; github-oauth **personal**. Needs a per-key split. |
| npmrc | npmjs token plus a HOME-relative `prefix=` line | Token **personal**. `prefix` is config, not a secret. |
| `NGROK_AUTHTOKEN`, `NOTION_TOKEN`, `MOSHI_PAIRING_TOKEN` | env-token | **Personal**. Moshi becomes orphaned when moshi-hook is dropped. |
| `FORGE_API_TOKEN`, `CLOUDFLARE_DEV_API_TOKEN`, `CLOUDFLARE_DEV_ACCOUNT_ID` | env-token | **Could be team**; the account ID is not a secret |
| TablePlus `library.json` | **Not in the manifest.** 12 connections (MySQL 4, PG 2, Redis 2, MSSQL, Mongo, MariaDB, SQLite) | Mixed: corporate DBs could be team. Contains machine-local fields (`DatabasePath`, `TlsKeyPaths`, `Recently*`). |
| git-crypt key, `~/.claude/.credentials.json`, OAuth MCP tokens, SSH private keys, gpg key, atuin, gh | Not in the repo | **Machine-local, must never travel** |

## 3. Mapping to devstack module kinds

| Source | → kind | Fit |
|---|---|---|
| `deploy.map`:37 ssh/config, :40-54 git/shell/config (14 lines) | `files overwrite` | OK. `aliases.sh` goes to 2 destinations (:46-47), so `files` needs multiple dst. |
| `deploy.map`:38 authorized_keys | `files managed_block` 0600 | OK |
| `deploy.map`:56 codex/config.toml | `files overwrite` 0600 | **Does not fit.** Codex rewrites `[projects]` and `[hooks.state]`, and the file hard-codes `<home do Mac>/...` and `<volume externo>/...` (lines 14, 55-99). Use `once` or a template. |
| `deploy.map`:58-63 claude manifest, stignore, 3 scripts | `files` (0755) | The stignore is already dead (Syncthing has no folders). Drop it. |
| `deploy.map`:65 claudebar | `files` | OK |
| `deploy.map`:66 mesh-status.conf `once` | none | Drop (mesh-status is removed) |
| composer-auth | `vault file` | Needs the **composer-home resolver** (path differs by OS). Use `json` if team and personal are split. |
| npmrc | `vault file` | OK. Better: `files managed_block` for `prefix` and vault for the token. |
| 6 env-tokens | `vault env-token` → `~/.config/devstack/secrets.env` | OK (D31) |
| TablePlus | `vault file` plus a **`step`** | Ingest, merge and RNCryptor re-export with a passphrase prompt is not a vault source |
| Files read by the workstation by path but **absent from `deploy.map`**: `iterm2/font.json`, `code-server/*`, `autoupdate.default.*`, `ssh/peers.list`, `mesh-guard.zsh`, `auto-update.zsh`, the `*.list` files | `files` / `step` (`personal-repos.list` → a clone step) / drop | This is an implicit contract and must be made explicit |
| `extensions/` (ai defaults, tableplus, code-server) | `profile.env` / `step` / drop | No devstack equivalent |
| Manifest `machines:` filter, `tier`, and the `login` secret type (`secret.sh`:12) | none | **Missing from the plan** |

## 4. Claude, Codex and AI config

**What actually works today:**
- `shared.json`: 1 marketplace and 3 plugins.
- `claude-snapshot`, `claude-replicate` and `claude-promote`: run by hand.
- `mcps-user.sh`: context7 only.
- `oauth-mcps.md`: per-machine re-auth instructions.
- claudebar config, codex config, the `MESH_AI_*` defaults and `ai-pinned.list`.

The Syncthing/`.stignore` sync is **already inert** (`folders: []`), and claude-mem sync was removed in 685b92d.

**What would be lost:**
1. Nothing replicates `~/.claude/CLAUDE.md`, `settings.json`, hooks, skills, rules or agents. They are not in this repo, and Syncthing is off. Your global delegation rules live in that `~/.claude/CLAUDE.md`, so today they are not replicated at all.
2. The claude-code CLI install, moshi-hook and claude-mem bundles. The claude-mem scripts, tests and ADR 002 become dead code.
3. `mesh ai` (the herdr launcher) and its private defaults.

**Proposal:** `files` for `~/.claude/CLAUDE.md` and `settings.json`, plus a `step` that runs `claude-replicate --apply` and `mcps-user.sh`.

## 5. macOS-specific bits (for the Mac adapter and D80)

- `iterm2/font.json`, read by the workstation's `iterm2-font-profile.py`.
- `config/autoupdate.default.mac`.
- `code-server/settings.json` (the mac code-server topic).
- The `/Users` and `/Volumes` paths in `codex/config.toml`.
- `CLAUDE.md`:45 and `install.sh`:24-27: the workstation lives at `<volume externo>/code`.
- composer-home differs between Linux and Mac.
- mac is the Syncthing hub.
- `docs/onboard-mac.md`: brew prefix, Keychain with gh, `/etc/shells` before chsh, iTerm2 vs Terminal.app.
- `.ai/memory/feedback_*` files on brew custom prefix, launchdaemon phantom volumes, TCC, mosh exec PATH, bash 3.2, pecl/mysql keg-only. These are the sources for D80.

## 6. Risks moving from git-crypt to age

- **Where the key is:** the plan says the Mac is needed, but **maquina-trabalho already holds the key and cleartext**, so the migration could run here. That conflicts with the spec rule "never run `unlock` on `maquina-trabalho`" (`docs/2026-06-02-secrets-layer-spec.md`:212), which was broken on purpose on 2026-06-15 (`PROJECT_STATUS.md`:1107). The key also sits in 1Password as base64 (spec:205), and probably on mac and maquina-3.
- **Mac is coupled to these files:** the Mac stays on mesh until F9. Its `mesh secret deploy` reads `secrets/*` from git-crypt and now fails with rc≠0 when the files are missing or locked. Auto-update pulls `<repo-pessoal>` on login. If `secrets/` is deleted from `main`, the Mac breaks. A **dual-write period** is needed (keep `secrets/` until F9, or pin the Mac to a branch).
- **Old ciphertext stays in history:** it remains decryptable with the git-crypt key forever. Rotate the tokens or accept that.
- **Removing the filter safely:** drop the `.gitattributes` block and `git rm secrets/` **in the same commit**, then unset `filter.git-crypt.*` in every clone. Otherwise there is a risk of committing cleartext or a smudge failing (`required=true`).
- **The pre-commit hook will break:** `.git/hooks/pre-commit` (workstation template-check plus the encryption guard) depends on mesh-workstation. Once that repo is archived, the hook breaks or blocks commits, so it must be uninstalled.
- **Passphrase-only age:** one shared passphrase, no per-person revocation for the team vault.
- **Rollback:** tag the last git-crypt commit and keep the key in 1Password until A5 has passed on 2 machines.

## 7. `git log` highlights

- fd08406, d669a25, cafa795: dx-profiles cut (services and TUIOS removed).
- 685b92d: claude-mem removed from sync.
- ab99cdc, f383342, 82521f3, 7af5d1f: secret adds (Cloudflare, Notion, Forge).
- 47372b2: Moshi iPhone pubkey replicated.
- 39ac6fa and others: TUIOS work, now cancelled.
- eb950a0: TablePlus library.
- c89bdbe, 5456061: npmrc and composer moved into git-crypt.
- 8743c20: lesspipe fix.

## Questions the operator must answer

1. May maquina-trabalho (a corporate machine) hold the personal vault? If not, `<repo-pessoal>` needs per-machine item filtering (an equivalent of `machines:`), and this clone should be re-locked.
2. Split composer `auth.json`: http-basic into the team vault and github-oauth into the personal one?
3. Do Forge, Cloudflare-dev and the corporate TablePlus connections go to the team vault or stay personal?
4. Rotate all 6 tokens and the npm/composer credentials after the migration, given the ciphertext left in history?
5. How long does dual-write last: does the Mac keep reading `secrets/` (git-crypt) until F9?
6. How is the age vault unlocked: one passphrase, or age recipients (an SSH or age key per machine) for revocation?
7. Should devstack replicate `~/.claude/CLAUDE.md`, `settings.json`, hooks and skills (via `files`) now that Syncthing is off? Keep `claude-replicate`, `mcps-user.sh` and claudebar?
8. Is `codex/config.toml` dropped, made `once`, or turned into a template (it has hard-coded Mac paths)?
9. Is the TablePlus merge/export kept as a `step` (Python plus RNCryptor), or reduced to a plain file?
10. Is the `MOSHI_PAIRING_TOKEN` dropped along with moshi-hook? What replaces `mesh ai` and its defaults?
11. Are the dead pieces deleted (code-server, tuios, syncthing yaml, mesh-status, stale `auto-update.conf`, claude-mem scripts and tests), or kept until the Mac moves?
12. Do the AI governance files (`CLAUDE.md`, `.ai/memory`, `.atomic-skills`) stay in `<repo-pessoal>` or move to `devstack`/`app-a`?
