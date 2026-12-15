#!/usr/bin/env bash
# Teste negativo da distro dos agentes (M0-D03, decisão 25 do escopo).
# Roda dentro da distro devstack-agent, como o usuário dos agentes, e confere
# que dali não se alcança o Windows, outra distro nem a administração do repo.
#
# Saída por item: "ok", "FALHA", "não verificado" ou "AVISO" (informativo).
# Códigos: 0 tudo ok; 1 algum item em FALHA; 2 nenhuma FALHA, mas algum item
# não verificado, ou erro de uso ("nada foi verificado"). AVISO não muda o código.
set -euo pipefail
set -E
unset CDPATH
export LC_ALL=C.UTF-8

REPO_SLUG="henryavila/dev-stack"
INSTALL_DIR="/usr/local/lib/devstack-agent"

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

Rode a cópia de root, /usr/local/lib/devstack-agent/verify.sh, como o usuário
dos agentes. Os itens estão em docs/agent-distro.md.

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
MOUNTS_OK=0
MOUNT_LINES=()

# Resultado de um item: <ok|falha|nv|aviso> <descrição> [detalhe]
report() {
  local kind="$1" label="$2" detail="${3:-}"
  case "$kind" in
    ok) printf 'ok: %s\n' "$label" ;;
    aviso) printf 'AVISO: %s: %s\n' "$label" "$detail" ;;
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

# Fecha um item: FALHA com os achados, senão ok.
verdict() { # <descrição> <achados>
  if [ -n "$2" ]; then
    report falha "$1" "$2"
  else
    report ok "$1"
  fi
}

# Caminho dentro da raiz escolhida: rooted /proc/mounts -> <root>/proc/mounts.
rooted() {
  if [ "$ROOT" = "/" ]; then
    printf '%s' "$1"
  else
    printf '%s%s' "${ROOT%/}" "$1"
  fi
}

# Acrescenta $2 à lista de achados na variável $1.
add() {
  printf -v "$1" '%s' "${!1:+${!1}; }$2"
}

# Procura um executável no SEARCH_PATH sem usar a tabela de hash do bash.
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

load_mounts() {
  local mounts
  mounts="$(rooted /proc/mounts)"
  [ -r "$mounts" ] || return 0
  mapfile -t MOUNT_LINES < "$mounts"
  MOUNTS_OK=1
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

# Montagem de unidade do Windows: tipo drvfs; 9p que serve o drvfs; virtiofs
# com a etiqueta drvfs ou drvfsa (lxinitshared.h); dispositivo com letra.
is_windows_mount() {
  local dev="$1" fstype="$2" opts="$3"
  [ "$fstype" = "drvfs" ] && return 0
  [[ ",$opts;" == *[,\;]aname=drvfs[,\;]* ]] && return 0
  [ "$fstype" = "virtiofs" ] && [[ "$dev" == drvfs || "$dev" == drvfsa ]] && return 0
  [[ "$dev" =~ ^[A-Za-z]: ]] && return 0
  return 1
}

check_windows_mounts() {
  local label="nenhuma unidade do Windows montada" found="" line dev mnt fstype opts
  if [ -e "$(rooted /mnt/c)" ] || [ -L "$(rooted /mnt/c)" ]; then
    add found "/mnt/c existe"
  fi
  if [ "$MOUNTS_OK" -eq 0 ]; then
    [ -n "$found" ] || { report nv "$label" "/proc/mounts ilegível"; return 0; }
  fi
  for line in "${MOUNT_LINES[@]}"; do
    read -r dev mnt fstype opts _ <<< "$line"
    if is_windows_mount "$dev" "$fstype" "${opts:-}"; then
      add found "montagem $fstype em $mnt"
    fi
  done
  verdict "$label" "$found"
}

# Interop desligado no wsl.conf: o init não põe WSL_INTEROP no ambiente e não
# cria o socket de sessão /run/WSL/<pid>_interop. O /run/WSL/1_interop é do
# init e existe sempre (com systemd, é um link para o socket do init).
check_interop_channel() {
  local label="canal de interop do Windows desligado" found="" dir init f
  if [ -n "${WSL_INTEROP:-}" ]; then
    add found "WSL_INTEROP definido"
  fi
  dir="$(rooted /run/WSL)"
  if [ -d "$dir" ] && { [ ! -r "$dir" ] || [ ! -x "$dir" ]; }; then
    [ -n "$found" ] || { report nv "$label" "/run/WSL ilegível"; return 0; }
  fi
  init="$dir/1_interop"
  for f in "$dir"/*_interop; do
    [ -e "$f" ] || [ -L "$f" ] || continue
    [ "$f" = "$init" ] && continue
    [ -e "$init" ] && [ "$f" -ef "$init" ] && continue
    add found "socket de sessão ${f##*/}"
  done
  verdict "$label" "$found"
}

