#!/usr/bin/env bash
# Verifica termos proibidos. Nunca imprime um termo: só caminho, linha e total.
# Sem argumento, confere cada arquivo do índice do git. Com --objects, confere
# os registros do stdin pela biblioteca terms/objects.sh (ADR 0016).
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
set +xv
export LC_ALL=C.UTF-8
# Um objeto de refs/replace/ (git replace, --graft) não troca o que é lido.
export GIT_NO_REPLACE_OBJECTS=1

TERMS_TMP="" LIST_TMP="" BLOB_TMP="" OBJ_TMP="" HDR_TMP="" IN_TMP=""
COUNT=0 # ocorrências achadas; report_hits, check_entry e check_ref somam aqui
PREFIX=""                # objeto da linha de saída no modo --objects
LIST_NAME="git ls-files" # origem da lista de entradas, nas mensagens
# Caches: resultado por blob e por caminho, cada um lido uma vez, mesmo em
# vários commits.
declare -A blob_hits=() path_hit=()
# shellcheck disable=SC2329
cleanup() {
  local f
  for f in "$TERMS_TMP" "$LIST_TMP" "$BLOB_TMP" "$OBJ_TMP" "$HDR_TMP" "$IN_TMP"; do
    if [ -n "$f" ]; then
      rm -f "$f"
    fi
  done
  return 0
}
trap cleanup EXIT

# F15: qualquer falha que não seja "ocorrência encontrada" termina em 2; o
# código 1 só sai pelo caminho que encontrou ocorrência.
# shellcheck disable=SC2329
on_err() {
  local s=$?
  trap - ERR
  printf 'erro: falha inesperada (código %d); nada foi verificado\n' "$s" >&2 || :
  exit 2
}
trap on_err ERR
# F19: com SIGPIPE ignorado, escrever num pipe sem leitor falha com EPIPE e
# cai no trap ERR (2), em vez de matar o script com 141.
trap '' PIPE

fail_closed() {
  printf 'erro: %s; nada foi verificado\n' "$1" >&2
  exit 2
}

# O modo --objects (terms/objects.sh) muda o objeto das linhas de saída e a
# origem da lista de entradas por estas funções.
set_prefix() { PREFIX="$1"; }
set_list_name() { LIST_NAME="$1"; }

# Cria um temporário seguro em TMPDIR e devolve o caminho em stdout.
make_tmp() {
  umask 077
  # F12: o stderr do mktemp não passa cru (pode conter o termo no TMPDIR).
  mktemp "${TMPDIR:-/tmp}/check-terms.XXXXXX" 2>/dev/null || return $?
}

# $1 é o nome da variável global que recebe o caminho do temporário.
new_tmp() {
  local p status=0
  p="$(make_tmp)" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "mktemp falhou (código $status); não foi possível criar arquivo temporário"
  fi
  printf -v "$1" '%s' "$p"
}

# Lê termos do stdin, tira BOM, CR e espaços das pontas, ignora vazios e
# comentários, e grava um por linha no arquivo $1.
load_terms() {
  local dest="$1" line
  while IFS= read -r line || [ -n "$line" ]; do
    # F13: o BOM sai antes do corte dos espaços das pontas.
    line="${line#$'\xef\xbb\xbf'}"
    line="${line//$'\r'/}"
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    case "$line" in
      '' | '#'*) continue ;;
    esac
    printf '%s\n' "$line" >> "$dest"
  done
}

# Carrega a lista de termos em $TERMS_TMP. A mensagem de falha diz a fonte
# (F14), nunca o valor da variável, que pode conter o termo (F21).
load_term_list() {
  local terms_file source_label
  if [ -n "${FORBIDDEN_TERMS:-}" ]; then
    source_label="variável FORBIDDEN_TERMS"
    load_terms "$TERMS_TMP" <<< "$FORBIDDEN_TERMS"
  else
    if [ -n "${DEVSTACK_FORBIDDEN_TERMS:-}" ]; then
      terms_file="$DEVSTACK_FORBIDDEN_TERMS"
      source_label="arquivo de DEVSTACK_FORBIDDEN_TERMS"
    else
      terms_file="${HOME:-}/.config/devstack-dev/forbidden-terms.txt"
      source_label="arquivo padrão ~/.config/devstack-dev/forbidden-terms.txt"
    fi
    if [ ! -e "$terms_file" ]; then
      fail_closed "$source_label: lista de termos proibidos ausente"
    fi
    if [ ! -f "$terms_file" ] || [ ! -r "$terms_file" ]; then
      fail_closed "$source_label: lista de termos proibidos ilegível"
    fi
    load_terms "$TERMS_TMP" < "$terms_file"
  fi

  if [ ! -s "$TERMS_TMP" ]; then
    fail_closed "$source_label: nenhum termo válido na lista de termos proibidos"
  fi
}

# Entra na raiz do repositório e grava em $LIST_TMP a lista do índice do git.
list_tracked() {
  local root status
  if ! git rev-parse --is-inside-work-tree > /dev/null 2>&1; then
    fail_closed "não é um repositório git; não há arquivos rastreados para verificar"
  fi
  status=0
  root="$(git rev-parse --show-toplevel 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git rev-parse falhou (código $status); não foi possível localizar a raiz do repositório"
  fi
  # Sem -C: a pasta do repositório nunca entra no argv de um comando.
  cd "$root" || fail_closed "não foi possível entrar na raiz do repositório"

  # A lista vem do índice do git e é gravada antes de ser usada: falha do git
  # nunca pode virar "nenhum arquivo rastreado" (falha fechada).
  status=0
  git ls-files -s -z > "$LIST_TMP" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git ls-files falhou (código $status); a lista de arquivos rastreados não é confiável"
  fi
}

