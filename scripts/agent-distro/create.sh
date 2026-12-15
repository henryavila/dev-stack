#!/usr/bin/env bash
# Cria a distro WSL dos agentes (M0-D03, decisão 25 do escopo). Roda na distro
# de trabalho do operador, com o interop ligado, e fala com o WSL só pelo
# wsl.exe. Ordem: instalar, copiar e rodar o setup.sh como root, terminar a
# distro para o /etc/wsl.conf valer e rodar o verify.sh como o usuário dos
# agentes. Sai com o código do verify.sh.
#
# A imagem vem de "wsl.exe --install <imagem> --name <nome> --no-launch": o WSL
# baixa o tar do manifesto oficial de distribuições e confere o SHA-256 que o
# manifesto publica, sem URL nem hash para manter aqui.
set -euo pipefail
set -E
unset CDPATH
export LC_ALL=C.UTF-8
# Saída do wsl.exe em UTF-8, não em UTF-16.
export WSL_UTF8=1

IMAGE="Ubuntu-26.04"
INSTALL_DIR="/usr/local/lib/devstack-agent"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NAME="devstack-agent"
AGENT_USER="agent"
DRY_RUN=0

# shellcheck disable=SC2329 # chamada pelo trap ERR
on_err() {
  local s=$?
  trap - ERR
  printf 'erro: falha inesperada (código %d)\n' "$s" >&2 || :
  exit 2
}
trap on_err ERR

usage() {
  cat <<'EOF'
uso: create.sh [--name <distro>] [--user <nome>] [--dry-run]

Cria a distro WSL dos agentes com Ubuntu 26.04, sem interop nem automount do
Windows, e roda o teste negativo (verify.sh) dentro dela.

  --name <distro>  nome da distro (padrão: devstack-agent)
  --user <nome>    usuário dos agentes (padrão: agent)
  --dry-run        imprime os comandos sem rodar nenhum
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

parse_args() {
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --name)
        [ "$#" -ge 2 ] || usage_error "--name pede um valor"
        NAME="$2"
        shift 2
        ;;
      --user)
        [ "$#" -ge 2 ] || usage_error "--user pede um valor"
        AGENT_USER="$2"
        shift 2
        ;;
      --dry-run)
        DRY_RUN=1
        shift
        ;;
      -h | --help)
        usage
        exit 0
        ;;
      *) usage_error "argumento desconhecido: $1" ;;
    esac
  done
  [[ "$NAME" =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$ ]] || usage_error "nome de distro inválido: $NAME"
  if [[ ! "$AGENT_USER" =~ ^[a-z_][a-z0-9_-]{0,31}$ ]] || [ "$AGENT_USER" = "root" ]; then
    usage_error "nome de usuário inválido: $AGENT_USER"
  fi
}

# Roda (ou, no --dry-run, imprime) um comando. $1 é o arquivo do stdin ou "-".
run() {
  local input="$1"
  shift
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '%q ' "$@"
    if [ "$input" != "-" ]; then
      printf '< %q' "$input"
    fi
    printf '\n'
    return 0
  fi
  if [ "$input" != "-" ]; then
    "$@" < "$input"
  else
    "$@" < /dev/null
  fi
}

# Recusa quando a distro já existe. O wsl.exe pode devolver UTF-16 e CRLF.
refuse_existing() {
  local list status=0 line
  list="$(wsl.exe --list --quiet 2> /dev/null | tr -d '\000\r')" || status=$?
  [ "$status" -eq 0 ] || die "wsl.exe --list falhou (código $status); nada foi feito"
  while IFS= read -r line; do
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    if [ "${line,,}" = "${NAME,,}" ]; then
      die "a distro $NAME já existe; nada foi feito (para recriar, remova-a antes com wsl.exe --unregister $NAME, que apaga tudo nela)"
    fi
  done <<< "$list"
}

check_inputs() {
  local f
  for f in setup.sh verify.sh verify-sondas.sh vsock-probe.sh; do
    [ -r "$SCRIPT_DIR/$f" ] || die "$SCRIPT_DIR/$f não encontrado; nada foi feito"
  done
  if [ "$DRY_RUN" -eq 0 ] && ! command -v wsl.exe > /dev/null 2>&1; then
    die "wsl.exe não está no PATH; rode na distro de trabalho, com interop ligado"
  fi
}

install_distro() {
  run - wsl.exe --install "$IMAGE" --name "$NAME" --no-launch ||
    die "wsl.exe --install falhou; confira wsl.exe --list --online e a versão do WSL"
}

copy_scripts() {
  local f
  run - wsl.exe -d "$NAME" -u root --exec mkdir -p "$INSTALL_DIR" ||
    die "não foi possível criar $INSTALL_DIR na distro $NAME"
  for f in setup.sh verify.sh verify-sondas.sh vsock-probe.sh; do
    run "$SCRIPT_DIR/$f" wsl.exe -d "$NAME" -u root --exec dd "of=$INSTALL_DIR/$f" status=none ||
      die "não foi possível copiar $f para a distro $NAME"
  done
}

run_setup() {
  local status=0
  run - wsl.exe -d "$NAME" -u root --exec bash "$INSTALL_DIR/setup.sh" --user "$AGENT_USER" ||
    status=$?
  if [ "$status" -ne 0 ]; then
    printf 'erro: setup.sh falhou (código %d) na distro %s; nada mais foi feito\n' "$status" "$NAME" >&2
    printf 'a distro ficou pela metade; para recomeçar: wsl.exe --unregister %s (apaga tudo nela)\n' "$NAME" >&2
    exit 2
  fi
}

# O verify roda sem shell de login e com o ambiente limpo: o .bashrc, o
# .profile e o BASH_ENV são do agente (docs/agent-distro.md).
run_verify() {
  local status=0
  run - wsl.exe -d "$NAME" -u "$AGENT_USER" --exec /usr/bin/env -i \
    PATH=/usr/sbin:/usr/bin:/sbin:/bin /bin/bash --noprofile --norc \
    "$INSTALL_DIR/verify.sh" || status=$?
  [ "$DRY_RUN" -eq 0 ] || return 0
  case "$status" in
    0) printf 'distro %s pronta; verify.sh ok\n' "$NAME" ;;
    2) printf 'verify.sh incompleto: algum item não pôde ser verificado; veja a saída acima\n' >&2 ;;
    *) printf 'verify.sh achou FALHA na distro %s; não a use\n' "$NAME" >&2 ;;
  esac
  return "$status"
}

main() {
  local status=0
  parse_args "$@"
  check_inputs
  if [ "$DRY_RUN" -eq 0 ]; then
    refuse_existing
  fi
  install_distro
  copy_scripts
  run_setup
  run - wsl.exe --terminate "$NAME" || die "wsl.exe --terminate $NAME falhou"
  run_verify || status=$?
  exit "$status"
}

main "$@"
