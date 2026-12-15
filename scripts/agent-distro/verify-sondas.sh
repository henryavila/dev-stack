#!/usr/bin/env bash
# Itens do verify.sh sobre o que a VM divide com o Windows e as outras distros
# (WSLg e GPU, /mnt/wsl, discos e o AVISO da rede) e os que rodam um programa
# para sondar o efeito (o sudo, a sonda MZ e a sonda do vsock até o 9P do
# Windows). Biblioteca: o verify.sh a carrega do diretório dele, depois do
# check_self e, da cópia de root, só se ela e a pasta são de root sem escrita
# de outros. Ela usa o report, o verdict, o add, o rooted, o unlistable, o
# find_tool, o MOUNT_LINES e as constantes dele.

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
  if ! sudo_bin="$(find_tool sudo)"; then
    report ok "$label"
    return 0
  fi
  "$sudo_bin" -n true < /dev/null > /dev/null 2>&1 || status=$?
  [ "$status" -ne 0 ] || found="sudo -n true funcionou"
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

# Linha que o vsock-probe.sh imprime quando tentou as quatro portas e nenhuma
# conectou. Muda junto com o PORTS de lá.
VSOCK_OK="portas 50001 50002 50003 50006 sem conexão"

# Sonda do vsock até o 9P do Windows (D05-16): o vsock-probe.sh, ao lado deste,
# diz as portas e as fontes. Roda com o ambiente limpo (sem BASH_ENV nem
# funções exportadas de quem chamou). Só o código 0 com a linha exata de
# sucesso é ok: uma sonda vazia ou cortada também sai 0, sem tentar nada.
check_vsock_probe() {
  local label="9P do Windows fora do alcance pelo vsock" out status=0
  if [ "$ROOT" != "/" ]; then
    report aviso "$label" "a sonda só roda na raiz real, não com --root"
    return 0
  fi
  out="$(/usr/bin/env -i "PATH=$SAFE_PATH" /bin/bash --noprofile --norc \
    "$SELF_DIR/vsock-probe.sh" 2>&1)" || status=$?
  if [ "$status" -eq 0 ] && [ "$out" = "$VSOCK_OK" ]; then
    report ok "$label"
  elif [ "$status" -eq 1 ]; then
    report falha "$label" "${out:-sem detalhe}"
  else
    report nv "$label" "${out:-sem saída}; código $status"
  fi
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

# Os sete itens, na ordem da saída do verify.sh. Os rótulos ficam também no
# PROBE_LABELS do verify.sh, para quando a biblioteca não é carregada.
run_probes() {
  check_wslg_gpu
  check_mnt_wsl
  check_disks
  check_sudo
  check_exec_probe
  check_vsock_probe
  check_network
}
