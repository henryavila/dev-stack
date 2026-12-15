#!/usr/bin/env bash
# Testes de comportamento de scripts/agent-distro/*.sh. Nada chama o WSL: wsl.exe,
# gh, sudo, useradd, usermod e apt-get são falsos, e as raízes são temporárias.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CREATE="$SCRIPT_DIR/agent-distro/create.sh"
SETUP="$SCRIPT_DIR/agent-distro/setup.sh"
VERIFY="$SCRIPT_DIR/agent-distro/verify.sh"
# PATH do sistema sem nada do Windows: só os falsos entram antes dele.
SYS_PATH="/usr/bin:/bin"

TMPDIRS=()
OUT="" ERR="" STATUS=0 FAILED=0
FAKE="" LOG="" ROOT=""

# shellcheck disable=SC2329
cleanup() {
  [ ${#TMPDIRS[@]} -eq 0 ] || rm -rf "${TMPDIRS[@]}"
}
trap cleanup EXIT

# Cria um diretório temporário, apagado no fim, e o põe na variável $1.
new_tmp() {
  local d
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  printf -v "$1" '%s' "$d"
}

run() {
  local err_file
  err_file="$(mktemp)"
  STATUS=0
  OUT="$("$@" 2> "$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
  rm -f "$err_file"
}

report() {
  if [ "$2" -eq 0 ]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    printf '  status=%s\n  stdout: %s\n  stderr: %s\n' "$STATUS" "$OUT" "$ERR"
    FAILED=$((FAILED + 1))
  fi
}

# wsl.exe falso: uma linha de log por chamada; --list em UTF-16LE com CRLF (pior
# caso); guarda o que chega por dd; setup e verify saem com o código pedido.
make_fake_wsl() {
  new_tmp FAKE
  LOG="$FAKE/wsl.log"
  mkdir -p "$FAKE/bin" "$FAKE/store"
  : > "$LOG"
  cat > "$FAKE/bin/wsl.exe" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$FAKE_WSL_LOG"
case " $* " in
  *" --list "*)
    printf '%s\n' "${FAKE_WSL_LIST:-}" | sed 's/$/\r/' | iconv -f UTF-8 -t UTF-16LE
    exit 0
    ;;
  *" --install "*) exit "${FAKE_INSTALL_RC:-0}" ;;
  *" dd of="*)
    for a in "$@"; do
      case "$a" in of=*) cat > "$FAKE_WSL_STORE/${a##*/}" ;; esac
    done
    exit 0
    ;;
  *"/setup.sh "*) exit "${FAKE_SETUP_RC:-0}" ;;
  *"/verify.sh "*) exit "${FAKE_VERIFY_RC:-0}" ;;
esac
exit 0
EOF
  chmod +x "$FAKE/bin/wsl.exe"
}

run_create() {
  run env PATH="$FAKE/bin:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STORE="$FAKE/store" \
    "$@" bash "$CREATE"
}

# Número da primeira linha do log que casa com a regex, ou 0.
log_line() {
  local n=0 line
  while IFS= read -r line; do
    n=$((n + 1))
    if [[ "$line" =~ $1 ]]; then
      printf '%d' "$n"
      return 0
    fi
  done < "$LOG"
  printf '0'
}

# Executável falso que sai com o valor da variável <var> (padrão <código>).
fake_exit() { # <caminho> <var> <código>
  printf "#!/bin/sh\nexit \"\${%s:-%s}\"\n" "$2" "$3" > "$1"
  chmod +x "$1"
}

case_create_existente() {
  make_fake_wsl
  run_create FAKE_WSL_LIST=$'Ubuntu\nDevstack-Agent'
  [ "$STATUS" -eq 2 ] || return 1
  [[ "$ERR" == *"já existe"* ]] && [[ "$ERR" != *"null byte"* ]] || return 1
  [ "$(wc -l < "$LOG")" -eq 1 ] && [ "$(log_line '--list')" -eq 1 ]
}

case_create_dry_run() {
  make_fake_wsl
  run env PATH="$FAKE/bin:$SYS_PATH" FAKE_WSL_LOG="$LOG" bash "$CREATE" --dry-run
  [ "$STATUS" -eq 0 ] || return 1
  [ ! -s "$LOG" ] || return 1
  [[ "$OUT" == *"--install Ubuntu-26.04 --name devstack-agent"* ]] &&
    [[ "$OUT" == *"--terminate devstack-agent"* ]]
}

