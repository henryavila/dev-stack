#!/usr/bin/env bash
# Prepara a distro dos agentes (M0-D03, decisão 25 do escopo). Roda como root
# dentro da distro nova; o create.sh o chama. Idempotente: rodar de novo dá o
# mesmo resultado.
#
# Política de sudo (decisão do D03B): o usuário dos agentes não tem sudo, nem
# com senha. Root na distro monta o C: por drvfs e o disco de outra distro, e
# isso desfaria o isolamento. O e2e que precisa de sudo roda em distro
# descartável ou na VM do e2e, nunca nesta.
set -euo pipefail
set -E
unset CDPATH
export LC_ALL=C.UTF-8

PACKAGES=(git gh curl jq ca-certificates)
ROOT="/"
AGENT_USER="agent"

# shellcheck disable=SC2329 # chamada pelo trap ERR
on_err() {
  local s=$?
  trap - ERR
  printf 'erro: falha inesperada (código %d); a distro ficou pela metade\n' "$s" >&2 || :
  exit 2
}
trap on_err ERR

usage() {
  cat <<'EOF'
uso: setup.sh [--user <nome>] [--root <dir>]

Roda como root dentro da distro dos agentes: cria o usuário sem sudo, escreve
/etc/wsl.conf sem interop nem automount, instala git, gh, curl e jq e cria
~/code do usuário.

  --user <nome>  usuário dos agentes (padrão: agent)
  --root <dir>   raiz alternativa para os arquivos (só para teste)
EOF
}

die() {
  printf 'erro: %s\n' "$1" >&2
  exit 2
}

usage_error() {
  printf 'erro: %s; nada foi feito\n' "$1" >&2
  usage >&2
  exit 2
}

rooted() {
  if [ "$ROOT" = "/" ]; then
    printf '%s' "$1"
  else
    printf '%s%s' "${ROOT%/}" "$1"
  fi
}

parse_args() {
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --user)
        [ "$#" -ge 2 ] || usage_error "--user pede um nome"
        AGENT_USER="$2"
        shift 2
        ;;
      --root)
        [ "$#" -ge 2 ] && [ -n "$2" ] || usage_error "--root pede um diretório"
        ROOT="$2"
        shift 2
        ;;
      -h | --help)
        usage
        exit 0
        ;;
      *) usage_error "argumento desconhecido: $1" ;;
    esac
  done
  if [[ ! "$AGENT_USER" =~ ^[a-z_][a-z0-9_-]{0,31}$ ]] || [ "$AGENT_USER" = "root" ]; then
    usage_error "nome de usuário inválido: $AGENT_USER"
  fi
  [ -d "$ROOT" ] || usage_error "--root não é um diretório: $ROOT"
  if [ "$ROOT" = "/" ] && [ "$(id -u)" -ne 0 ]; then
    usage_error "precisa rodar como root"
  fi
}

# Linha do usuário em <root>/etc/passwd, ou vazio.
passwd_line() {
  local line
  [ -r "$(rooted /etc/passwd)" ] || return 0
  while IFS= read -r line; do
    if [ "${line%%:*}" = "$AGENT_USER" ]; then
      printf '%s' "$line"
      return 0
    fi
  done < "$(rooted /etc/passwd)"
}

ensure_user() {
  if [ -z "$(passwd_line)" ]; then
    useradd --root "$ROOT" --create-home --user-group --shell /bin/bash "$AGENT_USER"
    printf 'usuário %s criado\n' "$AGENT_USER"
  else
    printf 'usuário %s já existe\n' "$AGENT_USER"
  fi
  # Sem senha utilizável: sem login por senha e sem sudo com senha.
  usermod --root "$ROOT" --lock "$AGENT_USER"
  [ -n "$(passwd_line)" ] || die "useradd não registrou $AGENT_USER em /etc/passwd"
}

# Um só escritor do /etc/wsl.conf (AP-14): este script reescreve o arquivo
# inteiro, por troca atômica. O systemd fica ligado como na imagem do Ubuntu.
# Chaves conferidas no WslDistributionConfig.h do WSL: general.guiApplications
# tira o WSLg (clipboard do Windows) e gpu.enabled tira o 9p do DriverStore.
write_wsl_conf() {
  local conf tmp
  conf="$(rooted /etc/wsl.conf)"
  mkdir -p "${conf%/*}"
  tmp="$(mktemp "${conf}.XXXXXX")"
  cat > "$tmp" <<EOF
# Gerado por scripts/agent-distro/setup.sh da devstack. Não edite à mão:
# rode o setup de novo. Vale depois de wsl.exe --terminate desta distro.
[boot]
systemd=true

[interop]
enabled=false
appendWindowsPath=false

[automount]
enabled=false
mountFsTab=false

[general]
guiApplications=false

[gpu]
enabled=false

[user]
default=$AGENT_USER
EOF
  chmod 0644 "$tmp"
  mv -f "$tmp" "$conf"
  printf '%s escrito\n' "/etc/wsl.conf"
}

install_packages() {
  DEBIAN_FRONTEND=noninteractive apt-get update
  DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends "${PACKAGES[@]}"
}

ensure_code_dir() {
  local line uid gid home rest code
  line="$(passwd_line)"
  IFS=: read -r _ _ uid gid _ home rest <<< "$line"
  : "$rest"
  [ -n "$home" ] && [ "$home" != "/" ] || die "home inválido para $AGENT_USER"
  code="$(rooted "$home")/code"
  mkdir -p "$code"
  chown "$uid:$gid" "$code"
  chmod 0755 "$code"
  printf '%s/code pronto\n' "$home"
}

print_next_steps() {
  cat <<EOF

Próximos passos, à mão, como $AGENT_USER (o token nunca vai em argumento nem
em arquivo; cole-o só no prompt do gh):
  1. gh auth login --hostname github.com --git-protocol https
     escolha "Paste an authentication token" e cole o token fino, só com
     conteúdo e pull requests; o verify não mede o token: confira as
     permissões na página dele no GitHub, fora desta distro
  2. gh auth setup-git
  3. git clone https://github.com/henryavila/dev-stack ~/code/dev-stack
  4. saia da distro e, da SUA distro de trabalho, rode a cópia de root do
     verify, sem shell de login e com o ambiente limpo (o .bashrc, o .profile
     e o BASH_ENV daqui são do agente); precisa sair 0:
     wsl.exe -d devstack-agent -u $AGENT_USER --exec /usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin /bin/bash --noprofile --norc /usr/local/lib/devstack-agent/verify.sh
     (troque devstack-agent pelo --name usado no create.sh, se outro)
EOF
}

main() {
  parse_args "$@"
  install_packages
  ensure_user
  write_wsl_conf
  ensure_code_dir
  print_next_steps
}

main "$@"
