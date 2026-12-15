#!/usr/bin/env bash
# Apoio comum às suítes de scripts/agent-distro/*.sh (carregado por source).
# Nada chama o WSL: wsl.exe, gh, sudo, useradd, usermod, chown e apt-get são
# falsos, e as raízes de sistema de arquivos são temporárias.
# shellcheck disable=SC2034 # as variáveis são lidas pelas suítes que carregam este arquivo

CREATE="$SCRIPT_DIR/agent-distro/create.sh"
SETUP="$SCRIPT_DIR/agent-distro/setup.sh"
VERIFY="$SCRIPT_DIR/agent-distro/verify.sh"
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
# /mnt/wsl e um disco sem leitura. O gh e o sudo falsos ficam em
# <raiz>/usr/bin e leem o comportamento de $FAKE/gh-http e $FAKE/sudo-rc,
# porque o verify roda com o ambiente limpo (env -i).
make_fake_root() {
  new_tmp FAKE
  ROOT="$FAKE/root"
  mkdir -p "$FAKE/bin" "$ROOT/usr/bin" "$ROOT/proc/sys/fs/binfmt_misc" "$ROOT/proc/net" \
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
  printf '403\n' > "$FAKE/gh-http"
  printf '1\n' > "$FAKE/sudo-rc"
  # Um GH_TOKEN no ambiente troca o token medido por um fraco (403).
  cat > "$ROOT/usr/bin/gh" <<'EOF'
#!/bin/sh
http="$(cat "${0%/usr/bin/gh}/../gh-http")"
[ -z "${GH_TOKEN:-}" ] || http=403
[ "$http" = none ] && exit 1
printf 'HTTP/2.0 %s X\r\n\r\n{}\n' "$http"
[ "$http" = 200 ]
EOF
  chmod +x "$ROOT/usr/bin/gh"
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

# Cópia instalada: o verify roda de <root>/usr/local/lib/devstack-agent.
install_copy() {
  mkdir -p "$ROOT/${COPY_REL%/*}"
  cp "$VERIFY" "$ROOT/$COPY_REL"
  chmod 0755 "$ROOT/${COPY_REL%/*}" "$ROOT/$COPY_REL"
}

# Os casos de namespace pedem user namespace sem privilégio e binfmt_misc por
# namespace; sem isso o caso falha dizendo o que falta.
userns_ok() {
  unshare -rmn sh -c 'mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc' > /dev/null 2>&1 &&
    unshare --map-user=4242 --map-group=0 true > /dev/null 2>&1 && return 0
  STATUS=0 OUT="" ERR="$USERNS_MSG"
  return 1
}
