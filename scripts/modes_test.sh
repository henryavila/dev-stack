#!/usr/bin/env bash
# Modo dos scripts no índice do git. Um scripts/*.sh com shebang e cada
# scripts/hooks/* roda direto (bash scripts/x.sh ou ./scripts/x.sh, e o git
# chama o hook): 100755. A biblioteca que os testes carregam por `source`
# (scripts/*_testlib.sh) e um .sh sem shebang não rodam sozinhos: 100644.
# As subpastas de scripts/ (governance/, nongoals/, agent-distro/) ficam fora.
# Confere o repositório real e, para provar que a conferência acusa, um
# repositório temporário com modos errados.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd -P)"
TMPDIRS=()
OUT=""
STATUS=0
FAILED=0

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

# Modo que o arquivo <caminho> de <repositório> deve ter no índice, ou vazio
# quando ele está fora da regra.
want_mode() { # <repositório> <caminho>
  local first=""
  case "$2" in
    scripts/hooks/*/*) return 0 ;;
    scripts/hooks/*) echo 100755; return 0 ;;
    scripts/*/*) return 0 ;;
    scripts/*_testlib.sh) echo 100644; return 0 ;;
    scripts/*.sh) ;;
    *) return 0 ;;
  esac
  IFS= read -r first < "$1/$2" || true
  if [[ "$first" == '#!'* ]]; then
    echo 100755
  else
    echo 100644
  fi
}

# Escreve `caminho: modo <atual>, esperado <modo>` por arquivo de
# <repositório> com modo errado; sai 1 se achou, 2 se o git falhou.
check_modes() { # <repositório>
  local list rec mode path want n=0
  local -a records=()
  # Roda dentro de $(...): o temporário é apagado aqui, não pelo trap.
  list="$(mktemp)" || return 2
  if ! git -C "$1" ls-files -s -z -- scripts > "$list"; then
    rm -f -- "$list"
    return 2
  fi
  mapfile -d '' -t records < "$list"
  rm -f -- "$list"
  for rec in "${records[@]}"; do
    mode="${rec%% *}"
    path="${rec#*$'\t'}"
    want="$(want_mode "$1" "$path")"
    [[ -z "$want" || "$mode" == "$want" ]] && continue
    printf '%s: modo %s, esperado %s\n' "$path" "$mode" "$want"
    n=$((n + 1))
  done
  [[ "$n" -eq 0 ]]
}

run_modes() { # <repositório>
  STATUS=0
  OUT="$(check_modes "$1")" || STATUS=$?
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

case_repositorio() {
  run_modes "$ROOT"
  [[ "$STATUS" -eq 0 ]] || { printf '%s\n' "$OUT"; return 1; }
}

# Script com shebang em 100644, biblioteca em 100755 e hook em 100644 são
# achados; script certo, .sh sem shebang em 100644 e subpasta, não.
case_modos_errados() {
  local r f
  r="$(mktemp -d)"
  TMPDIRS+=("$r")
  git -C "$r" init -q
  mkdir -p "$r/scripts/hooks" "$r/scripts/sub"
  for f in a.sh b_testlib.sh c.sh hooks/pre-x sub/d.sh; do
    printf '#!/usr/bin/env bash\nexit 0\n' > "$r/scripts/$f"
  done
  printf 'X=1\n' > "$r/scripts/e.sh"
  git -C "$r" add -A
  git -C "$r" update-index --chmod=+x scripts/b_testlib.sh scripts/c.sh
  git -C "$r" update-index --chmod=-x scripts/a.sh scripts/hooks/pre-x scripts/sub/d.sh scripts/e.sh
  run_modes "$r"
  [[ "$STATUS" -eq 1 ]] || return 1
  [[ "$OUT" == "scripts/a.sh: modo 100644, esperado 100755"$'\n'"scripts/b_testlib.sh: modo 100755, esperado 100644"$'\n'"scripts/hooks/pre-x: modo 100644, esperado 100755" ]] ||
    { printf '  obtido: %q\n' "$OUT"; return 1; }
}

case_repositorio; report "modos dos scripts do repositório" $?
case_modos_errados; report "modo errado de script, biblioteca e hook é achado" $?

if [[ "$FAILED" -ne 0 ]]; then
  exit 1
fi
exit 0