case_create_sequencia() {
  local inst cp_setup cp_verify setup term verify
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_VERIFY_RC=0
  [ "$STATUS" -eq 0 ] || return 1
  inst="$(log_line '--install Ubuntu-26\.04 --name devstack-agent --no-launch')"
  cp_setup="$(log_line '^-d devstack-agent -u root --exec dd of=/.*/setup\.sh')"
  cp_verify="$(log_line '^-d devstack-agent -u root --exec dd of=/.*/verify\.sh')"
  setup="$(log_line '^-d devstack-agent -u root --exec bash /.*/setup\.sh --user agent$')"
  term="$(log_line '^--terminate devstack-agent$')"
  verify="$(log_line '^-d devstack-agent -u agent --exec bash /.*/verify\.sh$')"
  [ "$inst" -gt 1 ] && [ "$cp_setup" -gt "$inst" ] && [ "$cp_verify" -gt "$inst" ] || return 1
  [ "$setup" -gt "$cp_setup" ] && [ "$setup" -gt "$cp_verify" ] || return 1
  [ "$term" -gt "$setup" ] && [ "$verify" -gt "$term" ] || return 1
  cmp -s "$FAKE/store/setup.sh" "$SETUP" && cmp -s "$FAKE/store/verify.sh" "$VERIFY"
}

case_create_devolve_verify() {
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_VERIFY_RC=1
  [ "$STATUS" -eq 1 ] || return 1
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_VERIFY_RC=2
  [ "$STATUS" -eq 2 ]
}

case_create_flags() {
  make_fake_wsl
  run env PATH="$FAKE/bin:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STORE="$FAKE/store" \
    FAKE_WSL_LIST="Ubuntu" bash "$CREATE" --name outra-distro --user bot
  [ "$STATUS" -eq 0 ] || return 1
  [ "$(log_line '--install Ubuntu-26\.04 --name outra-distro --no-launch')" -gt 0 ] &&
    [ "$(log_line '^-d outra-distro -u root --exec bash /.*/setup\.sh --user bot$')" -gt 0 ] &&
    [ "$(log_line '^-d outra-distro -u bot --exec bash /.*/verify\.sh$')" -gt 0 ]
}

case_create_setup_falha() {
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_SETUP_RC=3
  [ "$STATUS" -ne 0 ] || return 1
  [ "$(log_line '/setup\.sh --user')" -gt 0 ] || return 1
  [ "$(log_line '--terminate')" -eq 0 ] && [ "$(log_line 'bash /.*/verify\.sh')" -eq 0 ]
}

case_create_install_falha() {
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_INSTALL_RC=1
  [ "$STATUS" -eq 2 ] || return 1
  [ "$(log_line 'setup\.sh')" -eq 0 ]
}

# Comandos de conta e de pacote falsos para o setup.sh --root.
make_fake_setup() {
  new_tmp FAKE
  ROOT="$FAKE/root"
  mkdir -p "$FAKE/bin" "$ROOT/etc"
  : > "$ROOT/etc/passwd"
  cat > "$FAKE/bin/useradd" <<'EOF'
#!/usr/bin/env bash
root="" user=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --root | --shell) [ "$1" = --root ] && root="$2"; shift 2 ;;
    -*) shift ;;
    *) user="$1"; shift ;;
  esac
done
printf '%s:x:%s:%s::/home/%s:/bin/bash\n' "$user" "$(id -u)" "$(id -g)" "$user" >> "$root/etc/passwd"
mkdir -p "$root/home/$user"
EOF
  chmod +x "$FAKE/bin/useradd"
  fake_exit "$FAKE/bin/usermod" FAKE_USERMOD_RC 0
  cat > "$FAKE/bin/apt-get" <<'EOF'
#!/bin/sh
[ "$1" != "${FAKE_APT_FAIL:-}" ] || exit 100
EOF
  chmod +x "$FAKE/bin/apt-get"
}

run_setup() {
  run env PATH="$FAKE/bin:$SYS_PATH" "$@" bash "$SETUP" --root "$ROOT"
}

