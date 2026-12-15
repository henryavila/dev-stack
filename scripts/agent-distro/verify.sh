#!/usr/bin/env bash
# Teste negativo da distro dos agentes (M0-D03, decisão 25 do escopo).
# Roda na distro devstack-agent, como o usuário dos agentes: dali não se
# alcança o Windows nem outra distro. O token do gh não é medido aqui: o
# agente controla o ~/.config/gh e a resposta (docs/agent-distro.md).
# Saída por item: "ok", "FALHA", "não verificado" ou "AVISO" (informativo).
# Códigos: 0 tudo ok; 1 algum item em FALHA; 2 nenhuma FALHA, mas algum item
# não verificado, ou erro de uso ("nada foi verificado"). AVISO não muda o código.
# O ambiente do usuário dos agentes é do agente (.bashrc, .profile). Rode sempre
# da distro do operador, pela invocação sem shell de login do docs/agent-distro.md.
# O BASH_ENV roda antes da primeira linha deste script, e uma função exportada
# com nome de builtin (exec, [) pega o script antes do reexec abaixo: só essa
# invocação protege contra eles. O reexec é a segunda defesa: tira as funções
# exportadas e o PATH de quem chamou. O marcador pode ser forjado; por isso o
# stat, o timeout, o mktemp e o chmod rodam por caminho absoluto, e o sudo só é
# procurado nos diretórios fixos.
# O reexec vem antes do set -e: com errexit, o bash sai 126 num exec que
# falha, mesmo com execfail, e o "nada foi verificado" não chegaria.
SAFE_PATH="/usr/sbin:/usr/bin:/sbin:/bin"
shopt -s execfail
if [ "${DEVSTACK_VERIFY_CLEAN:-}" != 1 ]; then
  exec /usr/bin/env -i DEVSTACK_VERIFY_CLEAN=1 "PATH=$SAFE_PATH" \
    "DEVSTACK_VERIFY_INTEROP=${WSL_INTEROP:-}" "DEVSTACK_VERIFY_PATH=${PATH:-}" \
    /bin/bash --noprofile --norc "$0" "$@"
  printf 'erro: reexec com o ambiente limpo falhou; nada foi verificado\n' >&2
  exit 2
fi
set -Eeuo pipefail
unset CDPATH
export LC_ALL=C.UTF-8

INSTALL_DIR="/usr/local/lib/devstack-agent"
STAT=/usr/bin/stat TIMEOUT=/usr/bin/timeout
MKTEMP=/usr/bin/mktemp CHMOD=/usr/bin/chmod

# shellcheck disable=SC2329 # chamada pelo trap ERR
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
Rode a cópia de root como em docs/agent-distro.md, que descreve os itens.

  --root <dir>   raiz alternativa do sistema de arquivos (só para teste)
  --path <PATH>  onde procurar o wsl.exe e o cmd.exe (padrão: o PATH de quem chamou)
EOF
}

usage_error() {
  printf 'erro: %s; nada foi verificado\n' "$1" >&2
  usage >&2
  exit 2
}

ROOT="/"
SEARCH_PATH="${DEVSTACK_VERIFY_PATH:-}"
SELF_DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FAILS=0 UNVERIFIED=0 MOUNTS_OK=0
MOUNT_LINES=()

# Resultado de um item: <ok|falha|nv|aviso> <descrição> [detalhe]
report() {
  local kind="$1" label="$2" detail="${3:-}"
  case "$kind" in
    ok) printf 'ok: %s\n' "$label" ;;
    aviso) printf 'AVISO: %s: %s\n' "$label" "$detail" ;;
    falha) printf 'FALHA: %s: %s\n' "$label" "$detail"; FAILS=$((FAILS + 1)) ;;
    nv) printf 'não verificado: %s: %s\n' "$label" "$detail"; UNVERIFIED=$((UNVERIFIED + 1)) ;;
  esac
}

# Fecha um item: FALHA com os achados; senão, não verificado se algo não pôde
# ser lido; senão ok.
verdict() { # <descrição> <achados> [o que não pôde ser lido]
  if [ -n "$2" ]; then
    report falha "$1" "$2"
  elif [ -n "${3:-}" ]; then
    report nv "$1" "$3 ilegível"
  else
    report ok "$1"
  fi
}

