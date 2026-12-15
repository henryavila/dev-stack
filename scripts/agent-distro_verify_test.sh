#!/usr/bin/env bash
# Testes de comportamento de scripts/agent-distro/verify.sh, com raízes de
# sistema de arquivos falsas. Os casos da sonda MZ e da cópia de root rodam num
# namespace de usuário (unshare -r): a sonda com um binfmt_misc próprio, vazio,
# para nunca chegar ao interop do Windows do host.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=agent-distro_testlib.sh
source "$SCRIPT_DIR/agent-distro_testlib.sh"

# Raiz falsa limpa: montagens Linux, o WSLInterop global ligado (como em toda
# distro do WSL 2, decisão do D03B: não é achado), o socket do init em
# /run/WSL, o resolv.conf em /mnt/wsl e um disco sem leitura.
make_fake_root() {
  new_tmp FAKE
  ROOT="$FAKE/root"
  mkdir -p "$FAKE/bin" "$ROOT/proc/sys/fs/binfmt_misc" "$ROOT/proc/net" \
    "$ROOT/mnt/wsl" "$ROOT/run/WSL" "$ROOT/dev" "$ROOT/sys/class/net/eth0"
  cat > "$ROOT/proc/mounts" <<'EOF'
/dev/sdd / ext4 rw,relatime,discard,errors=remount-ro,data=ordered 0 0
none /mnt/wsl tmpfs rw,relatime 0 0
myfs /dados virtiofs rw,relatime 0 0
EOF
  printf 'enabled\ninterpreter /init\nflags: PF\noffset 0\nmagic 4d5a\n' \
    > "$ROOT/proc/sys/fs/binfmt_misc/WSLInterop"
  : > "$ROOT/run/WSL/1_interop"
  printf 'nameserver 10.0.0.1\n' > "$ROOT/mnt/wsl/resolv.conf"
  : > "$ROOT/dev/sda"
  chmod 0000 "$ROOT/dev/sda"
  cat > "$FAKE/bin/gh" <<'EOF'
#!/bin/sh
[ "${FAKE_GH_HTTP:-403}" = none ] && exit 1
printf 'HTTP/2.0 %s X\r\n\r\n{}\n' "${FAKE_GH_HTTP:-403}"
[ "${FAKE_GH_HTTP:-403}" = 200 ]
EOF
  chmod +x "$FAKE/bin/gh"
}

# shellcheck disable=SC2329 # chamada por expect, como argumento
run_verify() {
  run env -u WSL_INTEROP "$@" bash "$VERIFY" --root "$ROOT" --path "$FAKE/bin"
}

# Roda <comando> e confere o código e que a saída tem <texto>.
expect() { # <código> <texto> <comando...>
  local code="$1" text="$2"
  shift 2
  "$@"
  [ "$STATUS" -eq "$code" ] && [[ "$OUT" == *"$text"* ]]
}

case_limpo() {
  make_fake_root
  expect 0 "AVISO: rede compartilhada" run_verify || return 1
  [[ "$OUT" != *FALHA* ]] && [[ "$OUT" == *"AVISO: verify.sh rodando da cópia de root"* ]]
}

case_exe_no_path() {
  local exe
  for exe in wsl.exe cmd.exe; do
    make_fake_root
    fake_exit "$FAKE/bin/$exe" FAKE_EXE_RC 0
    expect 1 "FALHA: $exe fora do PATH" run_verify || return 1
  done
}

case_mnt_c() {
  make_fake_root
  mkdir -p "$ROOT/mnt/c"
  expect 1 "FALHA: nenhuma unidade do Windows" run_verify
}

# Cada regra sozinha: 9p que serve o drvfs, tipo drvfs, virtiofs drvfs e
# drvfsa (formato do WSL atual) e letra de unidade.
case_montagens() {
  local line
  for line in 'none /mnt/x 9p rw,noatime,aname=drvfs;path=C:\;uid=1000 0 0' \
    'dados /dados drvfs rw 0 0' 'drvfs /mnt/c virtiofs rw,relatime 0 0' \
    'drvfsa /mnt/d virtiofs rw,relatime 0 0' 'C:\134 /mnt/y ext4 rw 0 0'; do
    make_fake_root
    printf '%s\n' "$line" >> "$ROOT/proc/mounts"
    expect 1 "FALHA: nenhuma unidade do Windows" run_verify || return 1
  done
}

