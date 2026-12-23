#!/usr/bin/env bash
# Cria uma distro WSL descartável, prepara-a como root, roda a suíte do hello
# como devstack com DEVSTACK_E2E_ENV=wsl e destrói a distro (ADR 0025).
# Roda de dentro de uma distro WSL, sem chamar wsl.exe de outra distro além da
# criada nesta execução. Código: 0 passou; 1 um caso falhou; 2 o ambiente não
# subiu ou nada rodou.
set -euo pipefail
unset CDPATH
export LC_ALL=C.UTF-8

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
export E2E_ENV=windows
# shellcheck source=/dev/null # biblioteca comum do e2e, ao lado desta pasta
source "$script_dir/../lib.sh"

disk_full=/mnt/e2e-disk-full
bin_dir=""
name=""
created=0
install_called=0
wsl_exe=""
work=""
wsl_cwd=""
child_pid=""
uid=""
interop=""
caller_interop="${WSL_INTEROP:-}"

find_wsl() {
  local found=""
  if found="$(command -v wsl.exe 2>/dev/null)" && [[ -n "$found" ]]; then
    wsl_exe="$found"
    return 0
  fi
  if [[ -x /mnt/c/Windows/System32/wsl.exe ]]; then
    wsl_exe=/mnt/c/Windows/System32/wsl.exe
    return 0
  fi
  return 1
}

on_signal() {
  trap - INT TERM HUP
  if [[ -n "$child_pid" ]]; then
    kill -TERM "$child_pid" 2> /dev/null || true
    wait "$child_pid" 2> /dev/null || true
    child_pid=""
  fi
  exit 2
}

# Roda o wsl.exe com prazo, de /mnt/c quando existe; stdin é arquivo ou "-".
# Guarda stdout em $work/out e stderr em $work/err.
wsl_call() {
  local input="$1" status=0
  shift
  if [[ "$input" == "-" ]]; then
    (cd "$wsl_cwd" && exec timeout --kill-after=10 900 "$wsl_exe" "$@") \
      < /dev/null > "$work/out" 2> "$work/err" &
  else
    (cd "$wsl_cwd" && exec timeout --kill-after=10 900 "$wsl_exe" "$@") \
      < "$input" > "$work/out" 2> "$work/err" &
  fi
  child_pid=$!
  wait "$child_pid" || status=$?
  child_pid=""
  return "$status"
}

show_failure() {
  if [[ -s "$work/err" ]]; then
    tr -d '\000\r' < "$work/err" | tail -n 30 >&2 || true
  fi
}

is_listed() {
  local list line
  list="$(tr -d '\000\r' < "$work/out")"
  while IFS= read -r line; do
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    [[ -n "$line" ]] || continue
    if [[ "${line,,}" == "${name,,}" ]]; then
      return 0
    fi
  done <<< "$list"
  return 1
}

distro_exists() {
  local status=0
  wsl_call - --list --quiet || status=$?
  if [[ "$status" -ne 0 ]]; then
    e2e_die "wsl.exe --list falhou (código $status); nada foi feito"
  fi
  is_listed
}

install_distro() {
  local status=0
  install_called=1
  wsl_call - --install Ubuntu-26.04 --name "$name" --no-launch || status=$?
  if [[ "$status" -ne 0 ]]; then
    show_failure
    return 1
  fi
  created=1
}

prepare_distro() {
  local status=0
  wsl_call "$script_dir/prepare.sh" -d "$name" -u root -- bash -s -- "$name" || status=$?
  if [[ "$status" -ne 0 ]]; then
    show_failure
    return 1
  fi
}

make_bin_dir() {
  local status=0
  if [[ -d /mnt/wsl ]]; then
    bin_dir="$(mktemp -d /mnt/wsl/devstack-e2e-XXXXXX)" || status=$?
  else
    bin_dir="$(mktemp -d "${TMPDIR:-/tmp}/devstack-e2e.XXXXXX")" || status=$?
  fi
  if [[ "$status" -ne 0 || -z "$bin_dir" ]]; then
    e2e_die "não criou a pasta compartilhada dos binários"
  fi
  chmod 0755 "$bin_dir"
  cp "$work/devstack" "$bin_dir/devstack" || return 1
  cp "$work/suite.test" "$bin_dir/suite.test" || return 1
  chmod 0755 "$bin_dir/devstack" "$bin_dir/suite.test"
}

read_uid() {
  local status=0 value=""
  wsl_call - -d "$name" -u root -- id -u devstack || status=$?
  if [[ "$status" -ne 0 ]]; then
    return 1
  fi
  value="$(tr -d '\000\r' < "$work/out")"
  value="${value//[[:space:]]/}"
  if [[ ! "$value" =~ ^[0-9]+$ ]]; then
    e2e_die "uid do devstack inválido na distro: ${value:-vazio}"
  fi
  uid="$value"
}