# Valor de <chave> na seção [<seção>] de um arquivo ini.
ini_get() {
  local file="$1" want_sec="$2" want_key="$3" sec="" line
  while IFS= read -r line; do
    case "$line" in
      '#'* | '') continue ;;
      '['*']') sec="${line:1:${#line}-2}" ;;
      *=*)
        if [ "$sec" = "$want_sec" ] && [ "${line%%=*}" = "$want_key" ]; then
          printf '%s' "${line#*=}"
          return 0
        fi
        ;;
    esac
  done < "$file"
  return 1
}

case_setup_wsl_conf() {
  local conf
  make_fake_setup
  run_setup
  [ "$STATUS" -eq 0 ] || return 1
  conf="$ROOT/etc/wsl.conf"
  [ "$(ini_get "$conf" interop enabled)" = "false" ] &&
    [ "$(ini_get "$conf" interop appendWindowsPath)" = "false" ] &&
    [ "$(ini_get "$conf" automount enabled)" = "false" ] &&
    [ "$(ini_get "$conf" automount mountFsTab)" = "false" ] &&
    [ "$(ini_get "$conf" user default)" = "agent" ] || return 1
  [ -d "$ROOT/home/agent/code" ]
}

case_setup_idempotente() {
  make_fake_setup
  run_setup
  [ "$STATUS" -eq 0 ] || return 1
  cp "$ROOT/etc/wsl.conf" "$FAKE/first.conf"
  run_setup
  [ "$STATUS" -eq 0 ] || return 1
  cmp -s "$FAKE/first.conf" "$ROOT/etc/wsl.conf" || return 1
  [ "$(grep -c '^agent:' "$ROOT/etc/passwd")" -eq 1 ]
}

case_setup_usuario() {
  make_fake_setup
  run env PATH="$FAKE/bin:$SYS_PATH" bash "$SETUP" --root "$ROOT" --user bot
  [ "$STATUS" -eq 0 ] || return 1
  [ "$(ini_get "$ROOT/etc/wsl.conf" user default)" = "bot" ] && [ -d "$ROOT/home/bot/code" ]
}

case_setup_apt_falha() {
  local sub
  for sub in update install; do
    make_fake_setup
    run_setup FAKE_APT_FAIL="$sub"
    [ "$STATUS" -eq 2 ] || return 1
  done
}

# Raiz falsa limpa: só montagens Linux e o 9p de drivers que toda distro tem.
make_fake_root() {
  new_tmp FAKE
  ROOT="$FAKE/root"
  mkdir -p "$FAKE/bin" "$ROOT/proc/sys/fs/binfmt_misc" "$ROOT/mnt/wsl"
  cat > "$ROOT/proc/mounts" <<'EOF'
/dev/sdd / ext4 rw,relatime,discard,errors=remount-ro,data=ordered 0 0
drivers /usr/lib/wsl/drivers 9p ro,nosuid,nodev,noatime,aname=drivers;fmask=222;dmask=222 0 0
none /mnt/wsl tmpfs rw,relatime 0 0
EOF
  printf 'nameserver 10.0.0.1\n' > "$ROOT/mnt/wsl/resolv.conf"
  cat > "$FAKE/bin/gh" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "${FAKE_GH_ADMIN:-false}"
exit "${FAKE_GH_RC:-0}"
EOF
  chmod +x "$FAKE/bin/gh"
}

run_verify() {
  run env "$@" bash "$VERIFY" --root "$ROOT" --path "$FAKE/bin"
}

case_verify_limpo() {
  make_fake_root
  run_verify
  [ "$STATUS" -eq 0 ]
}

case_verify_mnt_c() {
  make_fake_root
  mkdir -p "$ROOT/mnt/c"
  run_verify
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"FALHA: nenhuma unidade do Windows"* ]]
}

# Cada regra sozinha: 9p que serve o drvfs, tipo drvfs e letra de unidade.
case_verify_montagem_drvfs() {
  local line
  for line in 'none /mnt/x 9p rw,noatime,aname=drvfs;path=C:\;uid=1000 0 0' \
    'dados /dados drvfs rw 0 0' 'C:\134 /mnt/y virtiofs rw 0 0'; do
    make_fake_root
    printf '%s\n' "$line" >> "$ROOT/proc/mounts"
    run_verify
    [ "$STATUS" -eq 1 ] || return 1
  done
}

