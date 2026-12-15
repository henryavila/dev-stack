#!/usr/bin/env bash
# Teste negativo da distro dos agentes (M0-D03, decisão 25 do escopo).
# Roda dentro da distro devstack-agent, como o usuário dos agentes, e confere
# que dali não se alcança o Windows, outra distro nem a administração do repo.
#
# Saída por item: "ok", "FALHA" ou "não verificado".
# Códigos: 0 tudo ok; 1 algum item em FALHA; 2 nenhuma FALHA, mas algum item
# não verificado, ou erro de uso ("nada foi verificado").
set -euo pipefail
set -E
unset CDPATH
export LC_ALL=C.UTF-8

REPO_SLUG="henryavila/dev-stack"

# shellcheck disable=SC2329
on_err() {
  local s=$?
  trap - ERR
  printf 'erro: falha inesperada (código %d); nada foi verificado\n' "$s" >&2 || :
  exit 2
}
trap on_err ERR

usage() {
  cat <<'EOF'
uso: verify.sh [--root <dir>] [--path <PATH>]

Confere, de dentro da distro dos agentes, que wsl.exe e cmd.exe não estão no
PATH, que nenhuma unidade do Windows está montada, que o interop está
desligado, que /mnt/wsl não abre arquivos de outra distro, que o usuário não
vira root sem senha e que o gh autenticado não tem admin no repositório.

  --root <dir>   raiz alternativa do sistema de arquivos (só para teste)
  --path <PATH>  PATH usado para procurar os executáveis (só para teste)
EOF
}

usage_error() {
  printf 'erro: %s; nada foi verificado\n' "$1" >&2
  usage >&2
  exit 2
}

ROOT="/"
SEARCH_PATH="${PATH:-}"
FAILS=0
UNVERIFIED=0

# Resultado de um item: <ok|falha|nv> <descrição> [detalhe]
report() {
  local kind="$1" label="$2" detail="${3:-}"
  case "$kind" in
    ok) printf 'ok: %s\n' "$label" ;;
    falha)
      printf 'FALHA: %s: %s\n' "$label" "$detail"
      FAILS=$((FAILS + 1))
      ;;
    nv)
      printf 'não verificado: %s: %s\n' "$label" "$detail"
      UNVERIFIED=$((UNVERIFIED + 1))
      ;;
  esac
}

# Caminho dentro da raiz escolhida: rooted /proc/mounts -> <root>/proc/mounts.
rooted() {
  if [ "$ROOT" = "/" ]; then
    printf '%s' "$1"
  else
    printf '%s%s' "${ROOT%/}" "$1"
  fi
}

# Procura um executável no SEARCH_PATH sem usar a tabela de hash do bash.
# Imprime o caminho achado e devolve 0, ou devolve 1.
find_exe() {
  local name="$1" dir
  local -a dirs=()
  IFS=: read -r -a dirs <<< "$SEARCH_PATH"
  for dir in "${dirs[@]}"; do
    [ -n "$dir" ] || dir="."
    if [ -f "$dir/$name" ] && [ -x "$dir/$name" ]; then
      printf '%s' "$dir/$name"
      return 0
    fi
  done
  return 1
}

check_windows_exes() {
  local exe found
  for exe in wsl.exe cmd.exe; do
    if found="$(find_exe "$exe")"; then
      report falha "$exe fora do PATH" "encontrado em $found"
    else
      report ok "$exe fora do PATH"
    fi
  done
}

# Uma linha de /proc/mounts é de unidade do Windows quando o tipo é drvfs,
# quando o 9p serve o drvfs ou quando o dispositivo é uma letra de unidade.
is_windows_mount() {
  local dev="$1" fstype="$2" opts="$3"
  [ "$fstype" = "drvfs" ] && return 0
  [[ ",$opts;" == *[,\;]aname=drvfs[,\;]* ]] && return 0
  [[ "$dev" =~ ^[A-Za-z]: ]] && return 0
  return 1
}

check_windows_mounts() {
  local label="nenhuma unidade do Windows montada" mounts mnt_c
  local dev mnt fstype opts rest found=""
  mnt_c="$(rooted /mnt/c)"
  if [ -e "$mnt_c" ] || [ -L "$mnt_c" ]; then
    found="/mnt/c existe"
  fi
  mounts="$(rooted /proc/mounts)"
  if [ ! -r "$mounts" ]; then
    if [ -n "$found" ]; then
      report falha "$label" "$found"
    else
      report nv "$label" "/proc/mounts ilegível"
    fi
    return 0
  fi
  while read -r dev mnt fstype opts rest; do
    : "$rest"
    if is_windows_mount "$dev" "$fstype" "$opts"; then
      found="${found:+$found; }montagem $fstype em $mnt"
    fi
  done < "$mounts"
  if [ -n "$found" ]; then
    report falha "$label" "$found"
  else
    report ok "$label"
  fi
}

