#!/usr/bin/env bash
# Cria a distro WSL dos agentes (M0-D03, decisão 25 do escopo). Roda na distro
# de trabalho do operador, com o interop ligado, e fala com o WSL só pelo
# wsl.exe. Ordem: instalar, copiar e rodar o setup.sh como root, terminar a
# distro para o /etc/wsl.conf valer e rodar o verify.sh como o usuário dos
# agentes. Sai com o código do verify.sh.
#
# Com --refresh (D05-91), numa distro que já existe, só recopia como root o
# verify.sh, o verify-sondas.sh e o vsock-probe.sh, lidos de um ref conferido
# (--ref, padrão refs/remotes/origin/main) pelo banco de objetos do git e
# nunca da árvore de trabalho, e roda o verify.sh do mesmo jeito. O ref é um
# nome completo ou um SHA completo do formato do repositório: um nome curto
# como origin/main, ou um SHA curto, o git resolve antes por uma tag que o
# agente pode publicar (refs/tags/origin/main). Não roda o setup.sh, não
# recria nem apaga a distro: o clone e o token do agente ficam.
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
MODE=create
REF="refs/remotes/origin/main"
REF_SET=0
STAGE=""
REFRESH_FILES=(verify.sh verify-sondas.sh vsock-probe.sh)

# shellcheck disable=SC2329 # chamada pelo trap ERR
on_err() {
  local s=$?
  trap - ERR
  printf 'erro: falha inesperada (código %d)\n' "$s" >&2 || :
  exit 2
}
trap on_err ERR
trap '[ -z "$STAGE" ] || rm -rf -- "$STAGE"' EXIT

