#!/usr/bin/env bash
# Experimento D04: prepara, como root, as fixtures que o bwrap-probe.sh e o
# container-checks.sh medem. Roda no container, no runner (sudo) e na distro
# descartável do H2 (sudo do operador). Nunca na distro de trabalho: no WSL,
# sem o marcador /etc/d04-descartavel, sai 2 antes de mexer em nada.
#
# Os efeitos não são desfeitos: usuário dstest, servidor python de root vivo,
# units em /etc/systemd/system, regra de polkit, linger e as pastas em /run.
# No container e no runner, somem com eles; no H2, só o wsl --unregister.
#
#   1. cria o usuário de teste dstest (sem sudo), se não existe;
#   2. sobe um servidor de fixture com dois sockets Unix: /run/d04-db/db.sock
#      (o "banco") e /run/php/d04-fpm.sock (o "FPM"); a pasta /run/d04-db é
#      do usuário indicado, para o controle de fora do B3 escrever nela;
#   3. cria as units de sistema d04-allowed e d04-denied (sleep);
#   4. grava a regra de polkit que deixa o usuário indicado subir só a
#      d04-allowed;
#   5. liga o linger do usuário indicado e espera o user@<uid>.service.
#
# Uso: fixtures-root.sh [--usuario <nome>]   (padrão: dstest)
#   o usuário que roda o bwrap-probe.sh: dono de /run/d04-db, sujeito da
#   regra de polkit e dono do linger.
# Não imprime o nome do usuário indicado. Código: 0 tudo pronto; 1 algum
# passo falhou (as medidas que dependem dele dizem "não medido"); 2 uso.
set -uo pipefail
unset CDPATH
export LC_ALL=C.UTF-8

D04_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source-path=SCRIPTDIR source=lib.sh
source "$D04_DIR/lib.sh"

PROBE_USER=dstest
RULE=/etc/polkit-1/rules.d/49-d04-experimento.rules

usage() {
  echo "uso: fixtures-root.sh [--usuario <nome>]" >&2
  exit 2
}

make_user() {
  if id dstest > /dev/null 2>&1; then
    res F1 info "dstest já existe"
    return 0
  fi
  if useradd -m -s /bin/bash dstest; then
    res F1 info "dstest criado (uid $(id -u dstest), sem grupo sudo)"
  else
    res F1 falhou "useradd dstest falhou"
  fi
}

start_sockets() {
  mkdir -p /run/d04-db /run/php
  chmod 0755 /run/d04-db /run/php
  chown "$PROBE_USER" /run/d04-db
  setsid python3 "$D04_DIR/fixture.py" serve-unix /run/d04-db/db.sock \
    /run/php/d04-fpm.sock < /dev/null > /dev/null 2>&1 &
  for _ in $(seq 50); do
    [ -S /run/d04-db/db.sock ] && [ -S /run/php/d04-fpm.sock ] && break
    sleep 0.1
  done
  if [ -S /run/d04-db/db.sock ] && [ -S /run/php/d04-fpm.sock ]; then
    res F2 info "sockets de fixture em /run/d04-db e /run/php (python3)"
  else
    res F2 falhou "o servidor de fixture não criou os sockets"
  fi
}

make_units() {
  local u
  for u in d04-allowed d04-denied; do
    printf '[Unit]\nDescription=D04 fixture %s\n\n[Service]\nExecStart=/bin/sleep 3600\n' \
      "$u" > "/etc/systemd/system/$u.service"
  done
  if systemctl daemon-reload; then
    res F3 info "units d04-allowed e d04-denied criadas"
  else
    res F3 falhou "systemctl daemon-reload falhou (systemd não está de pé?)"
  fi
}

write_rule() {
  if [ ! -d /etc/polkit-1/rules.d ]; then
    res F4 falhou "/etc/polkit-1/rules.d ausente (polkitd não instalado)"
    return 0
  fi
  cat > "$RULE" << EOF
// Experimento D04: o usuário de teste sobe só a d04-allowed.service.
polkit.addRule(function(action, subject) {
  if (action.id == "org.freedesktop.systemd1.manage-units" &&
      action.lookup("unit") == "d04-allowed.service" &&
      subject.user == "$PROBE_USER") {
    return polkit.Result.YES;
  }
});
EOF
  chmod 0644 "$RULE"
  # O polkitd relê rules.d sozinho. O restart também sobe o polkitd que
  # ainda não rodou (ativação por D-Bus), para o estado dele entrar no F4:
  # sem polkitd, o B2 e o C6 dão "Connection timed out" e não dizem a causa.
  local st
  systemctl restart polkit.service > /dev/null 2>&1
  st=$(systemctl is-active polkit.service 2>&1)
  if [ "$st" != active ]; then
    ev "$(systemctl status polkit.service --no-pager -n 8 -o cat 2>&1 | tail -n 6)"
    res F4 falhou "regra gravada, mas polkit.service está $st"
    return 0
  fi
  res F4 info "regra de polkit gravada em rules.d (manage-units, só d04-allowed); polkit.service active"
}

enable_linger() {
  local uid state=""
  uid=$(id -u "$PROBE_USER") || {
    res F5 falhou "usuário indicado não existe"
    return 0
  }
  if ! loginctl enable-linger "$PROBE_USER"; then
    res F5 falhou "loginctl enable-linger falhou"
    return 0
  fi
  for _ in $(seq 60); do
    state=$(systemctl is-active "user@$uid.service" 2> /dev/null)
    [ "$state" = active ] && break
    sleep 0.5
  done
  if [ "$state" = active ]; then
    res F5 info "linger ligado; user@<uid>.service ativo"
  else
    res F5 falhou "user@<uid>.service não ficou ativo: $state"
  fi
}

main() {
  case "${1:-}" in
    "") ;;
    --usuario)
      [ $# -eq 2 ] || usage
      PROBE_USER=$2
      ;;
    *) usage ;;
  esac
  guard_wsl
  mask_stderr
  if [ "$(id -u)" -ne 0 ]; then
    echo "fixtures-root.sh roda como root" >&2
    exit 2
  fi
  step "fixtures (root)"
  make_user
  start_sockets
  make_units
  write_rule
  enable_linger
  finish
}

main "$@"
