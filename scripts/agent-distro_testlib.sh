#!/usr/bin/env bash
# Apoio comum às suítes de scripts/agent-distro/*.sh (carregado por source).
# Nada chama o WSL nem o GitHub: wsl.exe, gh, sudo, useradd, usermod, chown e apt-get são
# falsos, e as raízes de sistema de arquivos são temporárias.
# shellcheck disable=SC2034 # as variáveis são lidas pelas suítes que carregam este arquivo

CREATE="$SCRIPT_DIR/agent-distro/create.sh"
SETUP="$SCRIPT_DIR/agent-distro/setup.sh"
VERIFY="$SCRIPT_DIR/agent-distro/verify.sh"
VERIFY_LIB="$SCRIPT_DIR/agent-distro/verify-sondas.sh"
VSOCK_PROBE="$SCRIPT_DIR/agent-distro/vsock-probe.sh"
# PATH do sistema sem nada do Windows: só os falsos entram antes dele.
SYS_PATH="/usr/bin:/bin"
# PATH fixo da invocação do operador (docs/agent-distro.md).
SAFE_PATH="/usr/sbin:/usr/bin:/sbin:/bin"
COPY_REL="usr/local/lib/devstack-agent/verify.sh"
USERNS_MSG="user namespace sem privilégio indisponível (AppArmor apparmor_restrict_unprivileged_userns ou kernel sem binfmt_misc por namespace, < 6.7); a suíte não pode provar a sonda MZ nem a cópia de root"

TMPDIRS=()
OUT="" ERR="" STATUS=0 FAILED=0
FAKE="" LOG="" ROOT=""

