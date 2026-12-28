#!/usr/bin/env bash
# Verificador de consumidor (ADR 0027): um PR de funcionalidade cita no corpo a
# necessidade de docs/consumers.md e o caso do e2e que a prova.
#
# Uso: check-consumer.sh --body <arquivo> --cases <arquivo> --base <commit>
#
# Pede consumidor o diff <base>...HEAD (sem renomeação) com .go que não é
# teste em internal/provider/<tipo>/ ou internal/platform/<nome>/, ou com
# qualquer arquivo de catalog/ ou packs/. O corpo traz um ou mais pares de
# linhas seguidas, "Consumidor: <id>" e "Prova: <ambiente>/<caso>"; os casos
# são as linhas "caso <ambiente>/<nome> consumidores=<id>[,<id>]" da saída do
# e2e. Todo erro é listado. Código 0 passou ou não se aplica, 1 achado e 2
# quando não conseguiu verificar.
#
# O corpo, a tabela e os casos são texto de fora: só são lidos por read,
# comparados entre aspas e mostrados sem caractere de controle.
set -euo pipefail
set -E
unset CDPATH GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY \
  GIT_EXTERNAL_DIFF
export LC_ALL=C GIT_NO_REPLACE_OBJECTS=1
trap 'exit 2' ERR

root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
ID_RE='^[a-z0-9]+(-[a-z0-9]+)*$'
PROOF_RE='^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$'
CASE_RE='^caso ([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+) consumidores=([a-z0-9,-]+)$'
# Maior linha de par ou de caso: acima disso não é id nem nome de caso.
MAX_LINE=300 MAX_CASE=4096
NO_PAIR="nenhum par no corpo do PR; escreva duas linhas seguidas, começando na primeira \
coluna, sem lista nem negrito: 'Consumidor: <id>' e 'Prova: <ambiente>/<caso>'. Exemplo: \
'Consumidor: app-a-redis' e, na linha de baixo, 'Prova: container-dono/redis_responde'"

work="" body="" cases="" base="" pairs=0 pending="" has_pending=0 row_state=0
findings=() broken=() feature=() ids=() case_names=() case_ids=()

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  [[ -z "$work" ]] || rm -rf -- "$work"
}
trap cleanup EXIT

