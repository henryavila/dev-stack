#!/usr/bin/env bash
# Verifica termos proibidos. Nunca imprime um termo: só caminho, linha e total.
# Sem argumento, confere cada arquivo do índice do git. Com --objects, confere
# os registros do stdin, um por linha (ADR 0016): `commit <sha>` (árvore e
# mensagem), `tag <sha>` (mensagem de cada tag anotada da cadeia), `ref <nome>`
# (nome da ref) e `range <base> <head>` (cada commit de base..head).
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
set +xv
export LC_ALL=C.UTF-8

terms_tmp="" list_tmp="" blob_tmp="" obj_tmp=""
count=0 # ocorrências achadas; report_hits, check_entry e check_ref somam aqui
prefix=""                # objeto da linha de saída no modo --objects
list_name="git ls-files" # origem da lista de entradas, nas mensagens
declare -A blob_hits=() seen=() # cache por blob; commits já conferidos
# shellcheck disable=SC2329
cleanup() {
  local f
  for f in "$terms_tmp" "$list_tmp" "$blob_tmp" "$obj_tmp"; do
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

# Procura os termos em $blob_tmp e devolve em $hits uma linha por ocorrência
# (<linha>:<texto>). $1 é a posição, usada na mensagem de falha.
grep_file() {
  local status=0
  hits="$(grep -a -F -i -n -o -f "$terms_tmp" < "$blob_tmp")" || status=$?
  case "$status" in
    0 | 1) ;;
    *) fail_closed "não foi possível verificar o conteúdo da entrada $1" ;;
  esac
  [ "$status" -eq 0 ] || hits=""
}

# Imprime cada ocorrência de $hits com o rótulo $1.
report_hits() {
  local line_match
  [ -n "$hits" ] || return 0
  while IFS= read -r line_match; do
    printf '%s%s:%s: termo proibido\n' "$prefix" "$1" "${line_match%%:*}"
    count=$((count + 1))
  done <<< "$hits"
}

# Verifica o conteúdo do blob $1 e imprime cada ocorrência com o rótulo $2.
# $3 é a posição na lista, usada nas mensagens de falha. O resultado fica
# guardado por blob: o mesmo blob em vários commits é lido uma vez.
check_blob() {
  local sha="$1" label="$2" entry="$3" hits status=0
  if [ -n "${blob_hits[$sha]+x}" ]; then
    hits="${blob_hits[$sha]}"
  else
    git cat-file blob "$sha" > "$blob_tmp" 2>/dev/null || status=$?
    if [ "$status" -ne 0 ]; then
      fail_closed "git cat-file falhou (código $status) na entrada $entry"
    fi
    grep_file "$entry"
    blob_hits[$sha]="$hits"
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
  grep -F -i -q -f "$terms_tmp" <<< "$path" || status=$?
  case "$status" in
    0 | 1) ;;
    *) fail_closed "não foi possível verificar o caminho da entrada $entry" ;;
  esac

  # F17: controle no caminho aparece como ?, para não confundir dois nomes.
  label="${path//[[:cntrl:]]/?}"
  if [ "$status" -eq 0 ]; then
    # Nada do caminho é impresso, nem em parte: só a posição na lista.
    printf '%scaminho oculto (entrada %d de %s): caminho contém termo proibido\n' \
      "$prefix" "$entry" "$list_name"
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

# Modo --objects (ADR 0016, D05-04 e D05-05). Nenhum valor de registro é
# impresso: só o tipo, o sha curto e a posição do registro no stdin. Falha
# fechada se $1 não é um sha em hexadecimal: só sha vai ao argv do git.
need_sha() { # <valor> <registro>
  if [[ ! "$1" =~ ^[0-9a-f]{7,64}$ ]]; then
    fail_closed "registro $2: objeto não é um sha"
  fi
}

# Grava em $obj_type o tipo do objeto $1 (registro $2).
object_type() {
  local status=0
  obj_type="$(git cat-file -t "$1" 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "registro $2: objeto ausente do repositório"
  fi
}

# Confere a mensagem do objeto $2 do tipo $1 (commit ou tag): o texto depois
# da primeira linha vazia. $3 é o registro.
check_message() {
  local hits status=0
  git cat-file "$1" "$2" > "$obj_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git cat-file falhou (código $status) no registro $3"
  fi
  sed -e '1,/^$/d' "$obj_tmp" > "$blob_tmp"
  grep_file "$3"
  report_hits mensagem
}

# Confere o caminho e o conteúdo de cada entrada da árvore do commit $1.
check_tree() { # <sha> <registro>
  local rec mode rest sha path entry=0 status=0
  local -a records=()
  git ls-tree -r -z --full-tree "$1" > "$list_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git ls-tree falhou (código $status) no registro $2"
  fi
  mapfile -d '' -t records < "$list_tmp"
  for rec in "${records[@]}"; do
    [ -n "$rec" ] || continue
    entry=$((entry + 1))
    # <modo> <tipo> <sha>\t<caminho> vira o formato de git ls-files -s.
    mode="${rec%% *}"
    rest="${rec#* }"
    rest="${rest#* }"
    sha="${rest%%$'\t'*}"
    path="${rest#*$'\t'}"
    check_entry "$mode $sha 0"$'\t'"$path" "$entry"
  done
}

