# 0039. Catálogo da workstation e cofre pessoal

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Estende os ADRs [0031](0031-cofre.md) e [0032](0032-php-e-catalogo.md).
- **Origem:** escopo v2, D51 e D52, "O que vem do mesh"; A1-M5, A5 e A19; decisões por padrão 2, 9, 10, 11, 12 e 14. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Medido em 2026-12-23, no Ubuntu 26.04

O `apt` tem, em versão recente: `zsh` 5.9, `fzf` 0.67, `ripgrep` 15.1, `fd-find` 10.3, `bat` 0.25, `eza` 0.23, `zoxide` 0.9, `git-delta` 0.18, `btop` 1.4, `du-dust` 1.2, `duf` 0.9, `gping` 1.20, `sd` 1.0, `procs` 0.14, `lazygit` 0.57, `neovim` 0.11, `mosh` 1.4 e `jq` 1.8. Não respondeu por `yazi`. A maior parte do catálogo vira pacote comum.

## Decisão

1. **`tools = ["fzf", "bat"]`** cita entradas de `catalog/tools/<id>.toml`, com um `driver`:

   | Driver | Campos | Observa |
   |---|---|---|
   | `apt` | `package`, `bin`, `link` | `<bin> --version` roda; `link` cria em `Data/bin` um atalho com o nome usual (`batcat` → `bat`, `fdfind` → `fd`) |
   | `release` | `url`, `sha256`, `bin`, `archive` | hash do binário e `--version` |
   | `git` | `url`, `commit`, `dir` | commit do clone |
   | `npm` | `package`, `version` | `mise exec node -- npm ls -g` |

   Ferramentas por `apt`: as medidas acima, mais `gh`, `wslu`, `tmux` (fora do padrão). Por `release`: `xh` v0.26.3 (`cbbf53bd76007d57d95e4bed8ba7fb3b7fcec22af4bdfc1ff119cd5de351e74f`, `xh-v0.26.3-x86_64-unknown-linux-musl.tar.gz`), `yazi` v26.9.1 (`9b9c39decccf8cb0ff53a7d637d38f8a79d93bbd0099f4ea9c619ef6bb392f5d`, `yazi-x86_64-unknown-linux-musl.zip`), `rtk` v1.4.0 (`de84bd34266d0bcf78b7a33c94e603611ad29df3eacf8cc24cec411466d141c9`, `rtk-x86_64-unknown-linux-musl.tar.gz`). Por `git`: `zinit`, `powerlevel10k`, `forgit`, com commit fixado pelo cartão. Por `npm`: `mdprobe`, `atomic-skills`.
   - **Instalador que edita arquivo de shell não é usado.** Os arquivos de shell são do `files`.
2. **Shell padrão:** `shell = "zsh"` no `profile.toml`, só depois de `~/.zshrc` existir; `usermod -s` como root.
3. **Fonte e terminal do Windows:** o adaptador `wsl` ganha `Font` e `TerminalFont`: fonte por usuário, sem administrador, e o campo da fonte no `settings.json` do Windows Terminal, com cópia do anterior. Fonte em `%LOCALAPPDATA%\Microsoft\Windows\Fonts`, com o registro em `HKCU\Software\Microsoft\Windows NT\CurrentVersion\Fonts`; o `settings.json` em `%LOCALAPPDATA%\Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState`. **Os três caminhos não foram medidos:** a `a1_m5` os prova. Sem o `settings.json`, `skip`. JSON com comentário que o devstack não sabe regravar é `action`, nunca reescrito.
4. **MTU do Tailscale:** `services.tailscale = { mtu = 1200 }` grava um drop-in do systemd. O login é ✋ do usuário.
5. **`env-token`:** itens do cofre com `env = "NOME"`, gravados juntos em `~/.config/devstack/secrets.env` (0600), no formato `export NOME='…'`. Quem o carrega é o arquivo de shell do perfil. É a única exceção ao "nunca em ambiente" do ADR 0004: é o shell da pessoa, a pedido dela, e o devstack não o passa a nenhum processo.
6. **`login`:** `check` e `run`. O `check` roda sem a sandbox, mas só com programa de uma lista do catálogo (`gh`, `npm`, `atuin`, `tailscale`). O `run` é interativo, só com terminal; sem ele, `action`.
7. **Migração do cofre pessoal** é um script do repositório pessoal, não do devstack: lê os arquivos decifrados pelo git-crypt, monta o rascunho e chama `vault capture`. A A19 roda com um fixture de git-crypt no container.
   - **Escrita dupla:** enquanto o Mac usa o mesh, `secrets/` continua. Um step do perfil compara os dois e sai 1 se divergem. Ele compara impressões digitais e não imprime valor.
8. **`devstack identity`** ganha a origem do perfil: `profile.toml` com `identity = "identity.age"` faz o `profile add` pedir a senha uma vez e importar.

## Nomes exportados

```go
package host // na porta Platform
Font(ctx context.Context, family string) (bool, error)
InstallFont(ctx context.Context, files map[string][]byte) error
TerminalFont(ctx context.Context) (FontState, error)
SetTerminalFont(ctx context.Context, family string) error
LoginShell(ctx context.Context, user string) (string, error)
SetLoginShell(ctx context.Context, user, shell string) error
ServiceMTU(ctx context.Context, unit string) (int, error)
SetServiceMTU(ctx context.Context, unit string, mtu int) error
type FontState struct{ Exists, Editable bool; Family string }
```

- `Font` e `InstallFont` recebem o conteúdo já conferido pelo SHA-256 do catálogo; no `linux` e no `macos`, os quatro de fonte devolvem `ErrUnsupportedPlatform`, e o item sai `skip`.
- Os drivers novos usam os campos que `domain.ToolDef` já tem (ADR 0032). `config.Catalog` ganha `Logins []string`.
- `env-token` e `login` são `vault-item/profile/<item>`; `shell` é `tool/shell`; a fonte é `tool/font`. Nenhum tipo de recurso novo.

## Como é verificado

`a5_perfil` (distro limpa, `doctor` verde), `a19_escrita_dupla`, `ferramentas_rodam` (cada `bin` com `--version`), `env_token_nao_vaza`, e `a1_m5` no runner Windows.

## Consequências

- Versão de ferramenta por `apt` segue a distro. As três por `release` seguem o devstack.
- tmux e herdr não entram no padrão.

## Alternativas descartadas

- **Homebrew no Linux:** segunda árvore de binários e de bibliotecas, para o que o `apt` já tem.
- **Ferramenta de linha de comando pelo mise:** funciona, mas o catálogo dele muda sem release nossa.

## Em aberto

Nenhum item.
