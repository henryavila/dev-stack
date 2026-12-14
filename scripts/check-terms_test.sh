#!/usr/bin/env bash
# Testes de comportamento de scripts/check-terms.sh.
# Cada caso monta um repositório git temporário e roda o verificador dentro dele.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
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

# $1 opcional: nome da pasta do repositório (usado para pôr termo no caminho).
new_repo() {
  local base
  base="$(mktemp -d)"
  TMPDIRS+=("$base")
  REPO="$base${1:+/$1}"
  mkdir -p "$REPO"
  git -C "$REPO" init -q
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

case_sem_lista() {
  new_repo
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/ausente.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  [[ "$ERR" == *"arquivo $REPO/ausente.txt"* ]] && [[ "$ERR" == *ilegível* ]]
}

case_lista_sem_termo() {
  new_repo
  printf '# só comentário\n\n   \n# outro\n' > "$REPO/terms.txt"
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/terms.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  [[ "$ERR" == *"arquivo $REPO/terms.txt"* ]] || return 1
  [[ "$ERR" == *"nenhum termo válido"* ]] || return 1
  run_check env FORBIDDEN_TERMS=$'\n  \n# x\n' bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  [[ "$ERR" == *"variável FORBIDDEN_TERMS"* ]] && [[ "$ERR" == *"nenhum termo válido"* ]]
}

case_termo_em_arquivo() {
  new_repo
  printf 'primeira\ntermo %s aqui\nterceira\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ "$OUT" = "arquivo.txt:2: termo proibido" ] || return 1
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

case_caixa_diferente() {
  new_repo
  printf '%s no meio\n' "${T_A^^}" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ "$OUT" = "arquivo.txt:1: termo proibido" ] || return 1
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

case_nao_rastreado() {
  new_repo
  printf 'limpo\n' > "$REPO/rastreado.txt"
  git -C "$REPO" add rastreado.txt
  printf '%s\n' "$T_A" > "$REPO/solto.txt"
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

case_termo_binario() {
  new_repo
  printf 'a\0b\n%s\0x\n' "$T_A" > "$REPO/bin.dat"
  git -C "$REPO" add bin.dat
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ "$OUT" = "bin.dat:2: termo proibido" ] || return 1
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

case_espacos_na_lista() {
  new_repo
  printf '%s\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="   $T_A   " bash "$CHECK"
  [ "$STATUS" -eq 1 ]
}

case_termo_no_nome() {
  new_repo
  printf 'conteudo limpo\n' > "$REPO/$T_A.txt"
  git -C "$REPO" add "$T_A.txt"
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [[ "$OUT" == *"caminho contém termo proibido"* ]] || return 1
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

case_variavel_vence_arquivo() {
  new_repo
  printf '%s\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  printf '%s\n' "$T_A" > "$REPO/terms.txt"
  run_check env FORBIDDEN_TERMS="$T_D" DEVSTACK_FORBIDDEN_TERMS="$REPO/terms.txt" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

case_repo_limpo() {
  new_repo
  printf 'nada aqui\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

# F01: nenhum termo, caminho ou pasta do repositório chega ao argv dos comandos.
case_argv_sem_termo() {
  local wrap log cmd real
  new_repo "$T_A-repo"
  mkdir -p "$REPO/$T_A-dir"
  printf 'conteudo limpo\n' > "$REPO/$T_A-dir/arquivo-$T_A.txt"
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
  run_check env PATH="$wrap:$PATH" ARGV_LOG="$log" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  no_term "$(<"$log")" "$T_A" && no_term "$ERR" "$T_A"
}

# F02: a saída não carrega nem pedaço de termo (nada de redação por troca).
case_saida_sem_pedaco() {
  new_repo
  printf '%s\n%s\n' "$T_B" "$T_C" > "$REPO/$T_C.txt"
  git -C "$REPO" add "$T_C.txt"
  run_check env FORBIDDEN_TERMS="$T_B"$'\n'"$T_C" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  no_term "$OUT" "$T_B" && no_term "$OUT" sec"reta" &&
    no_term "$ERR" "$T_B" && no_term "$ERR" sec"reta"
}

# F03: índice corrompido é falha operacional (2), não "repositório limpo".
case_indice_corrompido() {
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  printf 'isto nao e um indice\n' > "$REPO/.git/index"
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ]
}

# F04: symlink é verificado pelo texto do link, sem seguir alvo no disco.
case_symlink() {
  new_repo
  ln -s "$T_A-alvo" "$REPO/link"
  git -C "$REPO" add link
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1

  new_repo
  ln -s 'alvo-ausente' "$REPO/pendente"
  git -C "$REPO" add pendente
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

# F05: submódulo só tem o caminho verificado.
case_submodulo() {
  new_repo
  git -C "$REPO" update-index --add \
    --cacheinfo 160000,1111111111111111111111111111111111111111,sub
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

# F06: xtrace do chamador não imprime termo.
case_xtrace_sem_termo() {
  new_repo
  printf '%s\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="$T_A" bash -x "$CHECK"
  no_term "$ERR" "$T_A"
}

# F07: locale fixo; termo acentuado casa em caixa diferente mesmo com LC_ALL=C.
case_locale_fixo() {
  new_repo
  printf 'TATU-AÇ%s no meio\n' 'ÃO' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env LC_ALL=C FORBIDDEN_TERMS="$T_E" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  no_term "$OUT" "$T_E" && no_term "$ERR" "$T_E"
}

# F08: BOM e CR na lista de termos, e CR no nome vindo do git, são limpos.
case_bom_cr() {
  new_repo
  printf '%s\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  printf '\xef\xbb\xbf   %s   \r\n' "$T_A" > "$REPO/terms.txt"
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/terms.txt" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1

  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  printf '%s\n' "$T_A" > "$REPO/arquivo"$'\r'".txt"
  git -C "$REPO" add .
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  # F17: o CR do nome não é removido; a impressão mostra controle como ?.
  [ "$OUT" = "arquivo?.txt:1: termo proibido" ]
}

# F09: TMPDIR inutilizável é falha operacional (2), nunca 0 nem 1.
case_tmpdir_invalido() {
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env TMPDIR=/nao/existe FORBIDDEN_TERMS="$T_A" bash "$CHECK"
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
  run_check env TMPDIR="$td" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ] || return 1
  [ -z "$(ls -A "$td")" ] || return 1

  printf '%s\n' "$T_A" > "$REPO/arquivo2.txt"
  git -C "$REPO" add arquivo2.txt
  run_check env TMPDIR="$td" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ -z "$(ls -A "$td")" ] || return 1

  run_check env -u FORBIDDEN_TERMS TMPDIR="$td" \
    DEVSTACK_FORBIDDEN_TERMS="$REPO/ausente.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  [ -z "$(ls -A "$td")" ]
}

# F11: nenhum termo da suíte aparece literal em arquivo versionado.
case_termos_fora_do_repo() {
  local t
  for t in "$T_A" "$T_B" "$T_C" "$T_D" "$T_E"; do
    run_check_in "$SCRIPT_DIR/.." env FORBIDDEN_TERMS="$t" bash "$CHECK"
    [ "$STATUS" -eq 0 ] || return 1
  done
}

# F15: falha de escrita sai 2; 1 só quando encontrou ocorrência.
# Decisão deste executor: num repositório limpo só há escrita em stderr, então
# >/dev/full sozinho não falha; o caso usa 2>&1 e um hit para o stdout.
case_falha_de_escrita() {
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check_full both env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  run_check_full err env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  printf '%s\n' "$T_A" > "$REPO/arquivo2.txt"
  git -C "$REPO" add arquivo2.txt
  run_check_full out env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ]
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
# F12: stderr de git e mktemp não vaza termo do caminho nem do TMPDIR.
case_stderr_sem_termo() {
  local td sha obj
  new_repo "$T_A-repo"
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  td="$(mktemp -d)"
  TMPDIRS+=("$td")
  run_check env TMPDIR="$(dirname "$REPO")/$T_A-inexistente" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  no_term "$ERR" "$T_A" || return 1
  sha="$(git -C "$REPO" rev-parse :arquivo.txt)"
  obj="$REPO/.git/objects/${sha:0:2}/${sha:2}"
  chmod u+w "$obj"
  : > "$obj"
  run_check env TMPDIR="$td" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  no_term "$ERR" "$T_A"
}

case_tmpdir_invalido; report "F09 TMPDIR inválido sai 2" $?
case_tmpdir_limpo; report "F10 TMPDIR termina limpo" $?
case_termos_fora_do_repo; report "F11 termos da suíte fora do repositório" $?
case_stderr_sem_termo; report "F12 stderr sem termo" $?
case_falha_de_escrita; report "F15 falha de escrita sai 2" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