# Procura os termos no arquivo $2 (padrão: $BLOB_TMP) e devolve em $HITS uma
# linha por ocorrência (<linha>:<texto>). $1 é a posição, usada na mensagem
# de falha.
grep_file() {
  local status=0
  HITS="$(grep -a -F -i -n -o -f "$TERMS_TMP" < "${2:-$BLOB_TMP}")" || status=$?
  case "$status" in
    0 | 1) ;;
    *) fail_closed "não foi possível verificar o conteúdo da entrada $1" ;;
  esac
  [ "$status" -eq 0 ] || HITS=""
}

# Imprime cada ocorrência de $HITS com o rótulo $1.
report_hits() {
  local line_match
  [ -n "$HITS" ] || return 0
  while IFS= read -r line_match; do
    printf '%s%s:%s: termo proibido\n' "$PREFIX" "$1" "${line_match%%:*}"
    COUNT=$((COUNT + 1))
  done <<< "$HITS"
}

# Verifica o conteúdo do blob $1 e imprime cada ocorrência com o rótulo $2.
# $3 é a posição na lista, usada nas mensagens de falha. O resultado fica
# guardado por blob: o mesmo blob em vários commits é lido uma vez.
check_blob() {
  local sha="$1" label="$2" entry="$3" HITS status=0
  if [ -n "${blob_hits[$sha]+x}" ]; then
    HITS="${blob_hits[$sha]}"
  else
    git cat-file blob "$sha" > "$BLOB_TMP" 2>/dev/null || status=$?
    if [ "$status" -ne 0 ]; then
      fail_closed "git cat-file falhou (código $status) na entrada $entry"
    fi
    grep_file "$entry"
    blob_hits[$sha]="$HITS"
  fi
  report_hits "$label"
}

# Verifica o caminho e o conteúdo do registro $1 de git ls-files -s, que está
# na posição $2 da lista.
check_entry() {
  local rec="$1" entry="$2" mode sha rest path label status=0

  mode="${rec%% *}"
  rest="${rec#* }"
  sha="${rest%% *}"
  rest="${rest#* }"
  path="${rest#*$'\t'}"

  # O caminho vai ao grep por stdin, nunca como argumento.
  if [ -n "${path_hit[$path]+x}" ]; then
    status="${path_hit[$path]}"
  else
    grep -F -i -q -f "$TERMS_TMP" <<< "$path" || status=$?
    case "$status" in
      0 | 1) ;;
      *) fail_closed "não foi possível verificar o caminho da entrada $entry" ;;
    esac
    path_hit[$path]="$status"
  fi

  # F17: controle no caminho aparece como ?, para não confundir dois nomes.
  label="${path//[[:cntrl:]]/?}"
  if [ "$status" -eq 0 ]; then
    # Nada do caminho é impresso, nem em parte: só a posição na lista.
    printf '%scaminho oculto (entrada %d de %s): caminho contém termo proibido\n' \
      "$PREFIX" "$entry" "$LIST_NAME"
    label="caminho oculto (entrada $entry)"
    COUNT=$((COUNT + 1))
  fi

  case "$mode" in
    160000) return 0 ;; # submódulo: só o caminho é verificado
    100644 | 100755 | 120000) ;;
    *) fail_closed "modo git inesperado na entrada $entry" ;;
  esac

  check_blob "$sha" "$label" "$entry"
}

# Confere o índice do git: o modo sem argumento.
check_index() {
  local rec entry=0
  local -a records=()
  list_tracked
  mapfile -d '' -t records < "$LIST_TMP"
  for rec in "${records[@]}"; do
    # F17: o CR do caminho não sai do registro; só a impressão troca
    # caracteres de controle por ?.
    rec="${rec#$'\xef\xbb\xbf'}"
    [ -n "$rec" ] || continue
    entry=$((entry + 1))
    check_entry "$rec" "$entry"
  done
}

main() {
  local lib
  case "$#:${1:-}" in
    0: | 1:--objects) ;;
    # O argumento não é repetido: pode conter o termo.
    *) fail_closed "argumento desconhecido; uso: check-terms.sh [--objects]" ;;
  esac

  new_tmp TERMS_TMP
  new_tmp LIST_TMP
  new_tmp BLOB_TMP
  new_tmp OBJ_TMP
  new_tmp HDR_TMP
  new_tmp IN_TMP

  load_term_list
  if [ "$#" -eq 0 ]; then
    check_index
  else
    # Sem dirname: o caminho do repositório nunca vai ao argv de um comando.
    case "${BASH_SOURCE[0]}" in
      */*) lib="${BASH_SOURCE[0]%/*}/terms/objects.sh" ;;
      *) lib=terms/objects.sh ;;
    esac
    [ -f "$lib" ] || fail_closed "biblioteca ausente: scripts/terms/objects.sh"
    # shellcheck source-path=SCRIPTDIR source=terms/objects.sh
    source "$lib"
    check_objects
  fi

  printf 'total: %d ocorrência(s)\n' "$COUNT" >&2
  if [ "$COUNT" -eq 0 ]; then
    exit 0
  fi
  exit 1
}

main "$@"