# shellcheck disable=SC2329 # chamada pelo trap EXIT
cleanup() {
  [ ${#TMPDIRS[@]} -gt 0 ] || return 0
  # Fixtures sem leitura (chmod 000, só x) voltam a ser apagáveis.
  chmod -R u+rwx "${TMPDIRS[@]}" 2> /dev/null
  rm -rf "${TMPDIRS[@]}"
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

finish() {
  [ "$FAILED" -eq 0 ] || exit 1
  exit 0
}

# Executável falso que sai com o valor da variável <var> (padrão <código>).
fake_exit() { # <caminho> <var> <código>
  printf "#!/bin/sh\nexit \"\${%s:-%s}\"\n" "$2" "$3" > "$1"
  chmod +x "$1"
}

# Executável falso que acrescenta "<nome> <argv>" ao arquivo $FAKE_CALLS e sai 0.
fake_log() { # <caminho>
  cat > "$1" <<'EOF'
#!/bin/sh
printf '%s %s\n' "${0##*/}" "$*" >> "$FAKE_CALLS"
EOF
  chmod +x "$1"
}

# Verdadeiro quando alguma linha do arquivo casa com a regex.
has_line() { # <arquivo> <regex>
  local line
  while IFS= read -r line; do
    [[ "$line" =~ $2 ]] && return 0
  done < "$1"
  return 1
}

# --- raiz falsa do verify.sh ---

# Raiz limpa: montagens Linux, o WSLInterop global ligado (como em toda distro
# do WSL 2: não é achado), o socket do init em /run/WSL, o resolv.conf em
# /mnt/wsl, um disco sem leitura e o wsl.conf que o setup.sh escreve, com
# appendWindowsPath=false. O sudo falso fica em <raiz>/usr/bin e lê o código
# de $FAKE/sudo-rc, porque o verify roda com o ambiente limpo (env -i).
make_fake_root() {
  new_tmp FAKE
  ROOT="$FAKE/root"
  mkdir -p "$FAKE/bin" "$ROOT/usr/bin" "$ROOT/etc" "$ROOT/proc/sys/fs/binfmt_misc" "$ROOT/proc/net" \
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
  printf '1\n' > "$FAKE/sudo-rc"
  printf '[interop]\nenabled=false\nappendWindowsPath=false\n\n[user]\ndefault=agent\n' \
    > "$ROOT/etc/wsl.conf"
}

# Liga o sudo falso, que sai com o código de $FAKE/sudo-rc.
fake_sudo() {
  cat > "$ROOT/usr/bin/sudo" <<'EOF'
#!/bin/sh
exit "$(cat "${0%/usr/bin/sudo}/../sudo-rc")"
EOF
  chmod +x "$ROOT/usr/bin/sudo"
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

# Cópia instalada: o verify, a biblioteca das sondas e a sonda do vsock em
# <root>/usr/local/lib/devstack-agent.
install_copy() {
  local dir="$ROOT/${COPY_REL%/*}"
  mkdir -p "$dir"
  cp "$VERIFY" "$VERIFY_LIB" "$VSOCK_PROBE" "$dir/"
  chmod 0755 "$dir" "$dir/verify.sh" "$dir/vsock-probe.sh"
  chmod 0644 "$dir/verify-sondas.sh"
}

# Roda <verify> na raiz real, num namespace de usuário sem rede e com um
# binfmt_misc próprio: sem o WSLInterop do host, o MZ nunca chega ao Windows.
# Programas do host ficam tapados por falsos: o sudo sai 1; o python3 é o
# $FAKE/python3, ou um que sai 1, porque o vsock não tem namespace e a sonda
# tentaria o host de verdade; o timeout é o $FAKE/timeout, se ele existe.
# <reg> é um registro do binfmt, ou vazio; <env...> entra no ambiente do verify.
run_sealed() { # <verify> <reg> [env...]
  local verify="$1" reg="$2"
  shift 2
  printf '#!/bin/sh\nexit 1\n' > "$FAKE/nada"
  chmod +x "$FAKE/nada"
  [ -e "$FAKE/python3" ] || cp "$FAKE/nada" "$FAKE/python3"
  # shellcheck disable=SC2016 # o script é do bash -c, expande lá dentro
  run unshare -rmn bash -c '
    fake="$1" reg="$2"
    shift 2
    mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc || exit 99
    [ -z "$reg" ] || printf "%s" "$reg" > /proc/sys/fs/binfmt_misc/register || exit 98
    [ ! -e "$fake/timeout" ] || mount --bind "$fake/timeout" /usr/bin/timeout || exit 97
    [ ! -e /usr/bin/sudo ] || mount --bind "$fake/nada" /usr/bin/sudo || exit 96
    [ ! -e /usr/bin/python3 ] || mount --bind "$fake/python3" /usr/bin/python3 || exit 95
    exec "$@"' _ "$FAKE" "$reg" env -u WSL_INTEROP "$@" /bin/bash "$verify" --path "$FAKE/bin"
}

# Os casos de namespace pedem user namespace sem privilégio e binfmt_misc por
# namespace; sem isso o caso falha dizendo o que falta.
userns_ok() {
  unshare -rmn sh -c 'mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc' > /dev/null 2>&1 &&
    unshare --map-user=4242 --map-group=0 true > /dev/null 2>&1 && return 0
  STATUS=0 OUT="" ERR="$USERNS_MSG"
  return 1
}

# --- create.sh com o wsl.exe falso ---

# Invocação limpa do verify (regex): env -i, PATH fixo, bash sem rc.
CLEAN_RUN='/usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin /bin/bash --noprofile --norc /usr/local/lib/devstack-agent/verify\.sh'

# wsl.exe falso: uma linha de log por chamada; --list em UTF-16LE com CRLF (pior
# caso); guarda o que chega por dd; cada etapa sai com o código pedido.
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
    exit "${FAKE_LIST_RC:-0}"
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
  local -a envs=()
  while [ "$#" -gt 0 ] && [[ "$1" == *=* ]]; do
    envs+=("$1")
    shift
  done
  run env PATH="$FAKE/bin:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STORE="$FAKE/store" \
    "${envs[@]}" bash "$CREATE" "$@"
}

# Número da primeira linha do log que casa com a regex, ou 0. Confere só o
# contrato: o subcomando, a distro e o usuário de cada etapa.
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
