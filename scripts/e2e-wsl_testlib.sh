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

make_fake_wsl() {
  cat > "$FAKEBIN/wsl.exe" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$FAKE_WSL_LOG"
distro=""
prev=""
for a in "$@"; do
  case "$prev" in -d | --name) distro=$a ;; esac
  prev=$a
done
case " $* " in
  *" --list --quiet "*)
    if [ -n "${FAKE_WSL_LIST:-}" ]; then
      printf '%s\n' "$FAKE_WSL_LIST" | sed 's/$/\r/' | iconv -f UTF-8 -t UTF-16LE
    fi
    exit "${FAKE_LIST_RC:-0}" ;;
  *" --install "*)
    [ "${FAKE_INSTALL_RC:-0}" -eq 0 ] || exit "$FAKE_INSTALL_RC"
    printf '%s' "$distro" > "$FAKE_WSL_STATE/name"
    exit 0 ;;
  *" --unregister "*)
    exit "${FAKE_UNREGISTER_RC:-0}" ;;
  *" -u root -- bash -s"*)
    printf '%s' "${FAKE_MARKER:-$distro}" > "$FAKE_WSL_STATE/marker"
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
  *" -u devstack "*)
    if [ -n "${FAKE_SUITE_BLOCK:-}" ]; then
      : > "$FAKE_SUITE_BLOCK"
      exec sleep 30
    fi
    exit "${FAKE_SUITE_RC:-0}" ;;
esac
exit 0
EOF
  chmod +x "$FAKEBIN/wsl.exe"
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

setup_e2e() {
  WORK="$(mktemp -d)"
  REPO="$WORK/repo"
  FAKEBIN="$WORK/bin"
  mkdir -p "$REPO/e2e/windows" "$REPO/.tools/bin" "$FAKEBIN"
  cp "$ROOT/e2e/lib.sh" "$REPO/e2e/lib.sh"
  cp "$ROOT/e2e/windows/run.sh" "$REPO/e2e/windows/run.sh"
  cp "$ROOT/e2e/windows/prepare.sh" "$REPO/e2e/windows/prepare.sh"
  make_fake_go
  make_fake_wsl
  make_without_helper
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
