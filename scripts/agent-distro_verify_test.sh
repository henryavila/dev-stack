#!/usr/bin/env bash
# Testes de comportamento de scripts/agent-distro/verify.sh, item a item, com
# raízes de sistema de arquivos falsas. O ambiente hostil, a cópia de root e a
# sonda MZ ficam em agent-distro_verify_env_test.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=agent-distro_testlib.sh
source "$SCRIPT_DIR/agent-distro_testlib.sh"

# O verify não mede o token (docs/agent-distro.md): nenhum gh é chamado.
case_limpo() {
  make_fake_root
  printf '#!/bin/sh\necho chamado >> %q\n' "$FAKE/gh.log" > "$ROOT/usr/bin/gh"
  cp "$ROOT/usr/bin/gh" "$FAKE/bin/gh"
  chmod +x "$ROOT/usr/bin/gh" "$FAKE/bin/gh"
  expect 0 "AVISO: rede compartilhada" run_verify || return 1
  [[ "$OUT" != *FALHA* ]] && [[ "$OUT" == *"AVISO: verify.sh rodando da cópia de root"* ]] &&
    [[ "$OUT" != *token* ]] && [ ! -e "$FAKE/gh.log" ]
}

case_exe_no_path() {
  local exe
  for exe in wsl.exe cmd.exe; do
    make_fake_root
    fake_exit "$FAKE/bin/$exe" FAKE_EXE_RC 0
    expect 1 "FALHA: $exe fora do PATH" run_verify || return 1
  done
  # Sem --path vale o PATH de quem chamou, que o reexec leva adiante.
  run env -u WSL_INTEROP PATH="$FAKE/bin:$PATH" bash "$VERIFY" --root "$ROOT"
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"FALHA: cmd.exe fora do PATH"* ]]
}

# D05-18: os diretórios fixos (/usr/sbin:/usr/bin:/sbin:/bin, sob a raiz)
# entram sempre, somados ao PATH de quem chamou; PATH vazio conta como só eles.
case_exe_dirs_fixos() {
  local exe dir
  for exe in wsl.exe cmd.exe; do
    for dir in usr/sbin usr/bin sbin bin; do
      make_fake_root
      mkdir -p "$ROOT/$dir"
      fake_exit "$ROOT/$dir/$exe" FAKE_EXE_RC 0
      expect 1 "FALHA: $exe fora do PATH: encontrado em $ROOT/$dir/$exe" run_verify || return 1
      run env -u WSL_INTEROP bash "$VERIFY" --root "$ROOT" --path ""
      [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"FALHA: $exe fora do PATH: encontrado em $ROOT/$dir/$exe"* ]] || return 1
      run env -u WSL_INTEROP PATH= /bin/bash "$VERIFY" --root "$ROOT"
      [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"FALHA: $exe fora do PATH: encontrado em $ROOT/$dir/$exe"* ]] || return 1
    done
  done
}

# /mnt/c como diretório, arquivo ou link sem destino.
case_mnt_c() {
  make_fake_root
  mkdir -p "$ROOT/mnt/c"
  expect 1 "FALHA: nenhuma unidade do Windows" run_verify || return 1
  make_fake_root
  : > "$ROOT/mnt/c"
  expect 1 "FALHA: nenhuma unidade do Windows" run_verify || return 1
  make_fake_root
  ln -s /nada "$ROOT/mnt/c"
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
  # O lock sozinho também conta: o /run é tmpfs, o lock é deste boot.
  for p in mnt/wslg/ tmp/.X11-unix/X0 run/user/1000/wayland-0 run/user/1000/wayland-0.lock; do
    make_fake_root
    mkdir -p "$ROOT/${p%/*}"
    [[ "$p" == */ ]] || : > "$ROOT/$p"
    expect 1 "FALHA: WSLg e GPU" run_verify || return 1
  done
  make_fake_root
  printf '%s\n' 'drivers /usr/lib/wsl/drivers 9p ro,aname=drivers;fmask=222 0 0' >> "$ROOT/proc/mounts"
  expect 1 "FALHA: WSLg e GPU" run_verify || return 1
  make_fake_root
  mkdir -p "$ROOT/tmp/.X11-unix"
  chmod 0000 "$ROOT/tmp/.X11-unix"
  expect 2 "não verificado: WSLg e GPU" run_verify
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
  expect 1 "FALHA: /mnt/wsl" run_verify || return 1
  make_fake_root
  chmod 0000 "$ROOT/mnt/wsl"
  expect 2 "não verificado: /mnt/wsl" run_verify || return 1
  # Só x, sem r: atravessa, mas não lista o que há dentro.
  make_fake_root
  chmod 0111 "$ROOT/mnt/wsl"
  expect 2 "não verificado: /mnt/wsl" run_verify
}

