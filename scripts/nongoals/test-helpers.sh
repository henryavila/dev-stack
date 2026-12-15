# Funções comuns de scripts/check-nongoals_test.sh,
# scripts/check-nongoals_evasion_test.sh,
# scripts/check-nongoals_literal_test.sh e
# scripts/check-nongoals_structure_test.sh. Só os testes carregam este
# arquivo (por source); não é hook nem código de produção.
# Quem carrega define SCRIPT_DIR antes.
# shellcheck shell=bash

CHECK="$SCRIPT_DIR/check-nongoals.sh"
TOOLS="$SCRIPT_DIR/../.tools"

REPO=""
TMPDIRS=()
OUT=""
ERR=""
STATUS=0
FAILED=0

# shellcheck disable=SC2329
cleanup() {
  local d
  if [ ${#TMPDIRS[@]} -gt 0 ]; then
    for d in "${TMPDIRS[@]}"; do
      rm -rf "$d"
    done
  fi
}
trap cleanup EXIT

new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
}

# Repositório com módulo Go na raiz e o Go fixado em .tools (não rastreado).
new_module() {
  new_repo
  ln -s "$TOOLS" "$REPO/.tools"
  printf 'module example.test/x\n\ngo 1.27\n' | put go.mod
}

# Grava o stdin em $1 (relativo ao repositório) e o põe no índice.
put() {
  mkdir -p "$(dirname "$REPO/$1")"
  cat > "$REPO/$1"
  git -C "$REPO" add -- "$1"
}

run_check_in() {
  local err_file
  err_file="$(mktemp)"
  TMPDIRS+=("$err_file")
  STATUS=0
  OUT="$(cd "$1" && bash "$CHECK" 2>"$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
}

run_check() {
  run_check_in "$REPO"
}

goal() {
  case "$1" in
    NG-container) printf 'containers' ;;
    NG-fleet) printf 'frota e comandos em várias máquinas' ;;
    NG-sync) printf 'sincronização entre máquinas fora do cofre' ;;
    NG-gui) printf 'GUI' ;;
    NG-autoupdate) printf 'auto-update no login' ;;
    NG-framework) printf 'lógica de framework no núcleo' ;;
  esac
}

# Linha de achado: <onde> <regra> <tipo> <valor> [<string>]; tipo: import,
# require, replace, tool, fora (import fora do build), pkg-config,
# pkgfora (pkg-config fora do build), literal (com a
# string inteira quando ela não é só o nome), word ou path (framework no
# caminho). <onde> é
# "caminho:linha" ou só "caminho".
hit() {
  local what
  case "$3" in
    literal)
      what="literal \"$4\""
      [ -z "${5:-}" ] || what+=" em \"$5\""
      ;;
    word) what="nome de framework \"$4\"" ;;
    path) what="nome de framework \"$4\" no caminho" ;;
    fora) what="import \"$4\" fora do build" ;;
    pkgfora) what="pkg-config \"$4\" fora do build" ;;
    *) what="$3 \"$4\"" ;;
  esac
  printf '%s: [%s] %s: não-objetivo "%s" (docs/SPEC.md)' "$1" "$2" "$what" "$(goal "$2")"
}

# Confere saída 1 e stdout exato: as linhas dadas e o total.
expect_hits() {
  local want="" l n=$#
  for l in "$@"; do
    want+="$l"$'\n'
  done
  want+="total: $n achado(s)"
  [ "$STATUS" -eq 1 ] && [ "$OUT" = "$want" ]
}

expect_clean() {
  [ "$STATUS" -eq 0 ] && [ "$OUT" = 'total: 0 achado(s)' ]
}

report() {
  if [ "$2" -eq 0 ]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    printf '  status=%s\n  out: %s\n  err: %s\n' "$STATUS" "$OUT" "$ERR"
    FAILED=$((FAILED + 1))
  fi
}