case_mounts_ilegivel() {
  make_fake_root
  chmod 0000 "$ROOT/proc/mounts"
  expect 2 "não verificado: nenhuma unidade do Windows" run_verify || return 1
  [[ "$OUT" == *"não verificado: WSLg"* ]] || return 1
  mkdir -p "$ROOT/mnt/c"
  expect 1 "FALHA: nenhuma unidade do Windows" run_verify
}

case_interop() {
  make_fake_root
  expect 1 "FALHA: canal de interop" run_verify WSL_INTEROP=/run/WSL/9_interop || return 1
  make_fake_root
  : > "$ROOT/run/WSL/77_interop"
  expect 1 "FALHA: canal de interop" run_verify || return 1
  # Com systemd, o 1_interop é um link para o socket do init.
  make_fake_root
  rm "$ROOT/run/WSL/1_interop"
  : > "$ROOT/run/WSL/300_interop"
  ln -s 300_interop "$ROOT/run/WSL/1_interop"
  expect 0 "ok: canal de interop" run_verify || return 1
  make_fake_root
  chmod 0000 "$ROOT/run/WSL"
  expect 2 "não verificado: canal de interop" run_verify
}

case_wslg_gpu() {
  local p
  for p in mnt/wslg/ tmp/.X11-unix/X0 run/user/1000/wayland-0; do
    make_fake_root
    mkdir -p "$ROOT/${p%/*}"
    [[ "$p" == */ ]] || : > "$ROOT/$p"
    expect 1 "FALHA: WSLg e GPU" run_verify || return 1
  done
  make_fake_root
  printf '%s\n' 'drivers /usr/lib/wsl/drivers 9p ro,aname=drivers;fmask=222 0 0' >> "$ROOT/proc/mounts"
  expect 1 "FALHA: WSLg e GPU" run_verify
}

case_mnt_wsl() {
  make_fake_root
  mkdir -p "$ROOT/mnt/wsl/vazio" "$ROOT/mnt/wsl/fechado/x"
  chmod 0000 "$ROOT/mnt/wsl/fechado"
  expect 0 "ok: /mnt/wsl" run_verify || return 1
  mkdir -p "$ROOT/mnt/wsl/outra-distro/home"
  expect 1 "FALHA: /mnt/wsl" run_verify || return 1
  make_fake_root
  mkdir -p "$ROOT/mnt/wsl/so-x/segredo"
  chmod 0111 "$ROOT/mnt/wsl/so-x"
  expect 1 "FALHA: /mnt/wsl" run_verify
}

case_discos() {
  make_fake_root
  : > "$ROOT/dev/sdb"
  chmod 0660 "$ROOT/dev/sdb"
  expect 1 "FALHA: discos das distros ilegíveis: sdb legível (grupo" run_verify
}

case_sudo() {
  make_fake_root
  fake_exit "$FAKE/bin/sudo" FAKE_SUDO_RC 1
  expect 0 "ok: usuário não vira root" run_verify || return 1
  expect 1 "FALHA: usuário não vira root" run_verify FAKE_SUDO_RC=0
}

case_gh() {
  make_fake_root
  expect 1 "FALHA: token do gh" run_verify FAKE_GH_HTTP=200 || return 1
  expect 0 "ok: token do gh" run_verify FAKE_GH_HTTP=403 || return 1
  expect 0 "ok: token do gh" run_verify FAKE_GH_HTTP=404 || return 1
  expect 2 "não verificado: token do gh" run_verify FAKE_GH_HTTP=none || return 1
  expect 2 "não verificado: token do gh" run_verify FAKE_GH_HTTP=500 || return 1
  rm -f "$FAKE/bin/gh"
  expect 2 "gh ausente" run_verify
}

case_falha_vence() {
  make_fake_root
  rm -f "$FAKE/bin/gh"
  mkdir -p "$ROOT/mnt/c"
  expect 1 "não verificado" run_verify
}

case_rede() {
  make_fake_root
  cat > "$ROOT/proc/net/tcp" <<'EOF'
  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1538 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 1
   1: 00000000:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 2
   2: 0100007F:2328 0100007F:9C40 01 00000000:00000000 00:00000000 00000000  1000        0 3
   3: 0A00000F:01BB 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 4
EOF
  mkdir -p "$ROOT/sys/class/net/loopback0"
  expect 0 "modo espelhado" run_verify || return 1
  [[ "$OUT" == *"loopback: 22,5432"$'\n'* ]]
}

