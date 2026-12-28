#!/usr/bin/env bash
# Sinais do scripts/sinais.sh que saem do git (ADR 0030, item 8): um caso
# logo abaixo e um no limite de cada um, com datas fixas.
set -uo pipefail

# shellcheck source=/dev/null # repositório de teste dos sinais
source "$(dirname -- "${BASH_SOURCE[0]}")/sinais_testlib.sh"

repeat() { # <quantas vezes> <comando...>
  local i n=$1
  shift
  for ((i = 0; i < n; i++)); do "$@"; done
}

case_fix() {
  new_repo
  commit 30 'fix: fora da janela' a
  commit 29 'fix(x)!: um' b
  commit 3 'fix: dois' c
  commit 2 'fixup: não conta' d
  commit 2 'feat: a' e
  commit 1 'feat: b' f
  check fix-30d ok '2 de 5' || return 1
  commit 1 'fix(y): três' g
  commit 0 'fix: quatro' h
  check fix-30d alerta '4 de 7' && expect_code 1
}

# O merge não entra na conta; os commits da branch entram.
case_fix_merge() {
  new_repo
  commit 9 'feat: a' a
  branch t
  commit 5 'fix: um' b
  commit 4 'feat: b' c
  commit 4 'feat: c' d
  commit 4 'docs: d' e
  merge 1 t
  check fix-30d ok '1 de 5'
}

# Cada arquivo de <nome...> corrigido três vezes nos últimos sete dias.
fix_thrice() { # <arquivo...>
  local f
  for f in "$@"; do
    commit 6 'fix: a' "$f"
    commit 3 'fix: b' "$f"
    commit 0 'fix: c' "$f"
  done
}

case_arquivo() {
  new_repo
  fix_thrice a b c d
  commit 7 'fix: fora' e
  commit 1 'fix: b' e
  commit 0 'fix: c' e
  commit 1 'feat: a' f
  commit 1 'feat: b' f
  commit 1 'feat: c' f
  check arquivo-corrigido-3x ok '4 arquivo(s)' || return 1
  fix_thrice 'g com espaço'
  check arquivo-corrigido-3x alerta '5 arquivo(s)'
}

lines() { # <n> <caminho>
  mkdir -p -- "$REPO/$(dirname -- "$2")"
  seq "$1" > "$REPO/$2"
  "${GIT[@]}" -C "$REPO" add -- "$2"
}

case_crescimento() {
  new_repo
  lines 9000 velho
  commit 7 'feat: antes da janela'
  lines 5000 novo
  commit 6 'feat: a'
  check crescimento ok '5000 linhas' || return 1
  lines 5001 novo
  commit 0 'feat: b'
  check crescimento alerta '5001 linhas'
}

# Trabalho antigo numa branch cresce a main na semana do merge, e o que se
# apaga desconta.
case_crescimento_merge() {
  new_repo
  lines 100 sai
  commit 30 'feat: a'
  branch t
  lines 5101 novo
  commit 20 'feat: b'
  merge 1 t
  check crescimento alerta '5101 linhas' || return 1
  "${GIT[@]}" -C "$REPO" rm -q sai
  commit 0 'refactor: c'
  check crescimento alerta '5001 linhas'
}

case_nucleo() {
  new_repo
  lines 15000 internal/a/a.go
  lines 50 internal/a/a_test.go
  lines 50 internal/testkit/t.go
  lines 50 cmd/x/main.go
  commit 40 'feat: núcleo'
  check crescimento ok 'núcleo 15000' || return 1
  lines 15001 internal/a/a.go
  commit 40 'feat: mais uma'
  check crescimento alerta 'núcleo 15001'
}

case_docs() {
  new_repo
  commit 30 'docs: fora' docs/x
  commit 29 'docs: a' docs/x
  commit 2 'docs: b' .ai/y README.md
  commit 2 'feat: c' a.go docs/z
  commit 1 'feat: d' b
  check commits-so-docs ok '2 de 4' || return 1
  commit 0 'docs: e' internal/a/LEIA.md
  check commits-so-docs alerta '3 de 5'
}

case_dia() {
  new_repo
  repeat 30 commit 2 'feat: a'
  check commits-num-dia ok '30' || return 1
  [[ "$(< "$GH/log")" != *created=* ]] || return 1
  commit 2 'feat: a'
  check commits-num-dia alerta '31' || return 1
  echo '{"total_count":1,"workflow_runs":[{}]}' > "$GH/dia.$(date -u -d "$TODAY - 2 days" +%F)"
  check commits-num-dia ok '31' || return 1
  : > "$GH/falha.day"
  check commits-num-dia 'não medido' && expect_code 2
}

# Dia fora dos últimos sete não conta.
case_dia_janela() {
  new_repo
  repeat 31 commit 7 'feat: a'
  check commits-num-dia ok
}

delivery() { # <n> <tipo> <id>
  commit "$1" "$2: x"$'\n\n'"Entrega: $3"
}

case_custo() {
  new_repo
  delivery 30 fix D15
  delivery 5 feat D15
  delivery 4 fix D15
  delivery 3 fix avulso
  delivery 3 fix avulso
  check custo-por-entrega ok '0 entrega' || return 1
  delivery 2 fix D15
  check custo-por-entrega alerta 'D15'
}

# Sem o trailer na maioria, não se mede; com metade, mede.
case_custo_sem_trailer() {
  new_repo
  delivery 5 feat D15
  bare 4 'fix: sem'
  check custo-por-entrega ok || return 1
  bare 3 'fix: sem' a
  check custo-por-entrega 'não medido' 'sem o trailer' || return 1
  expect_code 2
}

# Id fora de D<n> e avulso é commit sem entrega e não aparece na saída.
case_custo_hostil() {
  new_repo
  delivery 2 fix '@alguem [x](y)'
  check custo-por-entrega 'não medido' || return 1
  [[ "$OUT" != *alguem* ]]
}

case_raso() {
  new_repo
  commit 1 'feat: a'
  "${GIT[@]}" clone -q --depth 1 "file://$REPO" "$WORK/raso"
  cp -R "$REPO/scripts/." "$WORK/raso/scripts/"
  REPO="$WORK/raso"
  run
  expect_row fix-30d 'não medido' raso && expect_row crescimento 'não medido' raso &&
    expect_row custo-por-entrega 'não medido' raso && expect_code 2
}

run_case case_fix "commits fix: 40% é ok, acima é alerta, e a janela é de 30 dias"
run_case case_fix_merge "commits fix: merge não conta"
run_case case_arquivo "arquivo corrigido 3x em 7 dias: 4 é ok, 5 é alerta"
run_case case_crescimento "crescimento: 5000 linhas na semana é ok, 5001 é alerta"
run_case case_crescimento_merge "crescimento: conta no dia em que entra na main, líquido"
run_case case_nucleo "crescimento: núcleo de 15000 é ok, 15001 é alerta"
run_case case_docs "commits só de docs: 50% é ok, acima é alerta"
run_case case_dia "commits num dia: 30 é ok; 31 sem e2e verde no dia é alerta"
run_case case_dia_janela "commits num dia: só os últimos 7 dias"
run_case case_custo "custo por entrega: fix igual a feat é ok, maior é alerta"
run_case case_custo_sem_trailer "custo por entrega: maioria sem trailer não é medida"
run_case case_custo_hostil "custo por entrega: id hostil não entra"
run_case case_raso "clone raso não é medido"
finish
