#!/usr/bin/env bash
# Cria o container Linux do e2e, copia o binário e o teste compilado, roda a
# suíte do hello como usuário comum e destrói o container (ADR 0025).
# Código: 0 passou; 1 um caso falhou; 2 o ambiente não subiu ou nada rodou.
set -euo pipefail
unset CDPATH

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
root="$(cd -- "$script_dir/../.." && pwd -P)"
go="$root/.tools/bin/go"
disk_full=/mnt/e2e-disk-full
bin_path=/opt/e2e/devstack
test_path=/opt/e2e/suite.test
name=""
image=""
work=""
uid=""

cleanup() {
  if [[ -n "$name" ]]; then
    podman rm -f "$name" > /dev/null 2>&1 || true
  fi
  if [[ -n "$image" ]]; then
    podman rmi -f "$image" > /dev/null 2>&1 || true
  fi
  if [[ -n "$work" ]]; then
    rm -rf -- "$work"
  fi
  return 0
}

die() {
  echo "e2e/linux: $1" >&2
  exit 2
}

if [[ "$#" -ne 0 ]]; then
  echo "uso: bash e2e/linux/run.sh" >&2
  exit 2
fi
if ! command -v podman > /dev/null 2>&1; then
  echo "e2e/linux: podman ausente no PATH; nada foi executado" >&2
  exit 2
fi
if [[ ! -x "$go" ]]; then
  echo "e2e/linux: .tools/bin/go ausente; rode bash scripts/tools.sh" >&2
  exit 2
fi

trap cleanup EXIT
trap 'exit 2' INT TERM HUP
if ! work="$(mktemp -d "${TMPDIR:-/tmp}/devstack-e2e.XXXXXX")"; then
  die "não criou pasta temporária"
fi

new_name() {
  local hex
  hex="$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')" || return 1
  [[ -n "$hex" ]] || return 1
  name="devstack-e2e-$hex"
  image="devstack-e2e:$hex"
}

build_binaries() {
  (cd "$root" && env CGO_ENABLED=0 GOTOOLCHAIN=local GOENV=off GOWORK=off GOFLAGS= \
    "$go" build -o "$work/devstack" ./cmd/devstack) || return 1
  (cd "$root" && env CGO_ENABLED=0 GOTOOLCHAIN=local GOENV=off GOWORK=off GOFLAGS= \
    "$go" test -c -tags e2e -o "$work/suite.test" ./e2e/suite) || return 1
}

build_image() {
  local log="$work/build.log"
  if ! podman build -t "$image" -f "$script_dir/Containerfile" "$script_dir" > "$log" 2>&1; then
    tail -n 40 "$log" >&2 || true
    return 1
  fi
}

start_container() {
  podman run -d -t --name "$name" --cgroupns=private \
    --tmpfs "$disk_full:rw,size=64k,mode=1777" "$image" > /dev/null || return 1
  podman cp "$work/devstack" "$name:$bin_path" > /dev/null || return 1
  podman cp "$work/suite.test" "$name:$test_path" > /dev/null || return 1
}

diagnose() { # <unit opcional>
  local unit="${1:-}"
  echo "e2e/linux: unidades com falha:" >&2
  podman exec "$name" systemctl --failed --no-legend --no-pager >&2 || true
  echo "e2e/linux: últimas 20 linhas do journal:" >&2
  if [[ -n "$unit" ]]; then
    podman exec "$name" journalctl -b --no-pager -n 20 -u "$unit" >&2 || true
  else
    podman exec "$name" journalctl -b --no-pager -n 20 >&2 || true
  fi
  return 0
}

wait_systemd() {
  local i out
  for ((i = 0; i < 45; i++)); do
    out="$(podman inspect --format '{{.State.Running}}' "$name" 2>/dev/null || true)"
    if [[ "$out" != true ]]; then
      echo "e2e/linux: o container parou antes do systemd" >&2
      diagnose
      return 1
    fi
    out="$(podman exec "$name" systemctl is-system-running 2>/dev/null || true)"
    case "$out" in
      running | degraded) return 0 ;;
    esac
    sleep 2
  done
  echo "e2e/linux: systemd não ficou pronto em 90 s (último: ${out:-vazio})" >&2
  diagnose
  return 1
}

prepare_user() {
  uid="$(podman exec "$name" id -u devstack 2>/dev/null || true)"
  if [[ ! "$uid" =~ ^[0-9]+$ ]]; then
    echo "e2e/linux: usuário devstack ausente no container" >&2
    return 1
  fi
  if ! podman exec "$name" loginctl enable-linger devstack > /dev/null 2>&1; then
    echo "e2e/linux: loginctl enable-linger falhou" >&2
    return 1
  fi
  wait_user_manager
}

wait_user_manager() {
  local i out
  local env_args=(--env "XDG_RUNTIME_DIR=/run/user/$uid"
    --env "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$uid/bus")
  for ((i = 0; i < 45; i++)); do
    out="$(podman exec "$name" systemctl is-active "user@$uid.service" 2>/dev/null || true)"
    if [[ "$out" == failed ]]; then
      echo "e2e/linux: user@$uid.service falhou" >&2
      diagnose "user@$uid.service"
      return 1
    fi
    if [[ "$out" == active ]]; then
      out="$(podman exec -u devstack "${env_args[@]}" "$name" \
        systemctl --user is-system-running 2>/dev/null || true)"
      case "$out" in
        running | degraded) return 0 ;;
      esac
    fi
    sleep 2
  done
  echo "e2e/linux: user@$uid não ficou pronto em 90 s" >&2
  diagnose "user@$uid.service"
  return 1
}

run_suite() {
  local sha status=0
  sha="$(sha256sum "$work/devstack" 2>/dev/null)" || return 2
  sha="${sha%% *}"
  local env_args=(
    --env HOME=/home/devstack
    --env "XDG_RUNTIME_DIR=/run/user/$uid"
    --env "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$uid/bus"
    --env "DEVSTACK_BINARY=$bin_path"
    --env "DEVSTACK_SHA256=$sha"
    --env DEVSTACK_E2E_ENV=container
    --env "DEVSTACK_E2E_DISK_FULL=$disk_full"
  )
  if podman exec -u devstack -w /home/devstack "${env_args[@]}" \
    "$name" "$test_path" -test.v; then
    return 0
  else
    status=$?
  fi
  if [[ "$status" -eq 1 ]]; then
    return 1
  fi
  return 2
}

main() {
  local status
  new_name || die "não gerou nome aleatório"
  build_binaries || die "não construiu os binários"
  build_image || die "a imagem não construiu"
  start_container || die "o container não subiu"
  wait_systemd || die "o systemd não subiu"
  podman exec "$name" chmod 0755 "$bin_path" "$test_path" > /dev/null || die "não ajustou os binários"
  prepare_user || die "o usuário de teste não ficou pronto"
  status=0
  run_suite || status=$?
  case "$status" in
    0) echo "e2e/linux: suíte passou" ;;
    1) echo "e2e/linux: um caso falhou" >&2; exit 1 ;;
    2) echo "e2e/linux: nada rodou" >&2; exit 2 ;;
    *) echo "e2e/linux: erro inesperado da suíte (código $status)" >&2; exit 2 ;;
  esac
}

main "$@"
