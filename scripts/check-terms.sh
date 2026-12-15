#!/usr/bin/env bash
# Verifica termos proibidos em todo arquivo rastreado pelo git.
# Nunca imprime um termo: só caminho, linha e o total.
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
set +xv
export LC_ALL=C.UTF-8

terms_tmp="" list_tmp="" blob_tmp=""
count=0 # ocorrências achadas; check_entry e check_blob somam aqui
# shellcheck disable=SC2329
cleanup() {
  local f
  for f in "$terms_tmp" "$list_tmp" "$blob_tmp"; do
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

# Carrega a lista de termos em $terms_tmp. A mensagem de falha diz a fonte
# (F14), nunca o valor da variável, que pode conter o termo (F21).
load_term_list() {
  local terms_file source_label
  if [ -n "${FORBIDDEN_TERMS:-}" ]; then
    source_label="variável FORBIDDEN_TERMS"
    load_terms "$terms_tmp" <<< "$FORBIDDEN_TERMS"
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
    load_terms "$terms_tmp" < "$terms_file"
  fi

  if [ ! -s "$terms_tmp" ]; then
    fail_closed "$source_label: nenhum termo válido na lista de termos proibidos"
  fi
}

# Entra na raiz do repositório e grava em $list_tmp a lista do índice do git.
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
  git ls-files -s -z > "$list_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git ls-files falhou (código $status); a lista de arquivos rastreados não é confiável"
  fi
}

# Verifica o conteúdo do blob $1 e imprime cada ocorrência com o rótulo $2.
# $3 é a posição na lista, usada nas mensagens de falha.
check_blob() {
  local sha="$1" label="$2" entry="$3" hits line_match status=0
  git cat-file blob "$sha" > "$blob_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git cat-file falhou (código $status) na entrada $entry"
  fi

  status=0
  hits="$(grep -a -F -i -n -o -f "$terms_tmp" < "$blob_tmp")" || status=$?
  case "$status" in
    0 | 1) ;;
    *) fail_closed "não foi possível verificar o conteúdo da entrada $entry" ;;
  esac
  if [ "$status" -eq 0 ]; then
    while IFS= read -r line_match; do
      printf '%s:%s: termo proibido\n' "$label" "${line_match%%:*}"
      count=$((count + 1))
    done <<< "$hits"
  fi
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
  grep -F -i -q -f "$terms_tmp" <<< "$path" || status=$?
  case "$status" in
    0 | 1) ;;
    *) fail_closed "não foi possível verificar o caminho da entrada $entry" ;;
  esac

  # F17: controle no caminho aparece como ?, para não confundir dois nomes.
  label="${path//[[:cntrl:]]/?}"
  if [ "$status" -eq 0 ]; then
    # Nada do caminho é impresso, nem em parte: só a posição na lista.
    printf 'caminho oculto (entrada %d de git ls-files): caminho contém termo proibido\n' "$entry"
    label="caminho oculto (entrada $entry)"
    count=$((count + 1))
  fi

  case "$mode" in
    160000) return 0 ;; # submódulo: só o caminho é verificado
    100644 | 100755 | 120000) ;;
    *) fail_closed "modo git inesperado na entrada $entry" ;;
  esac

  check_blob "$sha" "$label" "$entry"
}

main() {
  local rec entry=0
  local -a records=()

  new_tmp terms_tmp
  new_tmp list_tmp
  new_tmp blob_tmp

  load_term_list
  list_tracked
  mapfile -d '' -t records < "$list_tmp"

  for rec in "${records[@]}"; do
    # F17: o CR do caminho não sai do registro; só a impressão troca
    # caracteres de controle por ?.
    rec="${rec#$'\xef\xbb\xbf'}"
    [ -n "$rec" ] || continue
    entry=$((entry + 1))
    check_entry "$rec" "$entry"
  done

  printf 'total: %d ocorrência(s)\n' "$count" >&2
  if [ "$count" -eq 0 ]; then
    exit 0
  fi
  exit 1
}

main "$@"