# Confere a árvore e a mensagem do commit $1 (registro $2), uma vez só.
check_commit() {
  local full short obj_type status=0
  need_sha "$1" "$2"
  object_type "$1" "$2"
  [ "$obj_type" = commit ] || fail_closed "registro $2: objeto não é commit"
  full="$(git rev-parse --verify -q "$1^{commit}")" || status=$?
  [ "$status" -eq 0 ] || fail_closed "registro $2: commit ilegível"
  [ -z "${seen[$full]+x}" ] || return 0
  seen[$full]=1
  short="$(git rev-parse --short "$full")"
  prefix="commit $short: "
  check_tree "$full" "$2"
  check_message commit "$full" "$2"
  prefix=""
}

# Confere a mensagem de cada tag anotada da cadeia que começa em $1; o commit
# do fim da cadeia vem em registro próprio.
check_tag() { # <sha> <registro>
  local sha="$1" obj_type short header
  need_sha "$sha" "$2"
  object_type "$sha" "$2"
  [ "$obj_type" = tag ] || fail_closed "registro $2: objeto não é tag anotada"
  while [ "$obj_type" = tag ]; do
    short="$(git rev-parse --short "$sha")"
    prefix="tag $short: "
    check_message tag "$sha" "$2"
    prefix=""
    IFS= read -r header < "$obj_tmp" || :
    sha="${header#object }"
    need_sha "$sha" "$2"
    object_type "$sha" "$2"
  done
}

# Confere o nome de ref $1 (registro $2), que vai ao grep pelo stdin.
check_ref() {
  local status=0
  grep -F -i -q -f "$terms_tmp" <<< "$1" || status=$?
  [ "$status" -ne 1 ] || return 0
  [ "$status" -eq 0 ] || fail_closed "não foi possível verificar o nome de ref do registro $2"
  printf 'nome de ref oculto (registro %d): nome contém termo proibido\n' "$2"
  count=$((count + 1))
}

# Confere cada commit de base..head, do mais antigo ao mais novo.
check_range() { # <base> <head> <registro>
  local c status=0
  local -a commits=()
  need_sha "$1" "$3"
  need_sha "$2" "$3"
  for c in "$1" "$2"; do
    git rev-parse -q --verify "$c^{commit}" > /dev/null || fail_closed "registro $3: base ou head não é commit"
  done
  git rev-list --reverse "$2" "^$1" > "$list_tmp" 2>/dev/null || status=$?
  [ "$status" -eq 0 ] || fail_closed "git rev-list falhou (código $status) no registro $3"
  # A lista é lida inteira antes que check_tree reuse o $list_tmp.
  mapfile -t commits < "$list_tmp"
  for c in "${commits[@]}"; do
    check_commit "$c" "$3"
  done
}

# Lê os registros do stdin e confere cada um. Linha vazia é ignorada.
check_objects() {
  local rec kind value n=0
  local -a records=()
  if ! git rev-parse --git-dir > /dev/null 2>&1; then
    fail_closed "não é um repositório git; não há objetos para verificar"
  fi
  list_name="git ls-tree"
  mapfile -t records
  for rec in "${records[@]}"; do
    [ -n "$rec" ] || continue
    n=$((n + 1))
    kind="${rec%% *}"
    value="${rec#* }"
    [ "$kind" != "$rec" ] || fail_closed "registro $n sem valor"
    case "$kind" in
      commit) check_commit "$value" "$n" ;;
      tag) check_tag "$value" "$n" ;;
      ref) check_ref "$value" "$n" ;;
      range)
        [[ "$value" == *" "* ]] || fail_closed "registro $n: range sem head"
        check_range "${value%% *}" "${value#* }" "$n"
        ;;
      *) fail_closed "registro $n de tipo desconhecido" ;;
    esac
  done
}

# Confere o índice do git: o modo sem argumento.
check_index() {
  local rec entry=0
  local -a records=()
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
}

main() {
  case "$#:${1:-}" in
    0: | 1:--objects) ;;
    # O argumento não é repetido: pode conter o termo.
    *) fail_closed "argumento desconhecido; uso: check-terms.sh [--objects]" ;;
  esac

  new_tmp terms_tmp
  new_tmp list_tmp
  new_tmp blob_tmp
  new_tmp obj_tmp

  load_term_list
  if [ "$#" -eq 0 ]; then
    check_index
  else
    check_objects
  fi

  printf 'total: %d ocorrência(s)\n' "$count" >&2
  if [ "$count" -eq 0 ]; then
    exit 0
  fi
  exit 1
}

main "$@"