# Sonda do efeito: um arquivo com cabeçalho MZ não pode rodar com sucesso. Sem
# canal, o /init desiste em até 10 s (ACCEPT_TIMEOUT do binfmt.cpp) e sai 1.
check_exec_probe() {
  local label="arquivo MZ não executa" dir status=0
  if [ "$ROOT" != "/" ]; then
    report aviso "$label" "a sonda só roda na raiz real, não com --root"
    return 0
  fi
  if ! dir="$(mktemp -d "${TMPDIR:-/tmp}/devstack-mz.XXXXXX" 2> /dev/null)"; then
    report nv "$label" "mktemp falhou"
    return 0
  fi
  printf 'MZ\0\0\0\0\0\0\0\0\0\0\0\0\0\0' > "$dir/probe.exe"
  chmod 0700 "$dir/probe.exe"
  timeout 30 "$dir/probe.exe" < /dev/null > /dev/null 2>&1 || status=$?
  rm -rf "$dir"
  case "$status" in
    0) report falha "$label" "o arquivo MZ rodou e saiu 0" ;;
    124) report falha "$label" "o arquivo MZ ficou rodando até o timeout" ;;
    *) report ok "$label" ;;
  esac
}

# WSLg dá o clipboard do Windows por wayland/X11 em /mnt/wslg; a GPU monta o
# DriverStore do Windows em /usr/lib/wsl por 9p.
check_wslg_gpu() {
  local label="WSLg e GPU do Windows desligados" found="" f line mnt
  [ ! -e "$(rooted /mnt/wslg)" ] || add found "/mnt/wslg existe"
  for f in "$(rooted /tmp/.X11-unix)"/X* "$(rooted /run/user)"/*/wayland-*; do
    [ -e "$f" ] || [ -L "$f" ] || continue
    [[ "$f" != *.lock ]] || continue
    add found "socket ${f#"${ROOT%/}"}"
  done
  if [ "$MOUNTS_OK" -eq 0 ]; then
    [ -n "$found" ] || { report nv "$label" "/proc/mounts ilegível"; return 0; }
  fi
  for line in "${MOUNT_LINES[@]}"; do
    read -r _ mnt _ <<< "$line"
    case "$mnt" in
      /usr/lib/wsl/* | /mnt/wslg | /mnt/wslg/*) add found "montagem em $mnt" ;;
    esac
  done
  verdict "$label" "$found"
}

# /mnt/wsl é compartilhado por todas as distros do WSL 2. Um diretório que o
# usuário atravessa abre arquivos por caminho conhecido, mesmo sem listar; só
# passa o diretório vazio e legível, ou o que ele não atravessa.
check_mnt_wsl() {
  local label="/mnt/wsl sem diretório de outra distro" dir entry found=""
  local -a inside=()
  dir="$(rooted /mnt/wsl)"
  shopt -s nullglob dotglob
  for entry in "$dir"/*; do
    [ -d "$entry" ] && [ -x "$entry" ] || continue
    if [ -r "$entry" ]; then
      inside=("$entry"/*)
      [ "${#inside[@]}" -gt 0 ] || continue
    fi
    add found "/mnt/wsl/${entry##*/}"
  done
  shopt -u nullglob dotglob
  verdict "$label" "$found"
}

