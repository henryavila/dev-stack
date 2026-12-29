#!/usr/bin/env bash
# Apoio ao e2e-wsl_test.sh: monta uma cópia temporária do e2e com wsl.exe,
# od e go falsos, sem chamar o WSL de verdade nem criar distro.

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd -P)"
SYS_PATH=/usr/bin:/bin
WORK=""
REPO=""
FAKEBIN=""
LOG=""
STATE=""
CASE=""
export OUT ERR STATUS NAME
OUT=""
ERR=""
STATUS=0
FAILED=0
NAME=devstack-e2e-01020304

cleanup() {
  if [[ -n "$WORK" ]]; then
    rm -rf -- "$WORK"
  fi
  return 0
}

make_fake_go() {
  cat > "$REPO/.tools/bin/go" <<'EOF'
#!/bin/sh
out=""
while [ "$#" -gt 0 ]; do
  if [ "$1" = "-o" ]; then
    out=$2
    shift 2
  else
    shift
  fi
done
[ -n "$out" ] || exit 1
mkdir -p "$(dirname "$out")"
printf 'fake-bin\n' > "$out"
chmod 755 "$out"
EOF
  chmod +x "$REPO/.tools/bin/go"
}

make_fake_wsl_list() {
  cat > "$FAKEBIN/wsl.exe" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$FAKE_WSL_LOG"
distro=""
prev=""
for a in "$@"; do
  case "$prev" in -d | --name) distro=$a ;; esac
  prev=$a
done
# Como o de verdade: linhas com CR, em UTF-16, que é de onde vem o NUL.
say() {
  [ -z "$1" ] || printf '%s\n' "$1" | sed 's/$/\r/' | iconv -f UTF-8 -t UTF-16LE
}
case " $* " in
  *" --list --quiet "*)
    rc="${FAKE_LIST_RC:-0}"
    if [ -f "$FAKE_WSL_STATE/install_called" ] &&
      [ -n "${FAKE_LIST_FAIL_AFTER_INSTALL:-}" ]; then
      rc="$FAKE_LIST_FAIL_AFTER_INSTALL"
    fi
    if [ "$rc" -eq 0 ]; then
      if [ -n "${FAKE_WSL_LIST:-}" ]; then
        printf '%s\n' "$FAKE_WSL_LIST" | sed 's/$/\r/' | iconv -f UTF-8 -t UTF-16LE
      fi
      if [ -f "$FAKE_WSL_STATE/name" ]; then
        name="$(cat "$FAKE_WSL_STATE/name")"
        printf '%s\n' "$name" | sed 's/$/\r/' | iconv -f UTF-8 -t UTF-16LE
      fi
    fi
    exit "$rc" ;;
EOF
}

make_fake_wsl() {
  make_fake_wsl_list
  cat >> "$FAKEBIN/wsl.exe" <<'EOF'
  *" --install "*)
    rc="${FAKE_INSTALL_RC:-0}"
    register="${FAKE_INSTALL_REGISTER:-}"
    if [ -z "$register" ]; then
      if [ "$rc" -eq 0 ]; then
        register=1
      else
        register=0
      fi
    fi
    if [ "$register" -eq 1 ]; then
      printf '%s' "$distro" > "$FAKE_WSL_STATE/name"
    fi
    : > "$FAKE_WSL_STATE/install_called"
    say "${FAKE_INSTALL_OUT:-}"
    say "${FAKE_INSTALL_ERR:-}" >&2
    if [ -n "${FAKE_INSTALL_BLOCK:-}" ]; then
      : > "$FAKE_INSTALL_BLOCK"
      exec sleep 30
    fi
    exit "$rc" ;;
  *" --unregister "*)
    say "${FAKE_UNREGISTER_OUT:-}"
    [ "${FAKE_UNREGISTER_RC:-0}" -ne 0 ] || rm -f "$FAKE_WSL_STATE/name"
    exit "${FAKE_UNREGISTER_RC:-0}" ;;
  *" -u root -- bash -s"*)
    cat > "$FAKE_WSL_STATE/prepare"
    share="${!#}"
    [ ! -d "$share" ] || cp -a "$share" "$FAKE_WSL_STATE/share"
    printf '%s' "${FAKE_MARKER:-$distro}" > "$FAKE_WSL_STATE/marker"
    say "${FAKE_PREP_OUT:-}"
    exit "${FAKE_PREP_RC:-0}" ;;
  *" -u root -- cat /etc/devstack-e2e"*)
    [ -f "$FAKE_WSL_STATE/marker" ] || exit "${FAKE_MARKER_RC:-1}"
    cat "$FAKE_WSL_STATE/marker"
    printf '\n'
    exit 0 ;;
  *" -u root -- id -u devstack"*)
    printf '1000\r\n'
    exit 0 ;;
  *" -u root -- printenv WSL_INTEROP"*)
    [ -n "${FAKE_INTEROP-/run/WSL/1_interop}" ] || exit 1
    printf '%s\r\n' "${FAKE_INTEROP-/run/WSL/1_interop}"
    exit 0 ;;
  *" -u root -- id -u dono"*)
    printf '1001\r\n'
    exit 0 ;;
