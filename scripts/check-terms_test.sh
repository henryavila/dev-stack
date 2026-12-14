#!/usr/bin/env bash
# Testes de comportamento de scripts/check-terms.sh.
# Cada caso monta um repositório git temporário e roda o verificador dentro dele.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-terms.sh"

REPO=""
TMPDIRS=()
OUT=""
ERR=""
STATUS=0
FAILED=0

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

run_check() {
  local err_file
  err_file="$(mktemp)"
  TMPDIRS+=("$err_file")
  STATUS=0
  OUT="$( cd "$REPO" && "$@" 2>"$err_file" )" || STATUS=$?
  ERR="$(<"$err_file")"
  rm -f "$err_file"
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

run_case() {
  local rc
  "$2"
  rc=$?
  report "$1" "$rc"
}

case_sem_lista() {
  new_repo
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/ausente.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ]
}

case_lista_sem_termo() {
  new_repo
  printf '# só comentário\n\n   \n# outro\n' > "$REPO/terms.txt"
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/terms.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ]
}

case_termo_em_arquivo() {
  new_repo
  printf 'primeira\ntermo tatu-secreto aqui\nterceira\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ "$OUT" = "arquivo.txt:2: termo proibido" ] || return 1
  no_term "$OUT" tatu-secreto && no_term "$ERR" tatu-secreto
}

case_caixa_diferente() {
  new_repo
  printf 'TATU-SeCrEtO no meio\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ "$OUT" = "arquivo.txt:1: termo proibido" ] || return 1
  no_term "$OUT" tatu-secreto && no_term "$ERR" tatu-secreto
}

case_nao_rastreado() {
  new_repo
  printf 'limpo\n' > "$REPO/rastreado.txt"
  git -C "$REPO" add rastreado.txt
  printf 'tatu-secreto\n' > "$REPO/solto.txt"
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

case_termo_binario() {
  new_repo
  printf 'a\0b\ntatu-secreto\0x\n' > "$REPO/bin.dat"
  git -C "$REPO" add bin.dat
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ "$OUT" = "bin.dat:2: termo proibido" ] || return 1
  no_term "$OUT" tatu-secreto && no_term "$ERR" tatu-secreto
}

case_espacos_na_lista() {
  new_repo
  printf 'tatu-secreto\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS=$'   tatu-secreto   \n' bash "$CHECK"
  [ "$STATUS" -eq 1 ]
}

case_termo_no_nome() {
  new_repo
  printf 'conteudo limpo\n' > "$REPO/tatu-secreto.txt"
  git -C "$REPO" add tatu-secreto.txt
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [[ "$OUT" == *"caminho contém termo proibido"* ]] || return 1
  no_term "$OUT" tatu-secreto && no_term "$ERR" tatu-secreto
}

case_variavel_vence_arquivo() {
  new_repo
  printf 'tatu-secreto\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  printf 'tatu-secreto\n' > "$REPO/terms.txt"
  run_check env FORBIDDEN_TERMS=$'lobo-ausente\n' DEVSTACK_FORBIDDEN_TERMS="$REPO/terms.txt" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

case_repo_limpo() {
  new_repo
  printf 'nada aqui\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

run_case "sem lista falha fechado" case_sem_lista
run_case "lista só com comentários falha fechado" case_lista_sem_termo
run_case "termo em arquivo rastreado" case_termo_em_arquivo
run_case "caixa diferente da lista" case_caixa_diferente
run_case "termo só em arquivo não rastreado" case_nao_rastreado
run_case "termo em arquivo binário" case_termo_binario
run_case "espaços nas pontas da lista" case_espacos_na_lista
run_case "termo no nome de arquivo rastreado" case_termo_no_nome
run_case "FORBIDDEN_TERMS vence o arquivo" case_variavel_vence_arquivo
run_case "repositório limpo" case_repo_limpo

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
