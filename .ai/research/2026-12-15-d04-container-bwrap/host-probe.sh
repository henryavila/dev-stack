#!/usr/bin/env bash
# Experimento D04: ambiente do host para namespace de usuário e AppArmor.
# U1–U3 no runner (H1, H1b), W1 na distro descartável (H2) e a leitura do H3.
#
#   U1  kernel e sysctls de namespace, AppArmor e TIOCSTI
#   U2  aa-enabled e o resumo do aa-status (perfis de bwrap e userns)
#   U3  unshare -r, unshare -rmn, --map-user/--map-group, binfmt_misc por
#       namespace e bwrap --ro-bind / / true
#
# Uso: host-probe.sh [--sudo]
#   --sudo  lê o aa-status com "sudo -n" (runner; distro descartável depois
#           de "sudo -v"). Sem a flag, nada chama sudo (H3). No WSL, com
#           --sudo e sem o marcador /etc/d04-descartavel, sai 2.
# Só lê: não grava sysctl nem instala nada. Código: 0; 2 com uso errado.
set -uo pipefail
unset CDPATH
export LC_ALL=C.UTF-8

D04_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source-path=SCRIPTDIR source=lib.sh
source "$D04_DIR/lib.sh"

USE_SUDO=0
KEYS=(kernel.apparmor_restrict_unprivileged_userns
  kernel.apparmor_restrict_unprivileged_unconfined
  kernel.apparmor_restrict_unprivileged_io_uring
  user.max_user_namespaces kernel.unprivileged_userns_clone
  dev.tty.legacy_tiocsti)

u1() {
  local k v summary os
  step "U1: kernel e sysctls"
  os=$(grep -m1 '^PRETTY_NAME=' /etc/os-release 2> /dev/null) || os="os-release ilegível"
  summary="kernel $(uname -r); $os"
  for k in "${KEYS[@]}"; do
    v=$(sysctl -n "$k" 2> /dev/null) || v=ausente
    say "$k = $v"
    summary+="; $k=$v"
  done
  v=$(cat /sys/module/apparmor/parameters/enabled 2> /dev/null) || v=ausente
  say "apparmor enabled = $v"
  res U1 info "$summary; apparmor=$v"
}

# Linhas de contagem do aa-status.
aa_counts() { # <saída do aa-status>
  local line
  while IFS= read -r line; do
    case "$line" in
      *"profiles are"* | *"processes are"* | *"processes have"*) say "| $line" ;;
    esac
  done <<< "$1"
}

# Se os perfis que importam ao D04 estão carregados.
aa_names() { # <saída do aa-status>
  local names="" p
  for p in bwrap-userns-restrict unprivileged_userns unpriv_bwrap docker-default; do
    if [[ "$1" == *"$p"* ]]; then names+=" $p=carregado"; else names+=" $p=ausente"; fi
  done
  printf '%s' "$names"
}

u2() {
  local en names
  step "U2: AppArmor"
  en=$(aa-enabled 2>&1) || true
  say "aa-enabled: $en"
  if [ "$USE_SUDO" -ne 1 ]; then
    res U2 info "aa-enabled: $en; aa-status não lido (sem --sudo)"
    return 0
  fi
  cap sudo -n aa-status
  if [ "$RC" -ne 0 ]; then
    res U2 info "aa-enabled: $en; aa-status saiu $RC: ${OUT:0:80}"
    return 0
  fi
  aa_counts "$OUT"
  names=$(aa_names "$OUT")
  res U2 info "aa-enabled: $en;$names"
}

u3_case() { # <id> <descrição> <comando...>
  local id=$1 desc=$2
  shift 2
  show "$@"
  if [ "$RC" -eq 0 ]; then
    res "$id" passou "$desc saiu 0"
  else
    res "$id" falhou "$desc saiu $RC: ${OUT:0:100}"
  fi
}

u3() {
  step "U3: namespace de usuário sem privilégio"
  u3_case U3.1 "unshare -r true" unshare -r true
  u3_case U3.2 "unshare -rmn true" unshare -rmn true
  u3_case U3.3 "unshare --map-user=4242 --map-group=0 true" \
    unshare --map-user=4242 --map-group=0 true
  u3_case U3.4 "binfmt_misc por namespace" \
    unshare -rmn sh -c 'mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc'
  if command -v bwrap > /dev/null 2>&1; then
    u3_case U3.5 "bwrap --ro-bind / / true ($(bwrap --version 2>&1))" \
      bwrap --ro-bind / / true
  else
    res U3.5 nao-medido "bwrap ausente"
  fi
}

main() {
  case "${1:-}" in
    "") ;;
    --sudo)
      USE_SUDO=1
      guard_wsl
      ;;
    *)
      echo "uso: host-probe.sh [--sudo]" >&2
      exit 2
      ;;
  esac
  mask_stderr
  u1
  u2
  u3
  printf '\n'
  # As medidas daqui são informativas: o código é 0 mesmo com U3 falhando.
  return 0
}

main "$@"
