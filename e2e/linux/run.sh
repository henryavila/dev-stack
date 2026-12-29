#!/usr/bin/env bash
# Cria o container Linux do e2e, copia o binário, o bootstrap.sh, o teste
# compilado e a fixture, roda a suíte como devstack (sem sudo) e depois como
# dono (com sudo), e destrói o container. O caminho do bootstrap é uma terceira
# rodada, do dono, num container novo só para ela (ADR 0025; ADR 0028, item 4).
# Código, o pior das três rodadas: 0 passou; 1 um caso falhou; 2 o ambiente não
# subiu ou nada rodou.
set -euo pipefail
unset CDPATH

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
export E2E_ENV=linux
# shellcheck source=/dev/null # biblioteca comum do e2e, ao lado desta pasta
source "$script_dir/../lib.sh"

go="$E2E_GO"
disk_full=/mnt/e2e-disk-full
bin_path=/opt/e2e/devstack
test_path=/opt/e2e/suite.test
# Ao lado do binário, onde a suíte o procura.
bootstrap_path=/opt/e2e/bootstrap.sh
fixture_dir="$script_dir/../suite/testdata/fixture"
# Na pasta do dono, onde a suíte a procura: o projeto de uma pessoa mora no HOME.
fixture_path=/home/dono/fixture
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
  e2e_die "$1"
}

e2e_no_args "$@"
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
e2e_new_work
work="$E2E_WORK"

new_name() {
  local status=0
  e2e_new_name 8 || status=$?
  [[ "$status" -eq 0 ]] || return 1
  name="$E2E_NAME"
  image="devstack-e2e:${name#devstack-e2e-}"
}

build_binaries() {
  e2e_build_binaries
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
  podman cp "$E2E_ROOT/bootstrap.sh" "$name:$bootstrap_path" > /dev/null || return 1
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

# A fixture fica do dono e legível por todos, qualquer que seja o umask de quem
# fez o checkout: é o que o nginx vai servir.
copy_fixture() {
  podman cp "$fixture_dir" "$name:$fixture_path" > /dev/null || return 1
  podman exec "$name" chown -R dono:dono "$fixture_path" > /dev/null || return 1
  podman exec "$name" chmod -R u+rwX,go+rX "$fixture_path" > /dev/null || return 1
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

prepare_user() { # <usuário>; deixa o uid dele em "uid"
  uid="$(podman exec "$name" id -u "$1" 2>/dev/null || true)"
  if [[ ! "$uid" =~ ^[0-9]+$ ]]; then
    echo "e2e/linux: usuário $1 ausente no container" >&2
    return 1
  fi
  if ! podman exec "$name" loginctl enable-linger "$1" > /dev/null 2>&1; then
    echo "e2e/linux: loginctl enable-linger $1 falhou" >&2
    return 1
  fi
  wait_user_manager "$1"
}

wait_user_manager() { # <usuário>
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
      out="$(podman exec -u "$1" "${env_args[@]}" "$name" \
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

run_suite() { # <usuário> <ambiente> <rodada, só no container-dono>
  local status=0
  e2e_binary_sha || return 2
  local env_args=(
    --env "HOME=/home/$1"
    --env "XDG_RUNTIME_DIR=/run/user/$uid"
    --env "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$uid/bus"
    --env "DEVSTACK_BINARY=$bin_path"
    --env "DEVSTACK_SHA256=$E2E_SHA"
    --env "DEVSTACK_E2E_ENV=$2"
    --env "DEVSTACK_E2E_DISK_FULL=$disk_full"
  )
  if [[ -n "${3:-}" ]]; then
    env_args+=(--env "DEVSTACK_E2E_ROUND=$3")
  fi
  podman exec -u "$1" -w "/home/$1" "${env_args[@]}" \
    "$name" "$test_path" -test.v || status=$?
  if [[ "$status" -eq 0 ]]; then
    return 0
  fi
  if [[ "$status" -eq 1 ]]; then
    return 1
  fi
  return 2
}

# Os lugares de onde o install baixa: o Ubuntu, o mise e o node. O do Ubuntu é o
# arquivo que o apt lê: alguns espelhos recusam a listagem da pasta.
network_up() {
  local url codename
  codename="$(podman exec "$name" sed -n 's/^VERSION_CODENAME=//p' /etc/os-release)" || return 1
  for url in "http://archive.ubuntu.com/ubuntu/dists/$codename/InRelease" https://github.com/ https://nodejs.org/dist/; do
    if ! podman exec "$name" curl -fsSL -o /dev/null --retry 3 --retry-all-errors \
      --max-time 30 "$url" > /dev/null 2>&1; then
      echo "e2e/linux: sem rede para $url" >&2
      return 1
    fi
  done
}

# Os casos do dono baixam pacotes. Sem rede eles falhariam por fora do produto:
# é 2, e não 1. A conferência se repete depois de uma falha, porque a rede pode
# ter caído no meio.
run_dono() { # <rodada>
  local status=0
  network_up || return 2
  run_round dono container-dono "$1" || status=$?
  if [[ "$status" -eq 1 ]] && ! network_up; then
    return 2
  fi
  return "$status"
}

run_round() { # <usuário> <ambiente> [<rodada>]
  prepare_user "$1" || return 2
  run_suite "$1" "$2" "${3:-}"
}

# Um container do zero, com tudo no lugar.
new_container() {
  start_container || die "o container não subiu"
  wait_systemd || die "o systemd não subiu"
  podman exec "$name" chmod 0755 "$bin_path" "$test_path" "$bootstrap_path" > /dev/null || die "não ajustou os binários"
  copy_fixture || die "não copiou a fixture"
}

main() {
  local status round code
  new_name || die "não gerou nome aleatório"
  build_binaries || die "não construiu os binários"
  build_image || die "a imagem não construiu"
  new_container
  status=0
  run_round devstack container || status=$?
  # Cada uma roda mesmo se a anterior falhou.
  for round in casos bootstrap; do
    if [[ "$round" == bootstrap ]]; then
      podman rm -f "$name" > /dev/null || die "não destruiu o container das primeiras rodadas"
      new_container
    fi
    code=0
    run_dono "$round" || code=$?
    if ((code > status)); then
      status=$code
    fi
  done
  e2e_report_status "$status"
}

main "$@"
