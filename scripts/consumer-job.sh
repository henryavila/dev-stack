#!/usr/bin/env bash
# Job consumidor do .github/workflows/e2e.yml (ADR 0027, item 5): decide se há
# o que conferir, confere o checkout, a base e as saídas do e2e desta execução
# e chama o scripts/check-consumer.sh.
#
# Uso: consumer-job.sh --artifacts <pasta>
#
# A pasta é a do actions/download-artifact, com uma subpasta por artefato:
# casos-linux-<run>/casos-linux.txt e casos-wsl-<run>/casos-wsl.txt. O número
# da execução no nome é o que recusa a saída de outra.
#
# Do ambiente: os GITHUB_* do runner, GH_TOKEN (só leitura) e o resultado dos
# jobs do e2e em RESULT_LINUX e RESULT_WSL. Fora de pull_request sai 0. No PR,
# o código é o do check-consumer.sh: 0 passou ou não se aplica, 1 achado e 2
# não verificou. É 2 também quando um job do e2e não terminou em success, o
# checkout ou a base não são os do PR, falta um artefato ou nenhum caso que
# passou cita consumidor.
#
# O corpo do PR vem da API, não do evento: ao rodar o job de novo, o evento
# ainda traz o corpo antigo. Nada do PR é executado nem vai para o argv.
set -euo pipefail
set -E
unset CDPATH GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY
export LC_ALL=C GIT_NO_REPLACE_OBJECTS=1
trap 'exit 2' ERR

root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
SHA_RE='^[0-9a-f]{40}$'
work="" artifacts="" repo="" number="" pr_head="" pr_base="" pr_ref="" base="" total=0

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  [[ -z "$work" ]] || rm -rf -- "$work"
}
trap cleanup EXIT