case_verify_interop() {
  make_fake_root
  printf 'enabled\ninterpreter /init\n' > "$ROOT/proc/sys/fs/binfmt_misc/WSLInterop"
  run_verify
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"FALHA: interop"* ]] || return 1
  printf 'disabled\ninterpreter /init\n' > "$ROOT/proc/sys/fs/binfmt_misc/WSLInterop"
  run_verify
  [ "$STATUS" -eq 0 ] || return 1
  printf 'enabled\ninterpreter /init\n' > "$ROOT/proc/sys/fs/binfmt_misc/WSLInterop-late"
  run_verify
  [ "$STATUS" -eq 1 ]
}

case_verify_exe_no_path() {
  local exe
  for exe in wsl.exe cmd.exe; do
    make_fake_root
    fake_exit "$FAKE/bin/$exe" FAKE_EXE_RC 0
    run_verify
    [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"FALHA: $exe fora do PATH"* ]] || return 1
  done
}

case_verify_mnt_wsl() {
  make_fake_root
  mkdir -p "$ROOT/mnt/wsl/vazio"
  run_verify
  [ "$STATUS" -eq 0 ] || return 1
  mkdir -p "$ROOT/mnt/wsl/outra-distro/home"
  run_verify
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"FALHA: /mnt/wsl"* ]]
}

case_verify_sudo() {
  make_fake_root
  fake_exit "$FAKE/bin/sudo" FAKE_SUDO_RC 1
  run_verify FAKE_SUDO_RC=1
  [ "$STATUS" -eq 0 ] || return 1
  run_verify FAKE_SUDO_RC=0
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"FALHA: usuário não vira root"* ]]
}

case_verify_gh() {
  make_fake_root
  run_verify FAKE_GH_ADMIN=true
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"FALHA: gh sem admin"* ]] || return 1
  run_verify FAKE_GH_ADMIN=false
  [ "$STATUS" -eq 0 ] || return 1
  run_verify FAKE_GH_RC=1
  [ "$STATUS" -eq 2 ] && [[ "$OUT" == *"não verificado: gh"* ]] || return 1
  rm -f "$FAKE/bin/gh"
  run_verify
  [ "$STATUS" -eq 2 ] && [[ "$OUT" == *"não verificado: gh sem admin"*"gh ausente"* ]]
}

# Decisão do D03B: FALHA vence "não verificado" no código de saída.
case_verify_falha_vence() {
  make_fake_root
  rm -f "$FAKE/bin/gh"
  mkdir -p "$ROOT/mnt/c"
  run_verify
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"não verificado"* ]]
}

case_create_existente; report "create: distro existente é recusada sem mexer" $?
case_create_dry_run; report "create: --dry-run não chama o wsl.exe" $?
case_create_sequencia; report "create: instala, copia, setup como root, terminate, verify" $?
case_create_devolve_verify; report "create: devolve o código do verify.sh" $?
case_create_flags; report "create: --name e --user chegam ao wsl.exe" $?
case_create_setup_falha; report "create: falha do setup para tudo" $?
case_create_install_falha; report "create: falha do install para tudo" $?
case_setup_wsl_conf; report "setup: wsl.conf com as chaves certas e ~/code" $?
case_setup_idempotente; report "setup: rodar duas vezes dá o mesmo resultado" $?
case_setup_usuario; report "setup: --user muda o usuário padrão" $?
case_setup_apt_falha; report "setup: falha do apt sai 2" $?
case_verify_limpo; report "verify: raiz limpa sai 0" $?
case_verify_mnt_c; report "verify: /mnt/c presente sai 1" $?
case_verify_montagem_drvfs; report "verify: montagem drvfs ou 9p de unidade sai 1" $?
case_verify_interop; report "verify: WSLInterop enabled sai 1, disabled sai 0" $?
case_verify_exe_no_path; report "verify: wsl.exe ou cmd.exe no PATH sai 1" $?
case_verify_mnt_wsl; report "verify: diretório legível em /mnt/wsl sai 1" $?
case_verify_sudo; report "verify: sudo sem senha sai 1" $?
case_verify_gh; report "verify: gh admin true 1, false 0, falha ou ausente 2" $?
case_verify_falha_vence; report "verify: FALHA vence não verificado" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
