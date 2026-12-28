#!/usr/bin/env bash
# Os sinais do scripts/sinais.sh que saem da API do GitHub e as issues.
# Biblioteca carregada por `source`; usa row, judge, unmeasured, repo, work,
# today_day, history, day_of e git_ro. Da resposta só saem número, SHA e data
# conferidos; nenhum texto dela é impresso.

# Do sinais.sh; o declare não muda o valor.
declare -g repo today_day history

E2E_RUNS='actions/workflows/e2e.yml/runs?branch=main&event=push&status=success&per_page=1'

# GET que falha em qualquer erro do gh. api segue as páginas das listas; os
# runs do e2e pedem um só, com api_one.
api() { # <caminho em repos/<repo>>
  gh api --paginate "repos/$repo/$1" 2> /dev/null
}

api_one() { # <caminho em repos/<repo>>
  gh api "repos/$repo/$1" 2> /dev/null
}

# Quantos e2e verdes na main no dia <AAAA-MM-DD>.
green_on() { # <dia>
  local out
  out="$(api_one "$E2E_RUNS&created=$1")" || return 1
  jq -e '.total_count | numbers' <<< "$out" 2> /dev/null
}

signal_e2e() {
  local limit='> 14 dias ou > 100 commits' out sha created day days commits
  if ! out="$(api_one "$E2E_RUNS")" ||
    ! out="$(jq -er '.workflow_runs | if length == 0 then "nenhum" else
      .[0] | "\(.head_sha) \(.created_at)" end' <<< "$out" 2> /dev/null)"; then
    unmeasured e2e-verde "$limit" 'a API não respondeu'
    return
  fi
  if [[ "$out" == nenhum ]]; then
    row e2e-verde 'nenhum e2e verde na main' "$limit" alerta
    return
  fi
  read -r sha created <<< "$out"
  if [[ ! "$sha" =~ ^[0-9a-f]{40}$ || ! "$created" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:]{8}Z$ ]] ||
    ! day="$(day_of "$created")"; then
    unmeasured e2e-verde "$limit" 'resposta inesperada da API'
    return
  fi
  if [[ -n "$history" ]] || ! commits="$(git_ro rev-list --count "$sha..HEAD" 2> /dev/null)"; then
    unmeasured e2e-verde "$limit" 'o commit do e2e não está na história local'
    return
  fi
  days=$((today_day - day))
  judge e2e-verde "$days dia(s), $commits commit(s)" "$limit" $((days > 14 || commits > 100))
}

# O PR espera se o head dele não tem um check e2e-wsl verde.
signal_pulls() {
  local limit='> 7 dias' out list sha created day age n=0 oldest=0 green
  if ! out="$(api 'pulls?state=open&per_page=100')" ||
    ! list="$(jq -r '.[] | "\(.head.sha) \(.created_at)"' <<< "$out" 2> /dev/null)"; then
    unmeasured pr-esperando-wsl "$limit" 'a API não respondeu'
    return
  fi
  while read -r sha created; do
    [[ -n "$sha" ]] || continue
    if [[ ! "$sha" =~ ^[0-9a-f]{40}$ ]] || ! day="$(day_of "$created")"; then
      unmeasured pr-esperando-wsl "$limit" 'resposta inesperada da API'
      return
    fi
    age=$((today_day - day))
    [[ "$age" -gt 7 ]] || continue
    if ! out="$(api "commits/$sha/check-runs?check_name=e2e-wsl&per_page=100")" ||
      ! green="$(jq -es '[.[].check_runs[] | select(.name == "e2e-wsl" and .conclusion == "success")]
        | length' <<< "$out" 2> /dev/null)"; then
      unmeasured pr-esperando-wsl "$limit" 'a API não respondeu'
      return
    fi
    [[ "$green" -eq 0 ]] || continue
    n=$((n + 1))
    [[ "$age" -le "$oldest" ]] || oldest=$age
  done <<< "$list"
  judge pr-esperando-wsl "$n PR(s), o mais antigo há $oldest dia(s)" "$limit" $((n > 0))
}

# Quem assina as issues que este processo abre: na CI, o GITHUB_TOKEN; fora
# dela, o dono do token do gh.
issue_author() {
  local login
  if [[ "${GITHUB_ACTIONS:-}" == true ]]; then
    printf '%s\n' 'github-actions[bot]'
    return 0
  fi
  login="$(gh api user 2> /dev/null | jq -er '.login | strings' 2> /dev/null)" && [[ -n "$login" ]] ||
    return 1
  printf '%s\n' "$login"
}

# Uma issue por alerta sem issue aberta, do mesmo autor, com o mesmo título,
# tenha ou não a etiqueta. Sem o autor ou a lista, não cria nada: poderia
# repetir. Nunca fecha nem edita.
open_issues() { # <linhas>
  local out author titles name value limit state title status=0
  local -a owner=()
  [[ ! "${GITHUB_REPOSITORY_OWNER:-}" =~ ^[A-Za-z0-9-]+$ ]] ||
    owner=(-f "assignees[]=$GITHUB_REPOSITORY_OWNER")
  if ! author="$(issue_author)" || ! out="$(api 'issues?state=open&per_page=100')" ||
    ! titles="$(jq -r --arg a "$author" '.[] | select(.user.login == $a and (has("pull_request") | not))
      | .title | gsub("[\n\r]"; " ")' <<< "$out" 2> /dev/null)"; then
    echo 'sinais: erro: não deu para listar as issues; nada foi aberto' >&2
    return 1
  fi
  while IFS=$'\t' read -r name value limit state; do
    [[ "$state" == alerta ]] || continue
    title="sinal: $name"
    [[ $'\n'"$titles"$'\n' != *$'\n'"$title"$'\n'* ]] || continue
    gh api "repos/$repo/issues" -f "title=$title" -f 'labels[]=sinal' "${owner[@]}" \
      -f "body=Sinal de alerta disparado (scripts/sinais.sh, ADR 0030, item 8).

- Sinal: $name
- Valor: $value
- Limite: $limit

Feche com uma decisão: revisão de desenho, corte ou justificativa." > /dev/null 2>&1 ||
      { printf 'sinais: erro: não deu para abrir a issue de %s\n' "$name" >&2; status=1; }
  done <<< "$1"
  return "$status"
}
