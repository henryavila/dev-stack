#!/usr/bin/env bash
# Confere o trailer `Entrega: <id>` (ADR 0030, item 7; D16): um só por commit,
# com o id D<nn>, M<n>-<nn> ou avulso. Vale para o commit com data de
# committer a partir de trailer_since.
#
# Uso: check-trailer.sh --message <arquivo>     o hook commit-msg
#      check-trailer.sh --range <base>..<head>  a CI; o merge fica de fora
# Saída: 0 ok; 1 algum commit sem o trailer certo; 2 não deu para verificar.
# Com GITHUB_EVENT_NAME diferente de pull_request, o --range sai 0: fora de
# PR não há intervalo.
# A mensagem é texto de fora: nada dela é interpretado nem impresso.
set -euo pipefail
unset CDPATH
export LC_ALL=C GIT_NO_REPLACE_OBJECTS=1

# A data de início mora só aqui: o scripts/sinais.sh lê esta linha.
trailer_since=2026-12-29T00:00:00Z

usage='uso: check-trailer.sh --message <arquivo> | --range <base>..<head>'
since=0

die() {
  printf 'check-trailer: erro: %s\n' "$1" >&2
  exit 2
}

# Escreve os trailers da mensagem lida do stdin. Roda na raiz do sistema, sem
# a configuração do usuário, do repositório nem de comando: trailer.* mudaria
# o que é lido.
parse_trailers() { # [-c chave=valor]
  env -u GIT_DIR -u GIT_WORK_TREE -u GIT_COMMON_DIR -u GIT_CONFIG \
    -u GIT_CONFIG_COUNT -u GIT_CONFIG_PARAMETERS GIT_CONFIG_NOSYSTEM=1 \
    GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null \
    git -C / "$@" interpret-trailers --parse --no-divider
}

# Diz o que falta nos trailers do stdin (1), ou nada (0).
verdict() {
  local line value="" count=0
  while IFS= read -r line; do
    [[ "${line,,}" == entrega:* ]] || continue
    count=$((count + 1))
    value=$line
  done
  if [[ "$count" -eq 0 ]]; then
    printf 'falta o trailer Entrega\n'
  elif [[ "$count" -gt 1 ]]; then
    printf 'há mais de um trailer Entrega\n'
  elif [[ ! "$value" =~ ^Entrega:\ (D[0-9]{2}|M[0-9]-[0-9]{2}|avulso)$ ]]; then
    printf 'id de Entrega fora da forma\n'
  else
    return 0
  fi
  return 1
}

hint() {
  printf 'check-trailer: ponha no último parágrafo, um só: Entrega: <id> (D16, M1-45 ou avulso)\n' >&2
}

# O caractere de comentário em vigor. commentChar e commentString são a mesma
# variável do git, e vale a última definida, na ordem em que o git lê os
# arquivos, que é a ordem desta lista.
comment_char() {
  local list
  list="$(git config --get-regexp '^core\.comment(char|string)$')" || return 0
  list=${list##*$'\n'}
  printf '%s' "${list#* }"
}

check_message() { # <arquivo>
  local ident comment merge_head parsed why
  local -a opts=()
  [[ -f "$1" && -r "$1" ]] || die "arquivo de mensagem ilegível"
  git rev-parse --git-dir > /dev/null 2>&1 || die "não é um repositório git"
  # O arquivo, e não o nome: uma branch MERGE_HEAD também resolveria.
  merge_head="$(git rev-parse --git-path MERGE_HEAD)" || die "git rev-parse falhou"
  [[ ! -f "$merge_head" ]] || return 0
  ident="$(git var GIT_COMMITTER_IDENT)" || die "sem identidade de committer"
  [[ "$ident" =~ \>\ ([0-9]+)\ [+-][0-9]+$ ]] || die "data do committer ilegível"
  [[ "${BASH_REMATCH[1]}" -ge "$since" ]] || return 0
  # Só o caractere de comentário vem da configuração: é o que separa, no
  # arquivo do editor, a mensagem do que o git vai tirar.
  comment="$(comment_char)"
  [[ -z "$comment" || "$comment" == auto ]] || opts=(-c "core.commentChar=$comment")
  parsed="$(parse_trailers "${opts[@]}" < "$1")" || die "git interpret-trailers falhou"
  why="$(verdict <<< "$parsed")" && return 0
  printf 'check-trailer: %s\n' "$why" >&2
  hint
  # Com auto, o git escolhe o caractere pela mensagem e não o diz ao hook.
  [[ "$comment" != auto ]] ||
    printf 'check-trailer: com core.commentChar=auto o trailer pode ficar escondido; fixe um caractere\n' >&2
  return 1
}

check_range() { # <base>..<head>
  local base head shallow list ts sha body parsed why bad=0
  if [[ "${GITHUB_EVENT_NAME:-pull_request}" != pull_request ]]; then
    echo "check-trailer: fora de PR, nada a conferir"
    return 0
  fi
  # Ponta vazia, três pontos ou um .. a mais não são commit: o rev-parse abaixo
  # recusa. Sem .. nenhum, as duas pontas seriam a mesma.
  [[ "$1" == *..* ]] || die "$usage"
  base=${1%%..*}
  head=${1#*..}
  shallow="$(git rev-parse --is-shallow-repository 2> /dev/null)" || die "não é um repositório git"
  [[ "$shallow" == false ]] || die "clone raso: o intervalo não está inteiro"
  base="$(git rev-parse -q --verify --end-of-options "$base^{commit}")" || die "base desconhecida"
  head="$(git rev-parse -q --verify --end-of-options "$head^{commit}")" || die "head desconhecido"
  list="$(git rev-list --no-merges --reverse --timestamp "$base..$head")" || die "git rev-list falhou"
  while read -r ts sha; do
    [[ -n "$sha" && "$ts" -ge "$since" ]] || continue
    body="$(git -c log.showSignature=false log -1 --format=%B --encoding=UTF-8 "$sha")" ||
      die "git log falhou"
    parsed="$(parse_trailers <<< "$body")" || die "git interpret-trailers falhou"
    why="$(verdict <<< "$parsed")" && continue
    printf 'check-trailer: %s: %s\n' "${sha:0:12}" "$why" >&2
    bad=1
  done <<< "$list"
  [[ "$bad" -eq 0 ]] || hint
  return "$bad"
}

main() {
  [[ $# -eq 2 && ("$1" == --message || "$1" == --range) ]] || die "$usage"
  since="$(date -u -d "$trailer_since" +%s)" || die "data de início inválida"
  if [[ "$1" == --message ]]; then
    check_message "$2"
  else
    check_range "$2"
  fi
}

main "$@"