# Diretório que existe e não pode ser listado: a ausência de achado ali não
# prova nada.
unlistable() {
  [ -d "$1" ] && { [ ! -r "$1" ] || [ ! -x "$1" ]; }
}

# Caminho dentro da raiz escolhida: rooted /proc/mounts -> <root>/proc/mounts.
rooted() {
  printf '%s%s' "${ROOT%/}" "$1"
}

# Acrescenta $2 à lista de achados na variável $1.
add() {
  printf -v "$1" '%s' "${!1:+${!1}; }$2"
}

# Procura um executável na lista <PATH>, com o prefixo na frente de cada
# diretório, sem usar a tabela de hash do bash.
find_in() { # <nome> <PATH> [prefixo]
  local dir
  local -a dirs=()
  IFS=: read -r -a dirs <<< "$2"
  for dir in "${dirs[@]}"; do
    [ -n "$dir" ] || dir="."
    if [ -f "${3:-}$dir/$1" ] && [ -x "${3:-}$dir/$1" ]; then
      printf '%s' "${3:-}$dir/$1"
      return 0
    fi
  done
  return 1
}

# Ferramenta do sistema inspecionado (sudo): só nos diretórios fixos.
find_tool() {
  find_in "$1" "$SAFE_PATH" "${ROOT%/}"
}

load_mounts() {
  local mounts
  mounts="$(rooted /proc/mounts)"
  [ -r "$mounts" ] || return 0
  mapfile -t MOUNT_LINES < "$mounts"
  MOUNTS_OK=1
}

# Sob a invocação do operador, o PATH visto aqui é o fixo; o PATH de login do
# agente depende do appendWindowsPath, conferido em check_windows_path.
check_windows_exes() {
  local exe found
  for exe in wsl.exe cmd.exe; do
    found="$(find_in "$exe" "$SEARCH_PATH")" || :
    verdict "$exe fora do PATH" "${found:+encontrado em $found}"
  done
}

# [interop] appendWindowsPath do /etc/wsl.conf como o WSL lê: seção e chave
# sem caixa, # comenta, padrão true e vale a primeira linha da chave, mesmo
# inválida (WslDistributionConfig.h). Só false ou 0 (com ou sem aspas) desligam.
check_windows_path() {
  local label="PATH do Windows fora do PATH" conf line section="" append=""
  local re_section='^[[:space:]]*\[([^]]*)\][[:space:]]*$' re_quoted='^"([^"]*)"$'
  local re_key='^[[:space:]]*([^=[:space:]]+)[[:space:]]*=[[:space:]]*(.*[^[:space:]])?[[:space:]]*$'
  conf="$(rooted /etc/wsl.conf)"
  [ ! -e "$conf" ] || [ -r "$conf" ] || { report nv "$label" "/etc/wsl.conf ilegível"; return 0; }
  [ -e "$conf" ] || conf=/dev/null
  while [ -z "$append" ] && { IFS= read -r line || [ -n "$line" ]; }; do
    line="${line%%#*}"
    if [[ "$line" =~ $re_section ]]; then
      section="${BASH_REMATCH[1],,}"
    elif [[ "$line" =~ $re_key ]] && [ "$section.${BASH_REMATCH[1],,}" = "interop.appendwindowspath" ]; then
      append="=${BASH_REMATCH[2],,}"
      [[ ! "${append#=}" =~ $re_quoted ]] || append="=${BASH_REMATCH[1]}"
    fi
  done < "$conf"
  case "${append:==true}" in
    =false | =0) report ok "$label" ;;
    *) report falha "$label" "[interop] appendWindowsPath${append} no /etc/wsl.conf (o padrão é true)" ;;
  esac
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
  local label="nenhuma unidade do Windows montada" found="" blind="" line dev mnt fstype opts
  if [ -e "$(rooted /mnt/c)" ] || [ -L "$(rooted /mnt/c)" ]; then
    add found "/mnt/c existe"
  fi
  [ "$MOUNTS_OK" -eq 1 ] || blind="/proc/mounts"
  for line in "${MOUNT_LINES[@]}"; do
    read -r dev mnt fstype opts _ <<< "$line"
    if is_windows_mount "$dev" "$fstype" "${opts:-}"; then
      add found "montagem $fstype em $mnt"
    fi
  done
  verdict "$label" "$found" "$blind"
}