usage() {
  cat <<'EOF'
uso: create.sh [--name <distro>] [--user <nome>] [--dry-run]
       create.sh --refresh [--ref <ref>] [--name <distro>] [--user <nome>] [--dry-run]

Cria a distro WSL dos agentes com Ubuntu 26.04, sem interop nem automount do
Windows, e roda o teste negativo (verify.sh) dentro dela.

  --name <distro>  nome da distro (padrão: devstack-agent)
  --user <nome>    usuário dos agentes (padrão: agent)
  --dry-run        imprime os comandos sem rodar nenhum
  --refresh        numa distro que já existe, só recopia como root o verify.sh,
                   o verify-sondas.sh e o vsock-probe.sh de <ref> e roda o
                   verify.sh; não roda o setup.sh nem recria a distro
  --ref <ref>      de onde o --refresh lê os três arquivos, pelo git, no clone
                   do diretório atual: nome completo (refs/...) ou SHA completo
                   (padrão: refs/remotes/origin/main)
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
      --refresh)
        MODE=refresh
        shift
        ;;
      --ref)
        [ "$#" -ge 2 ] && [ -n "$2" ] || usage_error "--ref pede um valor"
        REF="$2"
        REF_SET=1
        shift 2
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
  [ "$REF_SET" -eq 0 ] || [ "$MODE" = refresh ] || usage_error "--ref só vale com --refresh"
  [[ "$REF" == refs/* || "$REF" =~ ^[0-9a-f]+$ ]] ||
    usage_error "o ref precisa ser um nome completo (refs/...) ou um SHA completo: $REF"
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

# Verdadeiro quando a distro existe. O wsl.exe pode devolver UTF-16 e CRLF.
distro_exists() {
  local list status=0 line
  list="$(wsl.exe --list --quiet 2> /dev/null | tr -d '\000\r')" || status=$?
  [ "$status" -eq 0 ] || die "wsl.exe --list falhou (código $status); nada foi feito"
  while IFS= read -r line; do
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    [ "${line,,}" != "${NAME,,}" ] || return 0
  done <<< "$list"
  return 1
}

refuse_existing() {
  if distro_exists; then
    die "a distro $NAME já existe; nada foi feito (para recriar, remova-a antes com wsl.exe --unregister $NAME, que apaga tudo nela; para só atualizar a cópia de root, use --refresh)"
  fi
}

check_wsl() {
  if [ "$DRY_RUN" -eq 0 ] && ! command -v wsl.exe > /dev/null 2>&1; then
    die "wsl.exe não está no PATH; rode na distro de trabalho, com interop ligado"
  fi
}

check_inputs() {
  local f
  for f in setup.sh "${REFRESH_FILES[@]}"; do
    [ -r "$SCRIPT_DIR/$f" ] || die "$SCRIPT_DIR/$f não encontrado; nada foi feito"
  done
  check_wsl
}

# Lê os três arquivos do commit de $REF pelo banco de objetos do git, nunca da
# árvore de trabalho, para uma pasta temporária (apagada na saída).
# O nome completo é lido pelo show-ref --verify, que não tenta outros prefixos;
# o SHA tem de ter o tamanho do formato do repositório (40 no sha1, 64 no
# sha256), senão o git o resolve como nome de ref; objetos de troca (git
# replace) não valem, como no pre-push.
stage_from_ref() {
  local obj="$REF" sha f hexlen
  export GIT_NO_REPLACE_OBJECTS=1
  command -v git > /dev/null 2>&1 || die "git não está no PATH, e o --refresh lê o ref pelo git; nada foi feito"
  git rev-parse --git-dir > /dev/null 2>&1 || die "rode de dentro do clone da devstack; nada foi feito"
  case "$(git rev-parse --show-object-format 2> /dev/null)" in
    sha1) hexlen=40 ;;
    sha256) hexlen=64 ;;
    *) die "formato de objeto do repositório desconhecido; nada foi feito" ;;
  esac
  if [[ "$REF" == refs/* ]]; then
    obj="$(git show-ref --verify --hash "$REF" 2> /dev/null)" || die "ref não encontrado: $REF; nada foi feito"
  elif [ "${#REF}" -ne "$hexlen" ]; then
    die "o ref precisa ser um nome completo (refs/...) ou um SHA completo ($hexlen dígitos): $REF; nada foi feito"
  fi
  sha="$(git rev-parse --verify --quiet "$obj^{commit}")" || die "ref não encontrado: $REF; nada foi feito"
  STAGE="$(mktemp -d)"
  for f in "${REFRESH_FILES[@]}"; do
    git cat-file blob "$sha:scripts/agent-distro/$f" > "$STAGE/$f" 2> /dev/null ||
      die "scripts/agent-distro/$f ausente em $REF ($sha); nada foi feito"
  done
  printf 'recopiando de %s (%s)\n' "$REF" "$sha"
}

install_distro() {
  run - wsl.exe --install "$IMAGE" --name "$NAME" --no-launch ||
    die "wsl.exe --install falhou; confira wsl.exe --list --online e a versão do WSL"
}

copy_scripts() { # <pasta de origem> <arquivo...>
  local src="$1" f
  shift
  run - wsl.exe -d "$NAME" -u root --exec mkdir -p "$INSTALL_DIR" ||
    die "não foi possível criar $INSTALL_DIR na distro $NAME"
  for f in "$@"; do
    run "$src/$f" wsl.exe -d "$NAME" -u root --exec dd "of=$INSTALL_DIR/$f" status=none ||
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

# D05-91: atualiza a cópia de root de uma distro existente e roda o verify.sh.
refresh() {
  local status=0
  check_wsl
  stage_from_ref
  if [ "$DRY_RUN" -eq 0 ] && ! distro_exists; then
    die "a distro $NAME não existe; nada foi feito (para criá-la, rode o create.sh sem --refresh)"
  fi
  copy_scripts "$STAGE" "${REFRESH_FILES[@]}"
  run_verify || status=$?
  exit "$status"
}

main() {
  local status=0
  parse_args "$@"
  [ "$MODE" = create ] || refresh
  check_inputs
  if [ "$DRY_RUN" -eq 0 ]; then
    refuse_existing
  fi
  install_distro
  copy_scripts "$SCRIPT_DIR" setup.sh "${REFRESH_FILES[@]}"
  run_setup
  run - wsl.exe --terminate "$NAME" || die "wsl.exe --terminate $NAME falhou"
  run_verify || status=$?
  exit "$status"
}

main "$@"
