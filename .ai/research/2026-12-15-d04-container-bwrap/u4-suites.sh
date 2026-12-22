#!/usr/bin/env bash
# Experimento D04, U4: roda as suítes do repositório que pedem unshare -r
# (scripts/agent-distro_*_test.sh) e registra o código de cada uma. O
# workflow roda antes e depois do scripts/ci-userns.sh (D05-82).
# Roda da raiz do clone. A saída das suítes passa pela máscara do lib.sh.
#
# Uso: u4-suites.sh. Código: 0 todas passaram; 1 alguma falhou.
set -uo pipefail
unset CDPATH
export LC_ALL=C.UTF-8

D04_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source-path=SCRIPTDIR source=lib.sh
source "$D04_DIR/lib.sh"

main() {
  local t log
  guard_wsl
  mask_stderr
  log=$(mktemp)
  step "U4: suítes que pedem unshare -r"
  for t in scripts/agent-distro_*_test.sh; do
    [ -f "$t" ] || continue
    bash "$t" > "$log" 2>&1
    RC=$?
    ev "$(tail -n 4 "$log")"
    if [ "$RC" -eq 0 ]; then
      res U4 passou "$t saiu 0"
    else
      res U4 falhou "$t saiu $RC"
    fi
  done
  rm -f "$log"
  finish
}

main "$@"
