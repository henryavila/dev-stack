#!/usr/bin/env bash
# Sinais do scripts/sinais.sh que saem da API, as issues, a saída e os
# códigos (ADR 0030, item 8). Só o gh falso; nenhuma issue de verdade.
set -uo pipefail

# shellcheck source=/dev/null # repositório de teste dos sinais
source "$(dirname -- "${BASH_SOURCE[0]}")/sinais_testlib.sh"

WORKFLOW="$SCRIPT_DIR/../.github/workflows/sinais.yml"

case_tudo_ok() {
  new_repo
  run
  local rows
  mapfile -t rows <<< "$OUT"
  [[ "${#rows[@]}" -eq 10 && "$OUT" != *alerta* && "$OUT" != *'não medido'* ]] || { show_failure; return 1; }
  [[ ! -e "$GH/criadas" ]] && expect_code 0
}

case_e2e_dias() {
  new_repo
  green "$(head_sha)" 14
  check e2e-verde ok '14 dia' || return 1
  green "$(head_sha)" 15
  check e2e-verde alerta '15 dia' && expect_code 1
}

case_e2e_commits() {
  local i base
  new_repo
  base="$(head_sha)"
  green "$base" 1
  for ((i = 0; i < 100; i++)); do commit 40 'feat: a'; done
  check e2e-verde ok '100 commit' || return 1
  commit 40 'feat: a'
  check e2e-verde alerta '101 commit'
}

case_e2e_sem_resposta() {
  new_repo
  echo '{"total_count":0,"workflow_runs":[]}' > "$GH/runs.json"
  check e2e-verde alerta nenhum || return 1
  green "$(printf '%040d' 1)" 1
  check e2e-verde 'não medido' || return 1
  : > "$GH/falha.runs"
  check e2e-verde 'não medido' API && expect_code 2
}

pull() { # <dias> <sha>
  jq -n --arg d "$(ago "$1")" --arg s "$2" \
    '[{number: 1, title: "@alguem $(x)", created_at: $d, head: {sha: $s}}]' > "$GH/pulls.json"
}

case_pr() {
  local sha
  new_repo
  sha="$(head_sha)"
  pull 7 "$sha"
  check pr-esperando-wsl ok '0 PR' || return 1
  pull 8 "$sha"
  check pr-esperando-wsl alerta '1 PR' || return 1
  echo '{"check_runs":[{"name":"e2e-wsl","conclusion":"failure"}]}' > "$GH/checks.$sha"
  check pr-esperando-wsl alerta || return 1
  echo '{"check_runs":[{"name":"e2e-wsl","conclusion":"success"}]}' > "$GH/checks.$sha"
  check pr-esperando-wsl ok '0 PR'
}

case_pr_erro() {
  new_repo
  pull 9 "$(head_sha)"
  : > "$GH/falha.checks"
  check pr-esperando-wsl 'não medido' API || return 1
  : > "$GH/falha.pulls"
  check pr-esperando-wsl 'não medido' API && expect_code 2
}

created() {
  local all
  all="$(< "$GH/criadas")" || return 1
  [[ "$all" == *"$1"* ]]
}

case_abre() {
  new_repo
  green "$(head_sha)" 20
  run
  [[ ! -e "$GH/criadas" ]] || return 1
  run --abrir
  expect_code 1 || return 1
  local want
  for want in 'title=sinal: e2e-verde' 'labels[]=sinal' 'assignees[]=dono' 'body=' '20 dia'; do
    created "$want" || { show_failure; return 1; }
  done
  [[ "$(grep -c '^title=' "$GH/criadas")" -eq 1 ]]
}

case_ja_aberta() {
  new_repo
  green "$(head_sha)" 20
  echo '[{"title":"sinal: e2e-verde","number":3}]' > "$GH/issues.json"
  run --abrir
  [[ ! -e "$GH/criadas" ]] && expect_code 1 || return 1
  echo '[{"title":"sinal: e2e-verde antigo","number":3}]' > "$GH/issues.json"
  run --abrir
  created 'title=sinal: e2e-verde'
}