EOF
  make_fake_wsl_suite
}

make_fake_wsl_suite() {
  cat >> "$FAKEBIN/wsl.exe" <<'EOF'
  *" DEVSTACK_E2E_ENV=windows "*)
    printf 'caso windows/c consumidores=app-a-site\r\n'
    if [ -n "${FAKE_SUITE_BLOCK:-}" ]; then
      printf 'erro antes do corte\r\n' >&2
      printf '%s\n' "$$" > "$FAKE_SUITE_BLOCK"
      exec sleep 30
    fi
    case "$*" in
      *" DEVSTACK_E2E_HALF=antes "*) exit "${FAKE_RC_ANTES:-0}" ;;
      *" DEVSTACK_E2E_HALF=depois "*) exit "${FAKE_RC_DEPOIS:-0}" ;;
    esac
    exit 2 ;;
  *" -u devstack "*)
    if [ -n "${FAKE_SUITE_BLOCK:-}" ]; then
      : > "$FAKE_SUITE_BLOCK"
      exec sleep 30
    fi
    printf '%s' "${FAKE_SUITE_OUT:-}"
    printf '%s' "${FAKE_SUITE_ERR:-}" >&2
    exit "${FAKE_SUITE_RC:-0}" ;;
esac
exit 0
EOF
  chmod +x "$FAKEBIN/wsl.exe"
}

make_fake_mktemp() {
  cat > "$FAKEBIN/mktemp" <<'EOF'
#!/bin/sh
out="$(/usr/bin/mktemp "$@")" || exit $?
if [ -n "${FAKE_MKTEMP_LOG:-}" ]; then
  printf '%s\n' "$out" >> "$FAKE_MKTEMP_LOG"
fi
printf '%s\n' "$out"
EOF
  chmod +x "$FAKEBIN/mktemp"
}

# Registra o prazo de cada chamada, e roda o timeout de verdade.
make_fake_timeout() {
  cat > "$FAKEBIN/timeout" <<'EOF'
#!/bin/sh
printf 'timeout %s\n' "$*" >> "$FAKE_WSL_STATE/timeout"
exec /usr/bin/timeout "$@"
EOF
  chmod +x "$FAKEBIN/timeout"
}

make_without_helper() {
  cat > "$WORK/no-mnt-c.sh" <<'EOF'
#!/usr/bin/env bash
set -uo pipefail
if [[ -e /mnt/c ]]; then
  mount --bind "$1" /mnt/c || exit 99
fi
exec env PATH="$2" bash "$3"
EOF
  chmod +x "$WORK/no-mnt-c.sh"
}

