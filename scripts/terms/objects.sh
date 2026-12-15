# shellcheck shell=bash
# Modo --objects do check-terms.sh (ADR 0016: D05-04, D05-05 e o HARD GATE do
# repositório público). Biblioteca carregada por `source` pelo check-terms.sh,
# que já leu a lista e tem a falha fechada, os temporários e a conferência de
# árvore (check_entry, grep_file, report_hits). Lê do stdin um registro por
# linha:
#   commit <sha>         árvore, cabeçalhos e mensagem do commit;
#   tag <sha>            cabeçalhos e mensagem de cada tag anotada da cadeia;
#   ref <nome>           nome da ref, que vai ao grep pelo stdin;
#   range <base> <head>  cada commit de base..head, como `commit`;
#   text                 o resto do stdin, como texto (título e descrição do PR).
# Nenhum valor de registro é impresso: só o tipo, o sha curto e a posição do
# registro. Só sha em hexadecimal vai ao argv do git.

# Commits já conferidos: cada um, uma vez.
declare -gA SEEN=()

# Separa o objeto cru de $OBJ_TMP em cabeçalhos ($HDR) e mensagem ($MSG).
# Saem os cabeçalhos que são só sha (tree, parent, object), a linha "commit
# <sha>" do git log e a assinatura: o gpgsig do commit e o bloco do fim da
# mensagem da tag, que são base64. A mensagem do git log --pretty=raw vem
# recuada em quatro espaços. LC_ALL=C: o awk lê bytes, sem validar UTF-8.
read -r -d '' SPLIT_AWK << 'AWK' || :
BEGIN { hdr = ENVIRON["HDR"]; msg = ENVIRON["MSG"]; tag = ENVIRON["TAG"] }
NR == 1 && /^commit [0-9a-f]+$/ { next }
!body && $0 == "" { body = 1; next }
!body && /^ / { if (!sig) print > hdr; next }
!body {
  sig = ($0 ~ /^gpgsig(-sha256)? /)
  if (!sig && $0 !~ /^(tree|parent|object) [0-9a-f]+$/) print > hdr
  next
}
tag && /^-----BEGIN (PGP|SSH) SIGNATURE-----$/ { exit }
{ if (!tag) sub(/^    /, ""); print > msg }
AWK

# Falha fechada se $1 não é um sha em hexadecimal.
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

# Confere os cabeçalhos e a mensagem do objeto $2, do tipo $1, rotulado $3
# ("commit <curto>" ou "tag <curto>"); $4 é o registro. O commit vem do git
# log, que converte para UTF-8 a mensagem e os cabeçalhos de um commit com
# cabeçalho encoding; a tag vem crua (o git não grava encoding em tag).
check_object_text() {
  local status=0 tag=0
  if [ "$1" = commit ]; then
    git --no-pager log -1 --no-walk --encoding=UTF-8 --pretty=raw --no-color \
      --no-decorate --no-notes --no-show-signature --no-mailmap "$2" \
      > "$OBJ_TMP" 2>/dev/null || status=$?
  else
    tag=1
    git cat-file tag "$2" > "$OBJ_TMP" 2>/dev/null || status=$?
  fi
  if [ "$status" -ne 0 ]; then
    fail_closed "não foi possível ler o objeto do registro $4 (código $status)"
  fi
  : > "$HDR_TMP"
  : > "$BLOB_TMP"
  HDR="$HDR_TMP" MSG="$BLOB_TMP" TAG="$tag" LC_ALL=C awk "$SPLIT_AWK" < "$OBJ_TMP"
  # "<objeto> (rótulo)", sem o ": " que precede um caminho da árvore.
  set_prefix "$3 "
  grep_file "$4" "$HDR_TMP"
  report_hits "(cabeçalho)"
  grep_file "$4"
  report_hits "(mensagem)"
  set_prefix ""
}

# Confere o caminho e o conteúdo de cada entrada da árvore do commit $1.
check_tree() { # <sha> <registro>
  local rec mode rest sha path entry=0 status=0
  local -a records=()
  git ls-tree -r -z --full-tree "$1" > "$LIST_TMP" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git ls-tree falhou (código $status) no registro $2"
  fi
  mapfile -d '' -t records < "$LIST_TMP"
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

# Confere a árvore, os cabeçalhos e a mensagem do commit $1 (registro $2),
# uma vez só.
check_commit() {
  local full short obj_type status=0
  need_sha "$1" "$2"
  object_type "$1" "$2"
  [ "$obj_type" = commit ] || fail_closed "registro $2: objeto não é commit"
  full="$(git rev-parse --verify -q "$1^{commit}")" || status=$?
  [ "$status" -eq 0 ] || fail_closed "registro $2: commit ilegível"
  [ -z "${SEEN[$full]+x}" ] || return 0
  SEEN[$full]=1
  short="$(git rev-parse --short "$full")"
  set_prefix "commit $short: "
  check_tree "$full" "$2"
  check_object_text commit "$full" "commit $short" "$2"
}

# Confere cada tag anotada da cadeia que começa em $1; o commit do fim da
# cadeia vem em registro próprio.
check_tag() { # <sha> <registro>
  local sha="$1" obj_type short header
  need_sha "$sha" "$2"
  object_type "$sha" "$2"
  [ "$obj_type" = tag ] || fail_closed "registro $2: objeto não é tag anotada"
  while [ "$obj_type" = tag ]; do
    short="$(git rev-parse --short "$sha")"
    check_object_text tag "$sha" "tag $short" "$2"
    IFS= read -r header < "$OBJ_TMP" || :
    sha="${header#object }"
    need_sha "$sha" "$2"
    object_type "$sha" "$2"
  done
}

# Confere o nome de ref $1 (registro $2), que vai ao grep pelo stdin.
check_ref() {
  local status=0
  grep -F -i -q -f "$TERMS_TMP" <<< "$1" || status=$?
  [ "$status" -ne 1 ] || return 0
  [ "$status" -eq 0 ] || fail_closed "não foi possível verificar o nome de ref do registro $2"
  printf 'nome de ref oculto (registro %d): nome contém termo proibido\n' "$2"
  COUNT=$((COUNT + 1))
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
  git rev-list --reverse "$2" "^$1" > "$LIST_TMP" 2>/dev/null || status=$?
  [ "$status" -eq 0 ] || fail_closed "git rev-list falhou (código $status) no registro $3"
  # A lista é lida inteira antes que check_tree reuse o $LIST_TMP.
  mapfile -t commits < "$LIST_TMP"
  for c in "${commits[@]}"; do
    check_commit "$c" "$3"
  done
}

# Confere como texto o stdin a partir da linha $1 (registro $2): "(texto):N"
# conta a partir da primeira linha depois do registro.
check_text() {
  tail -n "+$1" "$IN_TMP" > "$BLOB_TMP"
  grep_file "$2"
  report_hits "(texto)"
}

# Lê os registros do stdin e confere cada um. Linha vazia é ignorada, salvo
# depois de `text`, que consome o resto do stdin.
check_objects() {
  local rec kind value n=0 i
  local -a records=()
  if ! git rev-parse --git-dir > /dev/null 2>&1; then
    fail_closed "não é um repositório git; não há objetos para verificar"
  fi
  set_list_name "git ls-tree"
  cat > "$IN_TMP"
  mapfile -t records < "$IN_TMP"
  for ((i = 0; i < ${#records[@]}; i++)); do
    rec="${records[i]}"
    [ -n "$rec" ] || continue
    n=$((n + 1))
    if [ "$rec" = text ]; then
      check_text "$((i + 2))" "$n"
      return 0
    fi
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