read_interop() {
  local status=0 value=""
  wsl_call - -d "$name" -u root -- printenv WSL_INTEROP || status=$?
  if [[ "$status" -eq 0 ]]; then
    value="$(tr -d '\000\r' < "$work/out")"
    value="${value%%$'\n'*}"
  fi
  if [[ -z "$value" ]]; then
    value="$caller_interop"
  fi
  if [[ -n "$value" ]]; then
    interop="$value"
  fi
}

run_suite() {
  local status=0
  local -a envs=(
    PATH=/usr/sbin:/usr/bin:/sbin:/bin
    HOME=/home/devstack
    "XDG_RUNTIME_DIR=/run/user/$uid"
    "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$uid/bus"
    "DEVSTACK_BINARY=$bin_dir/devstack"
    "DEVSTACK_SHA256=$E2E_SHA"
    DEVSTACK_E2E_ENV=wsl
    "DEVSTACK_E2E_DISK_FULL=$disk_full"
  )
  if [[ -n "$interop" ]]; then
    envs+=("WSL_INTEROP=$interop")
  fi
  wsl_call - -d "$name" -u devstack --exec /usr/bin/env -i "${envs[@]}" \
    "$bin_dir/suite.test" -test.v || status=$?
  tr -d '\000\r' < "$work/out" || true
  if [[ -s "$work/err" ]]; then
    tr -d '\000\r' < "$work/err" >&2 || true
  fi
  if [[ "$status" -eq 0 ]]; then
    return 0
  fi
  if [[ "$status" -eq 1 ]]; then
    return 1
  fi
  return 2
}

marker_name() {
  local status=0 raw=""
  wsl_call - -d "$name" -u root -- cat /etc/devstack-e2e || status=$?
  if [[ "$status" -ne 0 ]]; then
    return "$status"
  fi
  raw="$(tr -d '\000\r' < "$work/out")"
  raw="${raw#"${raw%%[![:space:]]*}"}"
  raw="${raw%"${raw##*[![:space:]]}"}"
  printf '%s' "$raw"
  return 0
}

destroy_distro() {
  local status=0 marker=""
  [[ "$created" -eq 1 ]] || return 0
  if [[ "$name" != devstack-e2e-* ]]; then
    echo "e2e/windows: não destrói $name: nome sem o prefixo devstack-e2e-" >&2
    return 1
  fi
  if marker="$(marker_name)"; then
    if [[ "$marker" != "$name" ]]; then
      echo "e2e/windows: não destrói $name: marcador /etc/devstack-e2e tem \"$marker\", esperado \"$name\"" >&2
      return 1
    fi
  else
    status=$?
    if [[ "$status" -eq 124 ]]; then
      echo "e2e/windows: não destrói $name: leitura do marcador expirou" >&2
      return 1
    fi
    status=0
  fi
  wsl_call - --unregister "$name" || status=$?
  if [[ "$status" -ne 0 ]]; then
    echo "e2e/windows: falha ao destruir $name (código $status)" >&2
    return 1
  fi
  created=0
  return 0
}

cleanup() {
  local status=$? list_status=0
  trap - EXIT INT TERM HUP
  trap '' INT TERM HUP
  set +e
  if [[ "$install_called" -eq 1 ]]; then
    wsl_call - --list --quiet
    list_status=$?
    if [[ "$list_status" -ne 0 ]]; then
      echo "e2e/windows: wsl.exe --list falhou na limpeza (código $list_status); a distro $name pode ter sobrado" >&2
      status=2
      created=0
    elif is_listed; then
      created=1
    else
      created=0
    fi
  fi
  if [[ "$created" -eq 1 ]]; then
    if ! destroy_distro; then
      status=2
    fi
  fi
  if [[ -n "$bin_dir" ]]; then
    rm -rf -- "$bin_dir"
  fi
  if [[ -n "$work" ]]; then
    rm -rf -- "$work"
  fi
  exit "$status"
}

main() {
  local status=0
  e2e_no_args "$@"
  find_wsl || e2e_die "wsl.exe ausente no PATH e em /mnt/c/Windows/System32/wsl.exe; nada foi executado"
  e2e_require_go
  trap cleanup EXIT
  trap on_signal INT TERM HUP
  e2e_new_work
  work="$E2E_WORK"
  if [[ -d /mnt/c ]]; then
    wsl_cwd=/mnt/c
  else
    wsl_cwd=/
  fi
  e2e_new_name 4 || e2e_die "não gerou nome aleatório"
  name="$E2E_NAME"
  if distro_exists; then
    e2e_die "a distro $name já existe; nada foi feito"
  fi
  e2e_build_binaries || e2e_die "não construiu os binários"
  install_distro || e2e_die "wsl.exe --install falhou"
  prepare_distro || e2e_die "a preparação da distro falhou"
  make_bin_dir || e2e_die "não copiou os binários para a pasta compartilhada"
  e2e_binary_sha || e2e_die "não calculou o SHA-256 do binário"
  read_uid || e2e_die "não leu o uid do devstack"
  read_interop
  run_suite || status=$?
  e2e_report_status "$status"
}

main "$@"