# Uma máquina de mentira num namespace: o /mnt e o /etc de verdade somem, e com
# eles o Windows desta máquina. O primeiro argumento diz o que existe do runner
# e que marcador a distro tem; o resto é o comando.
make_box() {
  cat > "$WORK/box.sh" <<'EOF'
#!/usr/bin/env bash
set -uo pipefail
have="$1"
shift
mount -t tmpfs tmpfs /mnt || exit 99
mkdir -p /mnt/c || exit 99
if [[ "$have" == *usuario* ]]; then
  mkdir -p /mnt/c/Users/runneradmin || exit 99
fi
if [[ "$have" == *ferramentas* ]]; then
  mkdir -p /mnt/c/hostedtoolcache/windows || exit 99
fi
if [[ "$have" == *marcador* || "$have" == *alheio* ]]; then
  mount -t tmpfs tmpfs /etc || exit 99
  text=devstack-e2e-01020304
  [[ "$have" != *alheio* ]] || text=outra-distro
  [[ "$have" != *prefixo* ]] || text="x$text"
  [[ "$have" != *sufixo* ]] || text="${text}0"
  printf '%s\n' "$text" > /etc/devstack-e2e || exit 99
fi
exec "$@"
EOF
  chmod +x "$WORK/box.sh"
}

# As variáveis que o runner do GitHub põe saem do ambiente: no job do gate elas
# existem, e o teste passaria pela trava sem querer.
run_windows() { # <máquina> <argumentos do run.sh> <atribuições de ambiente...>
  local machine="$1" args="$2" err_file="$WORK/$CASE.err"
  local -a words=()
  shift 2
  read -r -a words <<< "$args"
  STATUS=0
  OUT="$(env -u GITHUB_ACTIONS -u RUNNER_ENVIRONMENT PATH="$FAKEBIN:$SYS_PATH" \
    FAKE_WSL_LOG="$LOG" FAKE_WSL_STATE="$STATE" FAKE_MKTEMP_LOG="$STATE/mktemp" "$@" \
    unshare -rm "$WORK/box.sh" "$machine" \
    bash "$REPO/e2e/windows/run.sh" "${words[@]}" 2> "$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
}

setup_e2e() {
  WORK="$(mktemp -d)"
  REPO="$WORK/repo"
  FAKEBIN="$WORK/bin"
  mkdir -p "$REPO/e2e/windows" "$REPO/e2e/suite/testdata" \
    "$REPO/internal/platform/wsl/scripts" "$REPO/.tools/bin" "$FAKEBIN"
  cp "$ROOT/bootstrap.sh" "$REPO/bootstrap.sh"
  cp "$ROOT/e2e/lib.sh" "$REPO/e2e/lib.sh"
  cp "$ROOT"/e2e/windows/*.sh "$REPO/e2e/windows/"
  cp -R "$ROOT/e2e/suite/testdata/fixture" "$REPO/e2e/suite/testdata/fixture"
  cp "$ROOT"/internal/platform/wsl/scripts/*.ps1 "$REPO/internal/platform/wsl/scripts/"
  make_fake_go
  make_fake_wsl
  make_fake_mktemp
  make_fake_timeout
  make_without_helper
  make_box
  cat > "$FAKEBIN/od" <<'EOF'
#!/bin/sh
printf ' 01 02 03 04\n'
EOF
  chmod +x "$FAKEBIN/od"
}

new_case() {
  CASE="$1"
  LOG="$WORK/$CASE.log"
  STATE="$WORK/$CASE.state"
  : > "$LOG"
  mkdir -p "$STATE"
}

run_run() { # <atribuições de ambiente do env...>
  local err_file="$WORK/$CASE.err"
  STATUS=0
  OUT="$(env PATH="$FAKEBIN:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STATE="$STATE" "$@" \
    bash "$REPO/e2e/windows/run.sh" 2> "$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
}

run_args() { # <argumentos do run.sh...>
  local err_file="$WORK/$CASE.err"
  STATUS=0
  OUT="$(env PATH="$FAKEBIN:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STATE="$STATE" \
    bash "$REPO/e2e/windows/run.sh" "$@" 2> "$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
}

log_has() {
  local text
  text="$(<"$LOG")"
  [[ "$text" == *"$1"* ]]
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

finish() {
  [[ "$FAILED" -eq 0 ]] || exit 1
  exit 0
}