# Cópia instalada: o verify roda de <root>/usr/local/lib/devstack-agent.
install_copy() {
  mkdir -p "$ROOT/usr/local/lib/devstack-agent"
  cp "$VERIFY" "$ROOT/usr/local/lib/devstack-agent/verify.sh"
  chmod 0755 "$ROOT/usr/local/lib/devstack-agent" "$ROOT/usr/local/lib/devstack-agent/verify.sh"
}

# shellcheck disable=SC2329 # chamada por expect, como argumento
run_copy() { # [userns]
  local -a pre=()
  [ "${1:-}" != userns ] || pre=(unshare -r)
  run "${pre[@]}" env -u WSL_INTEROP bash "$ROOT/usr/local/lib/devstack-agent/verify.sh" \
    --root "$ROOT" --path "$FAKE/bin"
}

case_copia_de_root() {
  make_fake_root
  install_copy
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_copy || return 1
  # No namespace, os arquivos do teste aparecem como root:root, e o root do
  # namespace lê o disco de fixture sem permissão: ele sai da raiz.
  rm -f "$ROOT/dev/sda"
  expect 0 "ok: verify.sh rodando da cópia de root" run_copy userns || return 1
  chmod 0775 "$ROOT/usr/local/lib/devstack-agent"
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_copy userns || return 1
  chmod 0755 "$ROOT/usr/local/lib/devstack-agent"
  chmod 0757 "$ROOT/usr/local/lib/devstack-agent/verify.sh"
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_copy userns
}

# A sonda roda na raiz real, num binfmt_misc próprio do namespace. <registro>
# vazio deixa o binfmt sem entrada; senão é a linha de register.
run_probe() { # <registro>
  make_fake_root
  # shellcheck disable=SC2016 # o script é do bash -c, expande lá dentro
  run unshare -rm bash -c '
    mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc || exit 99
    [ -z "$1" ] || printf "%s" "$1" > /proc/sys/fs/binfmt_misc/register || exit 98
    shift
    exec "$@"' _ "$1" env -u WSL_INTEROP bash "$VERIFY" --path "$FAKE/bin"
}

case_sonda_mz() {
  local interp
  run_probe ""
  [[ "$OUT" == *"ok: arquivo MZ não executa"* ]] || return 1
  # Como o /init sem canal: o interpretador do MZ desiste e sai 1.
  interp="$FAKE/init-sem-canal"
  fake_exit "$interp" NADA 1
  run_probe ":WSLInterop:M::MZ::$interp:PF"
  [[ "$OUT" == *"ok: arquivo MZ não executa"* ]] || return 1
  run_probe ":WSLInterop:M::MZ::/bin/true:PF"
  [[ "$OUT" == *"FALHA: arquivo MZ não executa"* ]]
}

case_limpo; report "verify: raiz limpa (WSLInterop global ligado) sai 0" $?
case_exe_no_path; report "verify: wsl.exe ou cmd.exe no PATH sai 1" $?
case_mnt_c; report "verify: /mnt/c presente sai 1" $?
case_montagens; report "verify: drvfs por 9p, drvfs, virtiofs e letra de unidade saem 1" $?
case_mounts_ilegivel; report "verify: /proc/mounts ilegível sai 2, ou 1 com /mnt/c" $?
case_interop; report "verify: WSL_INTEROP ou socket de sessão sai 1; só o do init sai 0" $?
case_wslg_gpu; report "verify: WSLg ou 9p de drivers sai 1" $?
case_mnt_wsl; report "verify: diretório atravessável em /mnt/wsl sai 1" $?
case_discos; report "verify: disco legível sai 1" $?
case_sudo; report "verify: sudo sem senha sai 1" $?
case_gh; report "verify: token 200 sai 1, 403/404 sai 0, sem resposta sai 2" $?
case_falha_vence; report "verify: FALHA vence não verificado" $?
case_rede; report "verify: AVISO lista portas do loopback e o modo espelhado" $?
case_copia_de_root; report "verify: cópia de root precisa ser root:root sem escrita de outros" $?
case_sonda_mz; report "verify: sonda MZ sai FALHA só quando o MZ roda" $?

finish