# Texto de fora pronto para mensagem: cortado, só ASCII visível e sem o ##[
# que o runner lê como comando em qualquer ponto da linha.
show() {
  local s=${1:0:120}
  s=${s//[^[:print:]]/?}
  printf '%s' "${s//'##['/'??['}"
}

incomplete() {
  printf 'check-consumer: erro: %s; nada garante que verificou\n' "$1" >&2
  exit 2
}

emit() {
  printf 'check-consumer: %s\n' "$1" || incomplete "não foi possível escrever a saída"
}

parse_args() {
  local usage="uso: check-consumer.sh --body <arquivo> --cases <arquivo> --base <commit>"
  while [[ $# -gt 0 ]]; do
    [[ $# -ge 2 ]] || incomplete "$usage"
    case "$1" in
      --body) body=$2 ;;
      --cases) cases=$2 ;;
      --base) base=$2 ;;
      *) incomplete "$usage" ;;
    esac
    shift 2
  done
  [[ -n "$body" && -n "$cases" && -n "$base" ]] || incomplete "$usage"
}

# Enche feature com os caminhos do diff que pedem consumidor.
feature_paths() {
  local full path
  local -a bases=() paths=()
  full="$(git -C "$root" rev-parse --verify --quiet --end-of-options "$base^{commit}")" ||
    incomplete "--base não é um commit: $(show "$base")"
  git -C "$root" merge-base --all "$full" HEAD > "$work/bases" ||
    incomplete "sem merge-base entre a base e o HEAD"
  mapfile -t bases < "$work/bases"
  # escolha do executor: com mais de uma merge-base o diff de três pontos usa
  # só uma e pode esconder arquivo.
  [[ ${#bases[@]} -eq 1 ]] || incomplete "mais de uma merge-base entre a base e o HEAD"
  git -C "$root" diff --name-only -z --no-renames --no-relative --ignore-submodules=none \
    "$full...HEAD" > "$work/diff" || incomplete "o git diff falhou"
  mapfile -d '' -t paths < "$work/diff"
  for path in "${paths[@]}"; do
    if [[ "$path" =~ ^(catalog|packs)(/|$) ]]; then
      feature+=("$path")
    elif [[ "$path" =~ ^internal/(provider|platform)/[^/]+/.*\.go$ && "$path" != *_test.go ]]; then
      feature+=("$path")
    fi
  done
}

# Copia <origem> para <destino> trocando o byte nulo, que o read descartaria,
# por um caractere de controle: ele nunca some de dentro de um id.
load() { # <origem> <destino>
  [[ -f "$1" && -r "$1" ]] || return 1
  tr '\0' '\001' < "$1" > "$2" || return 1
}

# Uma linha da tabela, já sem o CR. row_state: 0 antes, 1 cabeçalho lido, 2
# nas linhas de dado, 3 depois da tabela.
table_row() { # <linha> <número>
  local row=$1 where="docs/consumers.md:$2" sep='^\|([[:blank:]]*:?-+:?[[:blank:]]*\|){4}[[:blank:]]*$'
  local head='^\|[[:blank:]]*id[[:blank:]]*\|([^|]*\|){3}[[:blank:]]*$' id seen
  local data='^\|[[:blank:]]*([^|]*[^|[:blank:]])[[:blank:]]*\|([^|]*[^|[:blank:]][^|]*\|){3}[[:blank:]]*$'
  if [[ "$row_state" -eq 0 && "$row" =~ $head ]]; then
    row_state=1
  elif [[ "$row_state" -eq 1 && "$row" =~ $sep ]]; then
    row_state=2
  elif [[ "$row_state" -eq 2 && "$row" =~ $data ]]; then
    id=${BASH_REMATCH[1]}
    [[ "$id" =~ $ID_RE ]] || broken+=("$where: id inválido: $(show "$id")")
    for seen in "${ids[@]}"; do
      [[ "$seen" != "$id" ]] || broken+=("$where: id repetido: $(show "$id")")
    done
    ids+=("$id")
  else
    broken+=("$where: linha de tabela fora do formato")
  fi
}

read_table() {
  local line n=0
  if ! load "$root/docs/consumers.md" "$work/table"; then
    broken+=("docs/consumers.md: não deu para ler")
    return 0
  fi
  while IFS= read -r line || [[ -n "$line" ]]; do
    n=$((n + 1))
    [[ "${line: -1}" != $'\r' ]] || line=${line:0:${#line}-1}
    if [[ "$line" =~ ^[[:blank:]]*\| ]]; then
      [[ ${#line} -le $MAX_CASE ]] || { broken+=("docs/consumers.md:$n: linha longa demais"); continue; }
      table_row "${line#"${BASH_REMATCH[0]%|}"}" "$n"
    elif [[ "$row_state" -eq 2 ]]; then
      row_state=3
    fi
  done < "$work/table"
  [[ ${#ids[@]} -gt 0 ]] || broken+=("docs/consumers.md: nenhuma linha na tabela")
}

read_cases() {
  local line
  if ! load "$cases" "$work/cases"; then
    broken+=("casos do e2e: não deu para ler o arquivo de --cases")
    return 0
  fi
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" == 'caso '* && ${#line} -le $MAX_CASE ]] || continue
    [[ "${line: -1}" != $'\r' ]] || line=${line:0:${#line}-1}
    [[ "$line" =~ $CASE_RE ]] || continue
    case_names+=("${BASH_REMATCH[1]}")
    case_ids+=(",${BASH_REMATCH[2]},")
  done < "$work/cases"
}

# Confere um par: o id na tabela, o caso entre os que passaram e o id no caso.
check_pair() { # <id> <ambiente/caso>
  local id=$1 proof=$2 seen i known=0 ran=0 cited=0
  pairs=$((pairs + 1))
  for seen in "${ids[@]}"; do
    [[ "$seen" != "$id" ]] || known=1
  done
  [[ "$known" -eq 1 ]] || findings+=("id não está em docs/consumers.md: $(show "$id")")
  for i in "${!case_names[@]}"; do
    [[ "${case_names[i]}" == "$proof" ]] || continue
    ran=1
    [[ "${case_ids[i]}" != *",$id,"* ]] || cited=1
  done
  if [[ "$ran" -eq 0 ]]; then
    findings+=("caso não rodou ou não passou: $(show "$proof")")
  elif [[ "$cited" -eq 0 ]]; then
    findings+=("o caso $(show "$proof") não cita o consumidor $(show "$id")")
  fi
}

orphan_consumer() {
  [[ "$has_pending" -eq 0 ]] || findings+=("Consumidor sem Prova na linha seguinte: $(show "$pending")")
  has_pending=0
}

# Uma linha do corpo que começa por "Consumidor:" ou "Prova:", já sem o CR.
pair_line() { # <linha>
  local line=$1 key=${1%%:*} value
  if [[ ${#line} -gt $MAX_LINE ]]; then
    orphan_consumer
    findings+=("linha de $key longa demais")
    return 0
  fi
  while [[ "${line: -1}" == [[:blank:]] ]]; do
    line=${line:0:${#line}-1}
  done
  [[ "$line" == "$key: "* ]] && value=${line#"$key: "} || value=""
  if [[ "$key" == Consumidor ]]; then
    while [[ "${value:0:1}" == [[:blank:]] ]]; do
      value=${value:1}
    done
    orphan_consumer
    [[ -n "$value" ]] || findings+=("formato de Consumidor: use 'Consumidor: <id>'")
    [[ -z "$value" || "$value" =~ $ID_RE ]] || findings+=("id inválido: $(show "$value")")
    pending=$value has_pending=1
    return 0
  fi
  if [[ "$has_pending" -eq 0 ]]; then
    findings+=("Prova sem Consumidor na linha anterior: $(show "$value")")
    return 0
  fi
  has_pending=0
  if [[ ! "$value" =~ $PROOF_RE ]]; then
    findings+=("formato de Prova: use 'Prova: <ambiente>/<caso>'")
  elif [[ "$pending" =~ $ID_RE ]]; then
    check_pair "$pending" "$value"
  fi
}

read_body() {
  local line
  if ! load "$body" "$work/body"; then
    broken+=("corpo do PR: não deu para ler o arquivo de --body")
    return 0
  fi
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "${line: -1}" != $'\r' ]] || line=${line:0:${#line}-1}
    if [[ "$line" == 'Consumidor:'* || "$line" == 'Prova:'* ]]; then
      pair_line "$line"
    else
      orphan_consumer
    fi
  done < "$work/body"
  orphan_consumer
}

main() {
  local item
  parse_args "$@"
  work="$(mktemp -d)" || incomplete "mktemp falhou"
  feature_paths
  if [[ ${#feature[@]} -eq 0 ]]; then
    emit "PR sem funcionalidade; nada a conferir"
    exit 0
  fi
  read_table
  read_cases
  read_body
  if [[ ${#broken[@]} -gt 0 ]]; then
    for item in "${broken[@]}"; do
      printf 'check-consumer: erro: %s\n' "$item" >&2
    done
    incomplete "entrada ilegível"
  fi
  [[ "$pairs" -gt 0 ]] || findings+=("$NO_PAIR")
  if [[ ${#findings[@]} -eq 0 ]]; then
    emit "ok: $pairs par(es) conferido(s)"
    exit 0
  fi
  emit "este PR pede consumidor por causa de: $(show "${feature[0]}") (${#feature[@]} arquivo(s))"
  for item in "${findings[@]}"; do
    emit "$item"
  done
  emit "total: ${#findings[@]} achado(s)"
  exit 1
}

main "$@"