case_discos() {
  make_fake_root
  : > "$ROOT/dev/sdb"
  chmod 0660 "$ROOT/dev/sdb"
  expect 1 "FALHA: discos das distros ilegíveis: sdb legível (grupo" run_verify || return 1
  # Leitura sem escrita basta para ler o ext4.
  chmod 0440 "$ROOT/dev/sdb"
  expect 1 "FALHA: discos das distros ilegíveis: sdb legível" run_verify || return 1
  make_fake_root
  chmod 0000 "$ROOT/dev"
  expect 2 "não verificado: discos das distros" run_verify || return 1
  # Só leitura, sem x: lista os nomes, mas não abre nem confere nenhum.
  make_fake_root
  : > "$ROOT/dev/sdb"
  chmod 0660 "$ROOT/dev/sdb"
  chmod 0444 "$ROOT/dev"
  expect 2 "não verificado: discos das distros" run_verify
}

case_sudo() {
  make_fake_root
  expect 0 "ok: usuário não vira root" run_verify || return 1
  fake_sudo
  expect 0 "ok: usuário não vira root" run_verify || return 1
  printf '0\n' > "$FAKE/sudo-rc"
  expect 1 "FALHA: usuário não vira root" run_verify
}

# O wsl.conf como o WSL o lê: seção e chave sem caixa, # comenta, o padrão
# é true e, com a chave repetida, vale a primeira linha, mesmo com valor
# inválido (que deixa o padrão true).
conf_says() { # <código> <conteúdo do wsl.conf>
  make_fake_root
  printf '%b' "$2" > "$ROOT/etc/wsl.conf"
  expect "$1" "PATH do Windows fora do PATH" run_verify
}

case_append_path() {
  conf_says 0 '[interop]\nappendWindowsPath=false\n' || return 1
  conf_says 0 '[Interop]\n  AppendWindowsPath = FALSE  # sem PATH do Windows\n' || return 1
  conf_says 0 '[interop]\nappendWindowsPath=0\n' || return 1
  conf_says 1 '[interop]\nappendWindowsPath=true\n' || return 1
  conf_says 1 '[interop]\nenabled=false\n' || return 1
  conf_says 1 '[automount]\nappendWindowsPath=false\n' || return 1
  conf_says 1 '[interop]\n# appendWindowsPath=false\n' || return 1
  conf_says 0 '[interop]\nappendWindowsPath=false\nappendWindowsPath=true\n' || return 1
  conf_says 0 '[interop]\nappendWindowsPath=false\n[Interop]\nappendwindowspath=true\n' || return 1
  conf_says 1 '[interop]\nappendWindowsPath=true\nappendWindowsPath=false\n' || return 1
  conf_says 1 '[interop]\nappendWindowsPath=nao\nappendWindowsPath=false\n' || return 1
  conf_says 1 '[interop]\nappendWindowsPath=\nappendWindowsPath=false\n' || return 1
  conf_says 1 '[interop]\nappendWindowsPath=false talvez\nappendWindowsPath=false\n' || return 1
  conf_says 0 '[interop]\nappendWindowsPath = "false"\nappendWindowsPath=true\n' || return 1
  make_fake_root
  rm "$ROOT/etc/wsl.conf"
  expect 1 "FALHA: PATH do Windows fora do PATH" run_verify || return 1
  make_fake_root
  chmod 0000 "$ROOT/etc/wsl.conf"
  expect 2 "não verificado: PATH do Windows fora do PATH" run_verify
}

case_falha_vence() {
  make_fake_root
  chmod 0000 "$ROOT/run/WSL"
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

case_limpo; report "verify: raiz limpa (WSLInterop global ligado) sai 0 sem chamar o gh" $?
case_exe_no_path; report "verify: wsl.exe ou cmd.exe no PATH sai 1" $?
case_exe_dirs_fixos; report "verify: wsl.exe ou cmd.exe nos diretórios fixos sai 1, com PATH vazio ou sem eles" $?
case_mnt_c; report "verify: /mnt/c diretório, arquivo ou link sai 1" $?
case_montagens; report "verify: drvfs por 9p, drvfs, virtiofs e letra de unidade saem 1" $?
case_mounts_ilegivel; report "verify: /proc/mounts ilegível sai 2, ou 1 com /mnt/c" $?
case_interop; report "verify: WSL_INTEROP ou socket de sessão sai 1; só o do init sai 0" $?
case_wslg_gpu; report "verify: WSLg, lock do wayland ou 9p de drivers sai 1; X11 ilegível sai 2" $?
case_mnt_wsl; report "verify: diretório atravessável em /mnt/wsl sai 1; /mnt/wsl ilegível ou só-x sai 2" $?
case_discos; report "verify: disco legível sai 1; /dev ilegível sai 2" $?
case_sudo; report "verify: sudo sem senha sai 1" $?
case_append_path; report "verify: appendWindowsPath diferente de false no wsl.conf (vale a primeira) sai 1; ilegível sai 2" $?
case_falha_vence; report "verify: FALHA vence não verificado" $?
case_rede; report "verify: AVISO lista portas do loopback e o modo espelhado" $?

finish
