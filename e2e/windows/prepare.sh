#!/usr/bin/env bash
# Prepara, como root, a distro WSL descartável do e2e (ADR 0025). Recebe o
# nome da distro criada pelo e2e/windows/run.sh, o modo (wsl, ou antes, para os
# casos que mudam o Windows) e a pasta compartilhada. Roda por stdin, com bash -s.
# Código: 0 pronta; outro, algum passo falhou.
set -euo pipefail
unset CDPATH
export DEBIAN_FRONTEND=noninteractive LC_ALL=C.UTF-8

name="${1:-}"
mode="${2:-wsl}"
share="${3:-}"
if [[ ! "$name" =~ ^devstack-e2e-[0-9a-f]{8}$ ]]; then
  echo "e2e/windows: nome inválido na preparação: $name" >&2
  exit 2
fi
# O marcador vem antes de qualquer efeito: a trava de destruição o confere.
printf '%s\n' "$name" > /etc/devstack-e2e
chmod 0644 /etc/devstack-e2e

disk_full=/mnt/e2e-disk-full
allowed_unit=devstack-e2e-allowed
denied_unit=devstack-e2e-denied
rule=/etc/polkit-1/rules.d/49-devstack-e2e.rules
uid=""
user=devstack
packages=(libpam-systemd bubblewrap polkitd sudo)
if [[ "$mode" == antes ]]; then
  user=dono
  # O que o Containerfile do e2e no Linux põe, e o script(1), do bsdutils, que dá
  # o terminal.
  packages=(libpam-systemd bsdutils sudo git curl ca-certificates xz-utils iproute2 openssl)
fi

diagnose() { # <unit opcional>
  local unit="${1:-}"
  echo "e2e/windows: unidades com falha:" >&2
  systemctl --failed --no-legend --no-pager >&2 || true
  echo "e2e/windows: últimas 20 linhas do journal:" >&2
  if [[ -n "$unit" ]]; then
    journalctl -b --no-pager -n 20 -u "$unit" >&2 || true
  else
    journalctl -b --no-pager -n 20 >&2 || true
  fi
  return 0
}

install_packages() {
  apt-get update
  apt-get install -y --no-install-recommends "${packages[@]}"
}

make_user() {
  if ! id -u "$user" > /dev/null 2>&1; then
    useradd --create-home --shell /bin/bash "$user"
  fi
  uid="$(id -u "$user")"
  if [[ ! "$uid" =~ ^[0-9]+$ ]]; then
    echo "e2e/windows: usuário $user sem uid válido" >&2
    return 1
  fi
}

wait_systemd() {
  local i out=""
  for ((i = 0; i < 45; i++)); do
    out="$(systemctl is-system-running 2>/dev/null || true)"
    case "$out" in
      running | degraded) return 0 ;;
    esac
    sleep 2
  done
  echo "e2e/windows: systemd não ficou pronto em 90 s (último: ${out:-vazio})" >&2
  diagnose
  return 1
}

enable_linger() {
  if ! loginctl enable-linger "$user"; then
    echo "e2e/windows: loginctl enable-linger falhou" >&2
    return 1
  fi
}

wait_user_manager() {
  local i out=""
  for ((i = 0; i < 45; i++)); do
    out="$(systemctl is-active "user@$uid.service" 2>/dev/null || true)"
    if [[ "$out" == failed ]]; then
      echo "e2e/windows: user@$uid.service falhou" >&2
      diagnose "user@$uid.service"
      return 1
    fi
    if [[ "$out" == active ]]; then
      out="$(runuser -u "$user" -- env "XDG_RUNTIME_DIR=/run/user/$uid" \
        "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$uid/bus" \
        systemctl --user is-system-running 2>/dev/null || true)"
      case "$out" in
        running | degraded) return 0 ;;
      esac
    fi
    sleep 2
  done
  echo "e2e/windows: user@$uid não ficou pronto em 90 s" >&2
  diagnose "user@$uid.service"
  return 1
}

mount_disk_full() {
  install -d -m 1777 "$disk_full"
  mount -t tmpfs -o size=64k,mode=1777 tmpfs "$disk_full"
}

write_units() {
  local u
  for u in "$allowed_unit" "$denied_unit"; do
    cat > "/etc/systemd/system/$u.service" <<EOF
[Unit]
Description=devstack e2e polkit fixture $u

[Service]
ExecStart=/bin/sleep 3600
EOF
    chmod 0644 "/etc/systemd/system/$u.service"
  done
  systemctl daemon-reload
}

write_rule() {
  if [[ ! -d /etc/polkit-1/rules.d ]]; then
    echo "e2e/windows: /etc/polkit-1/rules.d ausente (polkitd não instalado)" >&2
    return 1
  fi
  cat > "$rule" <<EOF
// Fixture do e2e: o usuário devstack sobe só a $allowed_unit.service.
polkit.addRule(function(action, subject) {
  if (action.id == "org.freedesktop.systemd1.manage-units" &&
      action.lookup("unit") == "$allowed_unit.service" &&
      subject.user == "devstack") {
    return polkit.Result.YES;
  }
});
EOF
  chmod 0644 "$rule"
}

start_polkit() {
  local i out=""
  systemctl restart polkit.service > /dev/null 2>&1 || true
  for ((i = 0; i < 20; i++)); do
    out="$(systemctl is-active polkit.service 2>/dev/null || true)"
    [[ "$out" == active ]] && return 0
    sleep 0.5
  done
  echo "e2e/windows: polkit.service não ficou active (último: ${out:-vazio})" >&2
  diagnose polkit.service
  return 1
}

# O dono faz o papel de quem configura a própria máquina, como no container
# (ADR 0028, item 4). Os arquivos ficam no disco: a pasta compartilhada é
# memória e some no wsl --shutdown.
prepare_owner() {
  printf 'dono ALL=(ALL:ALL) NOPASSWD: ALL\n' > /etc/sudoers.d/dono
  chmod 0440 /etc/sudoers.d/dono
  install -d -m 0755 /opt/e2e
  install -m 0755 "$share/devstack" "$share/suite.test" "$share/bootstrap.sh" /opt/e2e/
  cp -R "$share/scripts" /opt/e2e/scripts
  cp -R "$share/fixture" /home/dono/fixture
  chown -R dono:dono /home/dono/fixture
}

main() {
  install_packages
  make_user
  wait_systemd
  enable_linger
  wait_user_manager
  if [[ "$mode" == antes ]]; then
    prepare_owner
    return 0
  fi
  mount_disk_full
  write_units
  write_rule
  start_polkit
}

main "$@"
