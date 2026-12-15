#!/usr/bin/env bash
# Apoio comum às suítes de scripts/check-terms.sh (carregado por source).
# Cada caso monta um repositório git temporário e roda o verificador dentro dele.
# shellcheck disable=SC2034 # as variáveis são lidas pelas suítes que carregam este arquivo

CHECK="$SCRIPT_DIR/check-terms.sh"

# Nenhum git da suíte roda hook de quem a executa (core.hooksPath global ou
# do sistema, hooks do repositório): a configuração por ambiente acrescenta
# core.hooksPath=/dev/null sem apagar a que o chamador já passou assim.
git_cfg_n="${GIT_CONFIG_COUNT:-0}"
export "GIT_CONFIG_KEY_$git_cfg_n=core.hooksPath" "GIT_CONFIG_VALUE_$git_cfg_n=/dev/null"
export GIT_CONFIG_COUNT=$((git_cfg_n + 1))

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

# Roda o verificador com stdout ($1 = out) ou stderr ($1 = err) num fifo cujo
# leitor já fechou. O fd 3 abre o fifo para leitura e escrita, o que deixa o
# fd 4 abrir sem bloquear; fechado o 3, não sobra leitor e a escrita no 4
# recebe SIGPIPE. O env devolve o SIGPIPE ao padrão, caso o chamador o ignore.
run_check_closed_pipe() {
  local mode="$1" d
  shift
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  mkfifo "$d/fifo"
  STATUS=0
  (
    exec 3<>"$d/fifo"
    exec 4>"$d/fifo"
    exec 3<&-
    cd "$REPO" || exit 99
    case "$mode" in
      out) env --default-signal=PIPE "$@" >&4 2>/dev/null ;;
      err) env --default-signal=PIPE "$@" >/dev/null 2>&4 ;;
    esac
  ) || STATUS=$?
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