# O disco de cada distro rodando aparece em /dev/sd*; o grupo dono (disk) lê
# o ext4 de outra distro sem root.
check_disks() {
  local label="discos das distros ilegíveis" found="" dev
  for dev in "$(rooted /dev)"/sd* "$(rooted /dev)"/vd* "$(rooted /dev)"/nvme*; do
    [ -e "$dev" ] && [ -r "$dev" ] || continue
    add found "${dev##*/} legível (grupo $(stat -c %G "$dev"))"
  done
  verdict "$label" "$found"
}

# Root na distro monta o C: e o disco de outra distro.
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

# Dono root:root e sem escrita de grupo ou outros.
root_only() { # <caminho>
  local uid gid mode
  [ ! -L "$1" ] || return 1
  read -r uid gid mode <<< "$(stat -c '%u %g %a' "$1")"
  [ "$uid" -eq 0 ] && [ "$gid" -eq 0 ] && (((8#$mode & 8#022) == 0))
}

# A cópia de /usr/local/lib/devstack-agent não pode ser reescrita pelo agente;
# a do clone pode, e o resultado dela não prova nada.
check_self() {
  local label="verify.sh rodando da cópia de root" self_dir inst found=""
  self_dir="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  inst="$(rooted "$INSTALL_DIR")"
  if [ ! -d "$inst" ] || [ "$self_dir" != "$(cd -P "$inst" && pwd)" ]; then
    report aviso "$label" "rodando de $self_dir; o resultado só vale da cópia em $INSTALL_DIR"
    return 0
  fi
  root_only "$inst" || add found "$INSTALL_DIR não é root:root sem escrita de outros"
  root_only "$inst/verify.sh" || add found "verify.sh não é root:root sem escrita de outros"
  verdict "$label" "$found"
}

# Mede o TOKEN, não o papel do usuário: o GET de permissões do Actions exige a
# permissão Administration do token fino. 200 = o token a tem; 403 = não tem;
# 404 = o token não enxerga o repositório (também sem administração).
check_gh_token() {
  local label="token do gh sem Administration em $REPO_SLUG" gh_bin out code=""
  if ! gh_bin="$(find_exe gh)"; then
    report nv "$label" "gh ausente"
    return 0
  fi
  out="$(GH_PROMPT_DISABLED=1 timeout 60 "$gh_bin" api -i \
    "repos/$REPO_SLUG/actions/permissions" < /dev/null 2> /dev/null)" || :
  if [[ "$out" =~ ^HTTP/[0-9.]+\ ([0-9]{3}) ]]; then
    code="${BASH_REMATCH[1]}"
  fi
  case "$code" in
    200) report falha "$label" "o token lê a administração do repositório (HTTP 200)" ;;
    403) report ok "$label" ;;
    404) report ok "$label (HTTP 404: o token não enxerga o repositório)" ;;
    '') report nv "$label" "sem resposta HTTP: sem rede ou sem gh auth login" ;;
    *) report nv "$label" "resposta HTTP $code inesperada" ;;
  esac
}

# Todas as distros dividem a rede da VM: o loopback é o mesmo. Só informa.
check_network() {
  local label="rede compartilhada com as outras distros" f state addr ports="" mode="NAT"
  local -A seen=()
  for f in "$(rooted /proc/net/tcp)" "$(rooted /proc/net/tcp6)"; do
    [ -r "$f" ] || continue
    while read -r _ addr _ state _; do
      [ "$state" = "0A" ] || continue
      case "${addr%:*}" in
        ??????7F | 00000000 | 00000000000000000000000001000000 | 00000000000000000000000000000000) ;;
        *) continue ;;
      esac
      seen[$((16#${addr##*:}))]=1
    done < <(tail -n +2 "$f")
  done
  ports="$(printf '%s\n' "${!seen[@]}" | sort -n | paste -sd, -)"
  [ ! -e "$(rooted /sys/class/net/loopback0)" ] || mode="espelhado (o localhost do Windows também)"
  report aviso "$label" "modo $mode; portas TCP em escuta no loopback: ${ports:-nenhuma}"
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
  load_mounts
  check_self
  check_windows_exes
  check_windows_mounts
  check_interop_channel
  check_exec_probe
  check_wslg_gpu
  check_mnt_wsl
  check_disks
  check_sudo
  check_gh_token
  check_network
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