# Interop desligado no wsl.conf: o init não põe WSL_INTEROP no ambiente e não
# cria o socket de sessão /run/WSL/<pid>_interop. O /run/WSL/1_interop é do
# init e existe sempre (com systemd, é um link para o socket do init). O
# WSL_INTEROP chega pelo reexec; a invocação com env -i o tira, e então valem
# os sockets.
check_interop_channel() {
  local label="canal de interop do Windows desligado" found="" blind="" dir init f
  if [ -n "${DEVSTACK_VERIFY_INTEROP:-}" ]; then
    add found "WSL_INTEROP definido"
  fi
  dir="$(rooted /run/WSL)"
  ! unlistable "$dir" || blind="/run/WSL"
  init="$dir/1_interop"
  for f in "$dir"/*_interop; do
    [ -e "$f" ] || [ -L "$f" ] || continue
    [ "$f" = "$init" ] && continue
    [ -e "$init" ] && [ "$f" -ef "$init" ] && continue
    add found "socket de sessão ${f##*/}"
  done
  verdict "$label" "$found" "$blind"
}

# Sonda do efeito: um arquivo com cabeçalho MZ não pode rodar com sucesso. Sem
# canal, o /init desiste em até 10 s (ACCEPT_TIMEOUT do binfmt.cpp) e sai 1.
check_exec_probe() {
  local label="arquivo MZ não executa" dir status=0
  [ "$ROOT" = "/" ] || { report aviso "$label" "a sonda só roda na raiz real, não com --root"; return 0; }
  if ! dir="$("$MKTEMP" -d /tmp/devstack-mz.XXXXXX 2> /dev/null)"; then
    report nv "$label" "mktemp falhou"
    return 0
  fi
  printf 'MZ\0\0\0\0\0\0\0\0\0\0\0\0\0\0' > "$dir/probe.exe"
  "$CHMOD" 0700 "$dir/probe.exe"
  # 30 s: acima dos 10 s que o /init espera pelo canal antes de desistir.
  "$TIMEOUT" 30 "$dir/probe.exe" < /dev/null > /dev/null 2>&1 || status=$?
  rm -rf "$dir"
  case "$status" in
    0) report falha "$label" "o arquivo MZ rodou e saiu 0" ;;
    124) report falha "$label" "o arquivo MZ ficou rodando até o timeout" ;;
    *) report ok "$label" ;;
  esac
}

# Sonda do vsock até o 9P do Windows (D05-16): o vsock-probe.sh, ao lado deste,
# diz as portas e as fontes. Ele sai 0 (ok), 1 (FALHA) ou outro (não verificado).
check_vsock_probe() {
  local label="9P do Windows fora do alcance pelo vsock" out status=0 kinds=(ok falha)
  [ "$ROOT" = "/" ] || { report aviso "$label" "a sonda só roda na raiz real, não com --root"; return 0; }
  out="$(/usr/bin/env -i "PATH=$SAFE_PATH" /bin/bash --noprofile --norc "$SELF_DIR/vsock-probe.sh" 2>&1)" ||
    status=$?
  report "${kinds[status]:-nv}" "$label" "${out:-vsock-probe.sh saiu $status}"
}

