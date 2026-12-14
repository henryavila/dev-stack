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

# F01: nenhum termo, caminho ou pasta do repositório chega ao argv dos comandos.
case_argv_sem_termo() {
  local wrap log cmd real
  new_repo
  mkdir -p "$REPO/tatu-secreto-dir"
  printf 'conteudo limpo\n' > "$REPO/tatu-secreto-dir/arquivo-tatu-secreto.txt"
  git -C "$REPO" add .
  wrap="$(mktemp -d)"
  TMPDIRS+=("$wrap")
  log="$wrap/argv.log"
  : > "$log"
  for cmd in grep git cat sed awk; do
    real="$(type -P "$cmd")"
    cat > "$wrap/$cmd" <<EOF
#!/usr/bin/env bash
printf '%s\n' "$cmd \$*" >> "\$ARGV_LOG"
exec "$real" "\$@"
EOF
    chmod +x "$wrap/$cmd"
  done
  run_check env PATH="$wrap:$PATH" ARGV_LOG="$log" FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  no_term "$(<"$log")" tatu-secreto
}

# F02: a saída não carrega nem pedaço de termo (nada de redação por troca).
case_saida_sem_pedaco() {
  new_repo
  printf 'zebra\nzebra-secreta\n' > "$REPO/zebra-secreta.txt"
  git -C "$REPO" add zebra-secreta.txt
  run_check env FORBIDDEN_TERMS=$'zebra\nzebra-secreta\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  no_term "$OUT" zebra && no_term "$OUT" secreta &&
    no_term "$ERR" zebra && no_term "$ERR" secreta
}

# F03: índice corrompido é falha operacional (2), não "repositório limpo".
case_indice_corrompido() {
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  printf 'isto nao e um indice\n' > "$REPO/.git/index"
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 2 ]
}

# F04: symlink é verificado pelo texto do link, sem seguir alvo no disco.
case_symlink() {
  new_repo
  ln -s 'tatu-secreto-alvo' "$REPO/link"
  git -C "$REPO" add link
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1

  new_repo
  ln -s 'alvo-ausente' "$REPO/pendente"
  git -C "$REPO" add pendente
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

# F05: submódulo só tem o caminho verificado.
case_submodulo() {
  new_repo
  git -C "$REPO" update-index --add \
    --cacheinfo 160000,1111111111111111111111111111111111111111,sub
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

# F06: xtrace do chamador não imprime termo.
case_xtrace_sem_termo() {
  new_repo
  printf 'tatu-secreto\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash -x "$CHECK"
  no_term "$ERR" tatu-secreto
}

# F07: locale fixo; termo acentuado casa em caixa diferente mesmo com LC_ALL=C.
case_locale_fixo() {
  new_repo
  printf 'AÇÃO no meio\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env LC_ALL=C FORBIDDEN_TERMS=$'ação\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  no_term "$OUT" ação && no_term "$ERR" ação
}

# F08: BOM e CR na lista de termos, e CR no nome vindo do git, são limpos.
case_bom_cr() {
  new_repo
  printf 'tatu-secreto\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  printf '\xef\xbb\xbftatu-secreto\r\n' > "$REPO/terms.txt"
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/terms.txt" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1

  new_repo
  printf 'tatu-secreto\n' > "$REPO/arquivo"$'\r'".txt"
  git -C "$REPO" add .
  run_check env FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [[ "$OUT" != *$'\r'* ]]
}

# F09: TMPDIR inutilizável é falha operacional (2), nunca 0 nem 1.
case_tmpdir_invalido() {
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env TMPDIR=/nao/existe FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 2 ]
}

# F10: TMPDIR termina vazio nas saídas 0, 1 e 2.
case_tmpdir_limpo() {
  local td
  td="$(mktemp -d)"
  TMPDIRS+=("$td")
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env TMPDIR="$td" FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 0 ] || return 1
  [ -z "$(ls -A "$td")" ] || return 1

  printf 'tatu-secreto\n' > "$REPO/arquivo2.txt"
  git -C "$REPO" add arquivo2.txt
  run_check env TMPDIR="$td" FORBIDDEN_TERMS=$'tatu-secreto\n' bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ -z "$(ls -A "$td")" ] || return 1

  run_check env -u FORBIDDEN_TERMS TMPDIR="$td" \
    DEVSTACK_FORBIDDEN_TERMS="$REPO/ausente.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  [ -z "$(ls -A "$td")" ]
}

case_sem_lista; report "sem lista falha fechado" $?
case_lista_sem_termo; report "lista só com comentários falha fechado" $?
case_termo_em_arquivo; report "termo em arquivo rastreado" $?
case_caixa_diferente; report "caixa diferente da lista" $?
case_nao_rastreado; report "termo só em arquivo não rastreado" $?
case_termo_binario; report "termo em arquivo binário" $?
case_espacos_na_lista; report "espaços nas pontas da lista" $?
case_termo_no_nome; report "termo no nome de arquivo rastreado" $?
case_variavel_vence_arquivo; report "FORBIDDEN_TERMS vence o arquivo" $?
case_repo_limpo; report "repositório limpo" $?
case_argv_sem_termo; report "F01 nada de termo no argv" $?
case_saida_sem_pedaco; report "F02 saída sem pedaço de termo" $?
case_indice_corrompido; report "F03 índice corrompido sai 2" $?
case_symlink; report "F04 symlink pelo texto do link" $?
case_submodulo; report "F05 submódulo só confere caminho" $?
case_xtrace_sem_termo; report "F06 xtrace sem termo" $?
case_locale_fixo; report "F07 locale fixo" $?
case_bom_cr; report "F08 BOM e CR na lista" $?
case_tmpdir_invalido; report "F09 TMPDIR inválido sai 2" $?
case_tmpdir_limpo; report "F10 TMPDIR termina limpo" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
