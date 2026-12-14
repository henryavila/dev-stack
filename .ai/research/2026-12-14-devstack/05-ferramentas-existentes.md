<!-- Pesquisa de 2026-12-14 para o plano da devstack: Ferramentas existentes e build vs buy. Relatório de um agente de investigação, só leitura. Fonte das conclusões em ../../plans/2026-12-14-devstack-escopo.md e ../../plans/2026-12-14-devstack-postmortem-mesh.md. -->

# devstack: prior art and build-vs-buy (Dec 2026)

Claims I confirmed on the web this session have a URL next to them. Claims marked **(mem)** come from memory and I didn't re-check them.

## 1. Runtime and version managers

**mise** ([hooks](https://mise.jdx.dev/hooks.html), [secrets](https://mise.jdx.dev/environments/secrets/), [features post, Mar 2026](https://jdx.dev/posts/2026-03-02-10-mise-features/))
- It has become the default in this space. Volta's README now says it is unmaintained and recommends migrating to mise ([volta](https://github.com/volta-cli/volta), issue #2080, Nov 2025), and the Thoughtworks Radar calls mise its recommended default.
- Ideas worth copying:
  - `mise.lock` stores versions, checksums and URLs, and `--locked` fails CI when the lock is stale.
  - `MISE_ENV` profiles layer `mise.<env>.toml` on top of the base file.
  - `[hooks]` has `enter`/`leave`/`cd`.
  - Tasks declare sources and outputs.
  - Downloads are verified with checksums, Cosign or SLSA.
  - Version files from other tools (`.nvmrc`, `.node-version`, `.tool-versions`) are honoured.
- **PHP on Linux is weak.** The registry maps `php` to `asdf:mise-plugins/asdf-php` and `vfox:mise-plugins/vfox-php` ([registry](https://docs.rs/crate/mise/2026.5.13/source/registry/php.toml)). Both compile from source, which needs about 20 `-dev` packages and takes minutes per version (mem). Neither manages FPM pools, systemd units or extensions the way Sury does.
- **Hybrid approach:** keep Sury for the PHP binaries and FPM. Then expose each version to mise with `mise link php@8.3 <dir-with-bin/php>` (mem: `mise link` registers an external install). That way `php = "8.3"` in `mise.toml` or `.tool-versions` resolves through mise. Node works well in mise as-is, using official binaries.
- **Verdict:** adopt as a dependency for Node and the generic CLI tools, and for PHP CLI version selection through `mise link`. Retire devstack's own shim layer. Keep Sury plus devstack-managed FPM for PHP itself.

**asdf** (rewritten in Go in v0.16, 2025, mem)
- Its plugin ecosystem is shell-based and slow.
- `.tool-versions` is the one format everything reads.
- **Verdict:** read `.tool-versions` and ignore the tool.

**proto** ([moonrepo.dev/proto](https://moonrepo.dev/proto))
- Its WASM/TOML plugin model is clean, but it has no first-class PHP plugin.
- **Verdict:** ignore. Copy the idea of plugins declared in TOML if devstack needs extensible "service recipes".

**fnm / volta**
- fnm is fast, Node-only and offers `--use-on-cd`. Volta is dead.
- **Verdict:** ignore both. Read `.nvmrc`/`.node-version` and `package.json` `engines`/`packageManager` (corepack).

## 2. Reproducible environments (Nix family)

**devenv 2.0** ([Mar 2026](https://devenv.sh/blog/2026/03/05/devenv-20-a-fresh-interface-to-nix/))
- It added a Rust process manager (replacing process-compose), a structured TUI, an LSP for `devenv.nix`, and calls the Nix C API. Version 2.0 shipped breaking changes with a [migration guide](https://devenv.sh/guides/migrating-to-2.0/).
- Lessons to copy: declare services and processes together with the language toolchain, give a TUI that shows structured progress instead of raw logs, and ship a migration tool with every schema break.

**devbox** ([jetify.com/devbox](https://www.jetify.com/devbox)) **and Flox** ([flox.dev](https://flox.dev))
- Both put JSON/TOML over Nix and hide the Nix language.
- Devbox's `devbox.json` plus `devbox.lock` and its "plugins" for MySQL/PHP/nginx are close to devstack's model (mem).

**Why teams avoid Nix**
- Learning curve and the Nix language, even under wrappers. One commentary says devenv "adds another layer" of complexity.
- Large `/nix/store` disk use and opaque build errors.
- Poor fit with PHP extensions built through `pecl`.
- Corporate macOS installs are hard (MDM, APFS volume).
- Debugging requires Nix knowledge (mem).

**Home-manager**
- Strong for dotfiles and user packages, but only if you already live in Nix.

**Verdict:** ignore all of these as dependencies. Copy three ideas: a lockfile, `plan`/diff before apply, and services and processes declared alongside tools.

## 3. PHP-specific local stacks

**Laravel Herd** ([herd.laravel.com](https://herd.laravel.com/))
- macOS and Windows only, with "no plans for a Linux version".
- Its UX is the benchmark: per-site PHP isolation, automatic `.test` with TLS, bundled services, and static PHP binaries. Its php.new/Herd Lite installs a standalone static PHP ([static-php-cli](https://static-php.dev)).
- **Verdict:** copy the UX.

**Lerd** ([github.com/lerd-env/lerd](https://github.com/lerd-env/lerd)): the closest direct competitor to devstack.
- Written in Go, a Herd clone for Linux and macOS, with WSL2 in beta through an `Install-Lerd.exe` wizard and `lerd wsl:setup`.
- PHP 8.1 to 8.6 run in rootless Podman containers by default; macOS can run PHP natively. Node versions come from `.nvmrc`, `.node-version`, `mise.toml` or `.tool-versions` through mise/nvm/fnm.
- `.test` DNS needs no sudo and no dnsmasq, with a `*.localhost` opt-out.
- Per-project `.lerd.yaml`, a service "store", and a web UI.
- **Verdict:** study it closely before building further. It already covers most of devstack's scope. The main difference is containers versus host.

**DDEV** ([WSL2 guide](https://ddev.com/ddev-local/ddev-wsl2-getting-started/), [browsers](https://docs.ddev.com/en/stable/users/install/configuring-browsers/))
- Its WSL TLS pattern is the reference: set `CAROOT` on Windows and add `WSLENV=CAROOT/up`, so WSL shares the Windows mkcert CA. Run `mkcert -install` on both sides. Firefox keeps its own trust store.
- `ddev utility tls-diagnose` (v1.25.2+) checks CAROOT, WSLENV and certificate validity.
- `*.ddev.site` is public wildcard DNS pointing at 127.0.0.1, so no hosts edits are needed (mem; it breaks behind DNS-rebind protection and offline).
- `config.yaml` merged with `config.*.yaml` overrides, plus hooks and custom commands.
- **Verdict:** copy the TLS diagnostics, the override files and hooks.

**valet-linux / Valet Linux+** ([cpriego](https://cpriego.github.io/valet-linux), [genesisweb](https://github.com/genesisweb/valet-linux-plus))
- Host-based with nginx, dnsmasq and FPM, which is exactly devstack's model. Maintenance is now spread across several community forks.
- Known pain points: dnsmasq conflicts with systemd-resolved, and NetworkManager variance across distros (mem).
- **Verdict:** copy the per-site driver idea (framework detection) and avoid owning system DNS.

**FlyEnv** ([github.com/xpf0000/FlyEnv](https://github.com/xpf0000/FlyEnv))
- A GUI that runs on Linux, macOS and Windows, with multi-PHP FPM and automatic Node/PHP switching on `cd`.
- **Verdict:** ignore. It is useful only to show users expect version switching on `cd`.

**Lando and Sail**
- Docker-first, so they don't match the host-native goal.
- **Verdict:** ignore. Offer a container backend at most as an escape hatch.

## 4. Dotfiles

**chezmoi** ([age docs](https://www.chezmoi.io/user-guide/encryption/age))
- age with multiple recipients and identities, and Go templates keyed on OS and host.
- `run_once_` and `run_onchange_` scripts re-run only when the SHA256 of the rendered content changes. Scripts must be idempotent.
- `.chezmoiexternal` pulls archives and git repos. `chezmoi managed`, `diff` and `apply` follow a declarative target-state model.
- **Verdict:** adopt as an optional dependency for the personal profile (`chezmoi init --apply <repo>`). Don't rebuild templating. Copy the `run_onchange` content-hash semantics into devstack's own hooks.

**yadm**
- A git wrapper with `##os.Linux` alternate files and gpg/openssl encryption.
- **Verdict:** ignore.

**Dotbot**
- A YAML symlink map; simple and auditable.
- **Verdict:** ignore. chezmoi already covers it.

## 5. Team secret sharing

**sops + age** ([key mgmt](https://getsops.io/docs/usage/key-management/))
- `.sops.yaml` `creation_rules` hold per-path recipient lists.
- `sops updatekeys` re-wraps only the data key when members change.
- Values are encrypted per key, so diffs stay readable. It supports dotenv, JSON, YAML and binary files.
- **Verdict:** copy the model, or use the format directly for structured files.

**dotenvx** ([encryption](https://www.dotenvx.com/docs/quickstart/encryption))
- Uses ECIES. The public key sits in `.env`, so anyone can add secrets. The private key lives in `.env.keys` or `DOTENV_PRIVATE_KEY_<ENV>`.
- It still relies on one shared private key per environment, so there is no per-member identity. Team features are paid (Ops).
- **Verdict:** ignore. Its "encrypt without being able to decrypt" idea is still worth copying.

**git-crypt** (mem)
- GPG, transparent smudge/clean filters, and no practical way to revoke a member.
- **Verdict:** avoid.

**fnox** ([github.com/jdx/fnox](https://github.com/jdx/fnox), from the mise author)
- `fnox.toml` holds age-encrypted values with a `recipients` list, and also supports YubiKey/FIDO2 and KMS.
- It can mix in remote providers (1Password, Bitwarden, Infisical, Doppler, Vault) per secret, with profiles and `fnox exec`.
- **Verdict:** the strongest "build on top" candidate for env-style secrets. It fits naturally next to mise. It does not handle file payloads such as `auth.json` mapped to project paths.

**Infisical, Doppler, 1Password (`op inject`/`op run`), Bitwarden Secrets Manager (`bws run`)**
- SaaS or self-hosted. Reference syntax such as `{{ op://vault/item/field }}` keeps secrets out of the repo.
- **Verdict:** add pluggable "resolver" references, not core dependencies.

**Teller**
- CNCF moved it to Archived in May 2025 ([cncf](https://www.cncf.io/projects/teller/)).
- **Verdict:** ignore.

**Passphrase-based age vs per-member recipients**

| | Passphrase (scrypt) | Per-member recipients (X25519 / SSH ed25519, e.g. `github.com/<user>.keys`) |
|---|---|---|
| Onboarding | Hand over one passphrase out of band | Add a public key, then re-wrap |
| Offboarding | Change the passphrase, re-encrypt everything, tell everyone | Remove the key and re-wrap. Then **rotate the real credentials anyway**, because git history keeps the old ciphertext |
| Audit / attribution | None | Per member; hardware keys possible (age-plugin-yubikey, TPM, Secure Enclave) |
| age constraint | The scrypt stanza must be the **only** recipient (mem), so it can't be mixed with keys | Mix freely, including an offline "break-glass" recovery key |

Recommended split: team vault uses recipients only. Personal vault uses one identity per user, with a passphrase allowed only to wrap that identity for bootstrapping on a new machine.

## 6. Machine provisioning UX

**Brewfile** ([docs](https://docs.brew.sh/Brew-Bundle-and-Brewfile); bundle is now merged into Homebrew/brew)
- Copy the verb set: `dump`, `check` (non-zero exit on drift), and `cleanup` (removes unlisted items, only with `--force`).
- **Verdict:** adopt on macOS later for system packages. Copy the verbs now.

**Ansible**
- Copy its idempotent tasks, the "ok/changed/failed" summary, and `--check --diff`.
- **Verdict:** too heavy as a dependency. Copy the ideas.

**mise + brew bundle**
- The common 2025–26 split: brew or apt for system libraries and services, mise for language runtimes. devstack's job is the glue: services, TLS, sites, secrets.

**WinGet configure / DSC v3** ([dscv3](https://learn.microsoft.com/en-us/windows/package-manager/winget/dscv3))
- DSC v3 is a standalone CLI, and v3.2 added `--what-if`. Dev Home was archived in June 2025 ([repo](https://github.com/microsoft/devhome)), so don't target it.
- **Verdict:** ship a `configuration.winget` for the Windows-side prerequisites (WSL, Terminal, fonts, browser). Run it from WSL as `winget.exe configure -f …`.

## 7. WSL specifics

- **Networking** ([networking](https://learn.microsoft.com/en-us/windows/wsl/networking))
  - Mirrored mode is set in `.wslconfig` `[wsl2] networkingMode=mirrored` and needs Windows 11 22H2+.
  - It shares localhost in both directions. There are known breakages with VPNs and Docker Desktop, and reports of interfaces vanishing (issues #10731, #11369).
  - The default NAT mode with `localhostForwarding` already makes Windows to 127.0.0.1:443 reach WSL nginx. So support both modes and detect which one is active; don't require mirrored.
- **`/etc/wsl.conf`** ([wsl-config](https://learn.microsoft.com/windows/wsl/wsl-config))
  - `[boot] systemd=true` (then `wsl --shutdown`).
  - `[network] generateHosts=false` if devstack writes `/etc/hosts` (mem; otherwise WSL overwrites it).
  - `[interop] appendWindowsPath=false` stops Windows `node`/`php` from shadowing the Linux ones and speeds up the shell.
  - User units need `loginctl enable-linger`.
  - Plan for WSL idle shutdown (`vmIdleTimeout`) killing workers (mem).
- **Trusting the CA on Windows**
  - Use DDEV's shared-`CAROOT` pattern, or run `certutil.exe -user -addstore Root ca.crt` from WSL interop. The user store needs no admin but shows one confirmation dialog (mem).
  - Firefox needs the `ImportEnterpriseRoots` policy or its own NSS import (mem).
- **Hosts and DNS**
  - Editing the Windows hosts file needs elevation for each change, so batch the edits and elevate once.
  - Alternatives that remove hosts edits:
    - `*.localhost`, which Chrome, Edge and Firefox resolve to loopback and treat as a secure context; Safari does not ([MS docs](https://learn.microsoft.com/aspnet/core/test/localhost-tld)). Server-side curl inside WSL still needs `/etc/hosts` or systemd-resolved.
    - A public wildcard domain, as DDEV does.
    - A Windows NRPT rule for `.test` pointing at a local resolver (mem; worth a prototype).
  - Lerd claims sudo-free `.test`; check how it does it.

## 8. Build vs buy by subsystem

| Subsystem | Recommendation |
|---|---|
| **Version management** | **Buy: mise.** Node, Composer and global CLIs via mise. PHP: Sury packages plus devstack-generated FPM pools and nginx upstreams, with the CLI exposed to mise through `mise link`. Delete the custom per-folder shims; use mise `activate`, which has shims for IDEs. Have devstack write `mise.toml` and `.tool-versions`, and read them. |
| **Services** | **Build a thin layer.** apt and systemd on the host (one major version per service), described as recipes (package, unit, health check, ports). Add an optional Podman Quadlet backend (container defined as a systemd unit, mem) for a second MySQL/Postgres major, the way Lerd uses Podman. Workers: generated systemd user units with linger. |
| **TLS/DNS** | **Build in Go**, or use the mkcert library pattern. The CA can be about 200 lines of `crypto/x509`, and mkcert's last release is old (mem). Copy DDEV's CAROOT/WSLENV approach and its `tls-diagnose`. Default to `.test` plus managed hosts files (one elevation per batch). Offer `.localhost` as a zero-config mode. |
| **Dotfiles / profile** | **Buy: chezmoi** for files and templates. devstack's profile becomes a list of tools (mise global plus apt), plus "chezmoi repo = X". |
| **Secrets vault** | **Hybrid.** Keep devstack's capture/apply/status UX, mapping files to project paths, since that is the product's value. Rebuild the storage on the `filippo.io/age` Go library, per-member recipients, a recipients file in the repo, and a sops-style data-key re-wrap. Optionally use the sops format for structured files and fnox or `op://` references for env values. Status should compare keyed HMACs of the plaintext, never the plaintext itself. |
| **TUI** | **Build (keep Bubble Tea).** devenv 2.0 and Lerd show that a structured progress TUI or UI is a differentiator. Move the bash engine into Go behind the TUI step by step: 34k lines of bash is the biggest long-term risk. |

## 9. Design principles for the project config (`.devstack/`)

1. **Declare requirements, not installs.** For example `php = "^8.2"` or `services.mysql = ">=8.0"`. The host computes the union across registered projects and reports conflicts explicitly, in the style of `plan`/`--what-if` (DSC, Ansible `--check --diff`).
2. **Reuse existing sources of truth; don't duplicate them.** Read `composer.json` `require.php`, `package.json` `engines`/`packageManager`, `.nvmrc`/`.node-version`/`.tool-versions`/`mise.toml`. Lerd and mise both do this. The devstack file should only override.
3. **One format with a published JSON Schema.** TOML, like mise and proto, or YAML, like DDEV and Lerd. Register the schema in SchemaStore for editor completion. Run `devstack validate` with JSON-path errors plus semantic checks (port clashes, unknown service, version not available on Sury).
4. **Versioning.** Use an explicit `schema = 1` and a `min_devstack = "x.y"` field, as mise's `min_version` and DDEV's version constraint do. Ship `devstack config migrate` with every breaking change, as devenv 2.0 did.
5. **Layering.** Commit `devstack.toml`. Keep `devstack.local.toml` gitignored, and allow profile overlays `devstack.<env>.toml` (mise `MISE_ENV`, DDEV `config.*.yaml`).
6. **Two lock artifacts.**
   - A committed project lock: resolved runtime versions and checksums, like `mise.lock`, with `--locked` in CI.
   - A host state file: what devstack installed and which project needs it. This enables Brewfile-style `check`/`cleanup` and garbage collection when a project is unregistered, like Nix GC roots.
7. **Secrets only by reference.** Use `vault://team/<proj>/.env`, `op://…` or `fnox:` references, and never store values in the config.
8. **Escape hatches, bounded.**
   - Lifecycle hooks (`post_apply`, `enter`), raw nginx/FPM snippet includes, and custom service recipes.
   - Hooks re-run on a content hash, like chezmoi's `run_onchange_`, must be idempotent, and are listed in `plan` output.
9. **Idempotent apply with a summary.** Report ok/changed/failed per resource, and provide `doctor` and `tls-diagnose` style self-checks.