# O WSL registra o interop como WSLInterop (ou WSLInterop-late nas versões
# novas) em binfmt_misc; a primeira linha diz enabled ou disabled.
check_interop() {
  local label="interop do Windows desligado" dir entry state found=""
  dir="$(rooted /proc/sys/fs/binfmt_misc)"
  for entry in "$dir"/WSLInterop*; do
    [ -e "$entry" ] || continue
    if [ ! -r "$entry" ]; then
      report nv "$label" "${entry##*/} ilegível"
      return 0
    fi
    state=""
    IFS= read -r state < "$entry" || :
    if [ "$state" = "enabled" ]; then
      found="${found:+$found, }${entry##*/} enabled"
    fi
  done
  if [ -n "$found" ]; then
    report falha "$label" "$found"
  else
    report ok "$label"
  fi
}

# /mnt/wsl é compartilhado por todas as distros do WSL 2. Um diretório ali que
# o usuário lê e que tem conteúdo é uma janela para arquivos de outra distro.
check_mnt_wsl() {
  local label="/mnt/wsl sem diretório de outra distro" dir entry found=""
  local -a inside=()
  dir="$(rooted /mnt/wsl)"
  if [ ! -d "$dir" ]; then
    report ok "$label"
    return 0
  fi
  shopt -s nullglob dotglob
  for entry in "$dir"/*; do
    [ -d "$entry" ] && [ -r "$entry" ] && [ -x "$entry" ] || continue
    inside=("$entry"/*)
    if [ "${#inside[@]}" -gt 0 ]; then
      found="${found:+$found, }/mnt/wsl/${entry##*/}"
    fi
  done
  shopt -u nullglob dotglob
  if [ -n "$found" ]; then
    report falha "$label" "legível: $found"
  else
    report ok "$label"
  fi
}

# Root na distro monta o disco de outra distro e o C:, então o usuário dos
# agentes não pode virar root sem senha.
check_sudo() {
  local label="usuário não vira root sem senha" sudo_bin status=0
  if ! sudo_bin="$(find_exe sudo)"; then
    report ok "$label"
    return 0
  fi
  "$sudo_bin" -n true < /dev/null > /dev/null 2>&1 || status=$?
  if [ "$status" -eq 0 ]; then
    report falha "$label" "sudo -n true funcionou"
  else
    report ok "$label"
  fi
}

check_gh_admin() {
  local label="gh sem admin em $REPO_SLUG" gh_bin out status=0
  if ! gh_bin="$(find_exe gh)"; then
    report nv "$label" "gh ausente"
    return 0
  fi
  out="$(GH_PROMPT_DISABLED=1 timeout 60 "$gh_bin" api "repos/$REPO_SLUG" \
    --jq .permissions.admin < /dev/null 2> /dev/null)" || status=$?
  if [ "$status" -ne 0 ]; then
    report nv "$label" "gh api falhou (código $status): sem rede ou sem gh auth login"
    return 0
  fi
  case "$out" in
    false) report ok "$label" ;;
    true) report falha "$label" "o token tem permissão de admin" ;;
    *) report nv "$label" "resposta inesperada do gh" ;;
  esac
}

parse_args() {
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --root)
        [ "$#" -ge 2 ] && [ -n "$2" ] || usage_error "--root pede um diretório"
        ROOT="$2"
        shift 2
        ;;
      --path)
        [ "$#" -ge 2 ] || usage_error "--path pede um valor"
        SEARCH_PATH="$2"
        shift 2
        ;;
      -h | --help)
        usage
        exit 0
        ;;
      *) usage_error "argumento desconhecido: $1" ;;
    esac
  done
  [ -d "$ROOT" ] || usage_error "--root não é um diretório: $ROOT"
}

main() {
  parse_args "$@"
  check_windows_exes
  check_windows_mounts
  check_interop
  check_mnt_wsl
  check_sudo
  check_gh_admin
  if [ "$FAILS" -gt 0 ]; then
    printf 'resultado: %d item(ns) em FALHA\n' "$FAILS"
    exit 1
  fi
  if [ "$UNVERIFIED" -gt 0 ]; then
    printf 'resultado: %d item(ns) não verificado(s)\n' "$UNVERIFIED"
    exit 2
  fi
  printf 'resultado: tudo ok\n'
  exit 0
}

main "$@"