# Texto de fora pronto para mensagem: cortado, só ASCII visível e sem o ##[ e
# o :: que o runner lê como comando.
show() {
  local s=${1:0:120}
  s=${s//[^[:print:]]/?}
  s=${s//'##['/'??['}
  printf '%s' "${s//::/??}"
}

incomplete() {
  printf 'consumer-job: erro: %s; nada garante que verificou\n' "$1" >&2
  exit 2
}

check_results() {
  [[ "${RESULT_LINUX:-}" == success ]] ||
    incomplete "o job e2e-linux terminou em '$(show "${RESULT_LINUX:-vazio}")', não em success"
  [[ "${RESULT_WSL:-}" == success ]] ||
    incomplete "o job e2e-wsl terminou em '$(show "${RESULT_WSL:-vazio}")', não em success"
}

# Campo de texto não vazio e de uma linha só de um JSON.
field() { # <arquivo> <caminho no jq>
  jq -er "$2 | strings | select(length > 0 and (test(\"[\\n\\r]\") | not))" "$1" 2> /dev/null
}

read_event() {
  local event="${GITHUB_EVENT_PATH:-}"
  repo="${GITHUB_REPOSITORY:-}"
  [[ "$repo" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || incomplete "GITHUB_REPOSITORY ausente ou inválido"
  [[ "${GITHUB_RUN_ID:-}" =~ ^[0-9]+$ ]] || incomplete "GITHUB_RUN_ID ausente ou inválido"
  [[ -f "$event" && -r "$event" ]] || incomplete "não deu para ler o GITHUB_EVENT_PATH"
  number="$(jq -er '.pull_request.number | numbers' "$event" 2> /dev/null)" ||
    incomplete "o evento não tem o número do PR"
  [[ "$number" =~ ^[1-9][0-9]*$ ]] || incomplete "o número do PR no evento é inválido"
  pr_head="$(field "$event" .pull_request.head.sha)" || incomplete "o evento não tem o head do PR"
  pr_base="$(field "$event" .pull_request.base.sha)" || incomplete "o evento não tem a base do PR"
  pr_ref="$(field "$event" .pull_request.base.ref)" || incomplete "o evento não tem a branch da base"
  [[ "$pr_head" =~ $SHA_RE && "$pr_base" =~ $SHA_RE ]] || incomplete "o head ou a base do evento não é um SHA"
}

is_ancestor() { # <commit> <commit>
  git -C "$root" merge-base --is-ancestor "$1" "$2" 2> /dev/null
}

# O HEAD é o merge de teste do PR (o checkout padrão) ou o head dele. No merge,
# a base é o primeiro pai: a da API pode estar atrás dele, e o diff traria o
# que entrou na branch da base nesse meio-tempo.
check_checkout() {
  local head
  local -a parents=()
  head="$(git -C "$root" rev-parse --verify --quiet 'HEAD^{commit}')" || incomplete "o checkout não tem HEAD"
  git -C "$root" cat-file -e "$pr_base^{commit}" 2> /dev/null ||
    incomplete "a base do PR não está no checkout; falta o fetch-depth 0"
  if [[ "$head" == "$pr_head" ]]; then
    ! is_ancestor "$head" "$pr_base" || incomplete "o head do PR já está na base; não há o que comparar"
    base="$pr_base"
    return 0
  fi
  [[ "$head" == "${GITHUB_SHA:-}" ]] || incomplete "o checkout não é o commit do PR (nem o head, nem o merge)"
  read -r -a parents <<< "$(git -C "$root" rev-list --parents -n 1 "$head")"
  [[ ${#parents[@]} -eq 3 && "${parents[2]}" == "$pr_head" ]] ||
    incomplete "o checkout não é o merge do head do PR"
  base="${parents[1]}"
  is_ancestor "$pr_base" "$base" || incomplete "o merge do checkout não é sobre a base do PR"
}

# O PR como está agora: tem de ser o desta execução, senão o corpo é de outra
# mudança ou a base mudou de branch.
read_body() {
  local pr="$work/pr.json" now
  gh api "repos/$repo/pulls/$number" > "$pr" || incomplete "a leitura do PR pela API falhou"
  now="$(field "$pr" .head.sha)" || incomplete "a resposta da API não tem o head do PR"
  [[ "$now" == "$pr_head" ]] || incomplete "o PR já tem outro head; vale a execução do head atual"
  now="$(field "$pr" .base.ref)" || incomplete "a resposta da API não tem a branch da base"
  [[ "$now" == "$pr_ref" ]] || incomplete "o PR mudou de branch de base depois desta execução"
  jq -ej 'if has("body") then .body // "" | strings else error("sem body") end' "$pr" \
    > "$work/body" 2> /dev/null || incomplete "a resposta da API não tem o corpo do PR"
}

# Junta em $work/cases as linhas "caso" de uma saída do e2e. Linha fora do
# formato, de outro ambiente ou com nome repetido, também entre os ambientes da
# mesma saída, não veio da suíte.
collect() { # <linux ou wsl> <ambientes da suíte, separados por |>
  local file="$artifacts/casos-$1-$GITHUB_RUN_ID/casos-$1.txt" line name
  local case_re="^caso ($2)/([A-Za-z0-9_.-]+) consumidores=[a-z0-9-]+(,[a-z0-9-]+)*\$"
  local -A passed=()
  [[ -f "$file" && ! -L "$file" && -r "$file" && -s "$file" ]] ||
    incomplete "falta a saída do e2e-$1 desta execução (casos-$1-$GITHUB_RUN_ID/casos-$1.txt)"
  tr '\0' '\001' < "$file" > "$work/raw"
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" == 'caso '* ]] || continue
    [[ "$line" =~ $case_re ]] || incomplete "linha de caso inválida na saída do e2e-$1: $(show "$line")"
    name=${BASH_REMATCH[2]}
    [[ -z "${passed[$name]:-}" ]] || incomplete "caso repetido na saída do e2e-$1: $(show "$name")"
    passed["$name"]=1 total=$((total + 1))
    printf '%s\n' "$line" >> "$work/cases"
  done < "$work/raw"
}

main() {
  local status=0 usage="uso: consumer-job.sh --artifacts <pasta>"
  [[ $# -eq 2 && "$1" == --artifacts && -n "$2" ]] || incomplete "$usage"
  artifacts=$2
  [[ -n "${GITHUB_EVENT_NAME:-}" ]] || incomplete "GITHUB_EVENT_NAME ausente"
  if [[ "$GITHUB_EVENT_NAME" != pull_request ]]; then
    echo "consumer-job: evento $(show "$GITHUB_EVENT_NAME"), não é PR; nada a conferir"
    exit 0
  fi
  check_results
  work="$(mktemp -d)" || incomplete "mktemp falhou"
  : > "$work/cases"
  read_event
  check_checkout
  collect linux 'container|container-dono'
  collect wsl wsl
  [[ "$total" -gt 0 ]] || incomplete "a lista de casos do e2e está vazia: nenhum caso que passou cita consumidor"
  read_body
  bash "$root/scripts/check-consumer.sh" --body "$work/body" --cases "$work/cases" --base "$base" || status=$?
  [[ "$status" -le 1 ]] || exit 2
  exit "$status"
}

main "$@"