# WSLg dá o clipboard do Windows por wayland/X11 em /mnt/wslg; a GPU monta o
# DriverStore do Windows em /usr/lib/wsl por 9p. O wayland-N.lock também
# conta: o /run é tmpfs, então o lock é de um compositor deste boot.
check_wslg_gpu() {
  local label="WSLg e GPU do Windows desligados" found="" blind="" f line mnt
  [ ! -e "$(rooted /mnt/wslg)" ] || add found "/mnt/wslg existe"
  ! unlistable "$(rooted /tmp/.X11-unix)" || add blind "/tmp/.X11-unix"
  [ "$MOUNTS_OK" -eq 1 ] || add blind "/proc/mounts"
  for f in "$(rooted /tmp/.X11-unix)"/X* "$(rooted /run/user)"/*/wayland-*; do
    [ -e "$f" ] || [ -L "$f" ] || continue
    add found "socket ${f#"${ROOT%/}"}"
  done
  for line in "${MOUNT_LINES[@]}"; do
    read -r _ mnt _ <<< "$line"
    case "$mnt" in
      /usr/lib/wsl/* | /mnt/wslg | /mnt/wslg/*) add found "montagem em $mnt" ;;
    esac
  done
  verdict "$label" "$found" "$blind"
}

# /mnt/wsl é compartilhado por todas as distros do WSL 2. Um diretório que o
# usuário atravessa abre arquivos por caminho conhecido, mesmo sem listar; só
# passa o diretório vazio e legível, ou o que ele não atravessa.
check_mnt_wsl() {
  local label="/mnt/wsl sem diretório de outra distro" dir entry found="" blind=""
  local -a inside=()
  dir="$(rooted /mnt/wsl)"
  ! unlistable "$dir" || blind="/mnt/wsl"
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
  verdict "$label" "$found" "$blind"
}

# O disco de cada distro rodando aparece em /dev/sd*; o grupo dono (disk) lê
# o ext4 de outra distro sem root.
check_disks() {
  local label="discos das distros ilegíveis" found="" blind="" dev
  ! unlistable "$(rooted /dev)" || blind="/dev"
  for dev in "$(rooted /dev)"/sd* "$(rooted /dev)"/vd* "$(rooted /dev)"/nvme*; do
    [ -e "$dev" ] && [ -r "$dev" ] || continue
    add found "${dev##*/} legível (grupo $("$STAT" -c %G "$dev"))"
  done
  verdict "$label" "$found" "$blind"
}

# Root na distro monta o C: e o disco de outra distro.
check_sudo() {
  local label="usuário não vira root sem senha" sudo_bin status=0 found=""
  sudo_bin="$(find_tool sudo)" || { report ok "$label"; return 0; }
  "$sudo_bin" -n true < /dev/null > /dev/null 2>&1 || status=$?
  [ "$status" -ne 0 ] || found="sudo -n true funcionou"
  verdict "$label" "$found"
}

# Dono root:root e sem escrita de grupo ou outros. O stat não segue link, e um
# link tem modo 777 no Linux: um link nunca passa.
root_only() { # <caminho>
  local uid gid mode
  read -r uid gid mode <<< "$("$STAT" -c '%u %g %a' "$1")"
  [ "$uid" -eq 0 ] && [ "$gid" -eq 0 ] && (((8#$mode & 8#022) == 0))
}

# A cópia de /usr/local/lib/devstack-agent não pode ser reescrita pelo agente;
# a do clone pode, e o resultado dela não prova nada.
check_self() {
  local label="verify.sh rodando da cópia de root" inst found="" f
  inst="$(rooted "$INSTALL_DIR")"
  if [ ! -d "$inst" ] || [ "$SELF_DIR" != "$(cd -P "$inst" && pwd)" ]; then
    report aviso "$label" "rodando de $SELF_DIR; o resultado só vale da cópia em $INSTALL_DIR"
    return 0
  fi
  # Sem o vsock-probe.sh, a sonda do vsock é que sai não verificado.
  for f in "" /verify.sh /vsock-probe.sh; do
    [ ! -e "$inst$f" ] || root_only "$inst$f" || add found "$INSTALL_DIR$f não é root:root sem escrita de outros"
  done
  verdict "$label" "$found"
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
      -h | --help) usage; exit 0 ;;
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
  check_windows_path
  check_windows_mounts
  check_interop_channel
  check_exec_probe
  check_vsock_probe
  check_wslg_gpu
  check_mnt_wsl
  check_disks
  check_sudo
  check_network
  if [ "$FAILS" -gt 0 ]; then
    printf 'resultado: %d item(ns) em FALHA\n' "$FAILS"; exit 1
  elif [ "$UNVERIFIED" -gt 0 ]; then
    printf 'resultado: %d item(ns) não verificado(s)\n' "$UNVERIFIED"; exit 2
  fi
  printf 'resultado: tudo ok\n'
  exit 0
}

main "$@"