case_abre_erro() {
  new_repo
  green "$(head_sha)" 20
  : > "$GH/falha.issues"
  run --abrir
  [[ ! -e "$GH/criadas" ]] && expect_code 2 || return 1
  rm "$GH/falha.issues"
  : > "$GH/falha.create"
  run --abrir
  expect_code 2
}

# Alerta junto de não medido: abre a issue e sai 2.
case_alerta_e_nao_medido() {
  new_repo
  green "$(head_sha)" 20
  : > "$GH/falha.pulls"
  run --abrir
  created 'title=sinal: e2e-verde' && expect_code 2
}

# Título de commit, nome de arquivo e e-mail do autor não saem em lugar
# nenhum nem viram comando.
case_hostil() {
  local f i hostile=$'$(touch PWNED) @alguem [x](y) `id`'
  new_repo
  for i in 1 2 3; do
    for f in "$hostile" b c d e; do
      commit 1 $'fix: @alguem [clique](http://x) $(touch PWNED) <b>' "$f"
    done
  done
  run --abrir
  expect_row arquivo-corrigido-3x alerta || return 1
  local all
  all="$OUT$ERR$(< "$GH/criadas")" || return 1
  [[ "$all" != *alguem* && "$all" != *PWNED* && "$all" != *autor-secreto* && "$all" != *"$WORK"* ]] ||
    { show_failure; return 1; }
  [[ -z "$(find "$WORK" -name PWNED)" ]]
}

case_json() {
  new_repo
  green "$(head_sha)" 20
  : > "$GH/falha.pulls"
  run --json
  expect_code 2 || return 1
  jq -e '.schema == 1 and .exit == 2 and (.items | length) == 10
    and (.items[] | select(.id == "sinal/e2e-verde") | .state) == "fail"
    and (.items[] | select(.id == "sinal/pr-esperando-wsl") | .state) == "unverified"
    and (.items[] | select(.id == "sinal/fix-30d") | .state) == "ok"' <<< "$OUT" > /dev/null ||
    { show_failure; return 1; }
}

case_uso() {
  new_repo
  run --outra
  expect_code 2 || return 1
  run --hoje 31/03/2026
  expect_code 2 || return 1
  run --help
  expect_code 0 && [[ "$OUT" == *fix-30d*merge* && "$OUT" == *crescimento* ]]
}

# O workflow: segunda e manual, issues: write, sem if:.
case_workflow() {
  local text
  text="$(< "$WORKFLOW")" || return 1
  [[ "$text" == *"cron: '0 12 * * 1'"* && "$text" == *workflow_dispatch:* &&
    "$text" == *'issues: write'* && "$text" == *'fetch-depth: 0'* &&
    "$text" == *'bash scripts/sinais.sh --abrir'* ]] || return 1
  [[ ! "$text" =~ (^|$'\n')[[:space:]]*(-[[:space:]]+)?if: ]]
}

run_case case_tudo_ok "dez linhas, todas ok, código 0 e nada criado"
run_case case_e2e_dias "último e2e verde: 14 dias é ok, 15 é alerta"
run_case case_e2e_commits "último e2e verde: 100 commits é ok, 101 é alerta"
run_case case_e2e_sem_resposta "último e2e verde: nenhum é alerta; erro da API não é medido"
run_case case_pr "PR esperando o e2e WSL: 7 dias é ok, 8 é alerta"
run_case case_pr_erro "PR esperando: erro da API não é medido"
run_case case_abre "--abrir cria a issue que falta; sem ele, nada"
run_case case_ja_aberta "--abrir não repete issue aberta com o mesmo título"
run_case case_abre_erro "--abrir: erro ao listar ou criar sai 2"
run_case case_alerta_e_nao_medido "não medido vence alerta no código"
run_case case_hostil "texto de commit, arquivo e e-mail não saem"
run_case case_json "--json traz o schema 1"
run_case case_uso "uso errado sai 2 e a ajuda diz o que conta"
run_case case_workflow "sinais.yml: segunda, manual, issues: write, sem if"
finish
