#!/usr/bin/env bash
# Apoio comum às suítes de scripts/check-terms.sh (carregado por source).
# Cada caso monta um repositório git temporário e roda o verificador dentro dele.
# shellcheck disable=SC2034 # as variáveis são lidas pelas suítes que carregam este arquivo

CHECK="$SCRIPT_DIR/check-terms.sh"

# Termos de teste montados em tempo de execução: nenhum aparece literal e
# contíguo em arquivo versionado (F11).
T_A="tatu-se""creto"
T_B="ze""bra"
T_C="$T_B-se""creta"
T_D="lobo-ausen""te"
T_E="tatu-aç""ão"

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

# $1: nome da pasta do repositório (usado para pôr termo no caminho); vazio
# deixa o repositório na raiz do temporário.
new_repo_named() {
  local base
  base="$(mktemp -d)"
  TMPDIRS+=("$base")
  REPO="$base${1:+/$1}"
  mkdir -p "$REPO"
  git -C "$REPO" init -q
}

new_repo() {
  new_repo_named ""
}

run_check_in() {
  local dir="$1" err_file
  shift
  err_file="$(mktemp)"
  TMPDIRS+=("$err_file")
  STATUS=0
  OUT="$( cd "$dir" && "$@" 2>"$err_file" )" || STATUS=$?
  ERR="$(<"$err_file")"
  rm -f "$err_file"
}

run_check() {
  run_check_in "$REPO" "$@"
}

# Roda o verificador com stdout, stderr ou ambos apontando para /dev/full.
run_check_full() {
  local mode="$1"
  shift
  STATUS=0
  case "$mode" in
    out) ( cd "$REPO" && "$@" >/dev/full 2>/dev/null ) || STATUS=$? ;;
    err) ( cd "$REPO" && "$@" >/dev/null 2>/dev/full ) || STATUS=$? ;;
    both) ( cd "$REPO" && "$@" >/dev/full 2>&1 ) || STATUS=$? ;;
  esac
}

# Verdadeiro quando o texto não contém o termo em nenhuma caixa.
no_term() {
  [[ "${1,,}" != *"${2,,}"* ]]
}

report() {
  if [ "$2" -eq 0 ]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

# Termina a suíte: 1 se algum caso falhou.
finish() {
  if [ "$FAILED" -ne 0 ]; then
    exit 1
  fi
  exit 0
}
