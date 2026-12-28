#!/usr/bin/env bash
# Sinais do scripts/sinais.sh que chamam o check-governance.sh e o
# check-shell-lints.sh (ADR 0030, item 8).
set -uo pipefail

# shellcheck source=/dev/null # repositório de teste dos sinais
source "$(dirname -- "${BASH_SOURCE[0]}")/sinais_testlib.sh"

case_estrutura() {
  new_repo
  commit 2 'feat: a' internal/domain/a.go docs/adr/0001-a.md
  check estrutura-sem-adr ok '0 ' || return 1
  commit 1 'feat: b' internal/domain/b.go
  check estrutura-sem-adr alerta '1 ' && expect_code 1
}

# A conta é pelo que cada entrada na main traz: ADR em commit separado da
# mesma branch vale; ADR de outro merge não vale.
case_estrutura_merge() {
  new_repo
  branch t
  commit 3 'docs: adr' docs/adr/0001-a.md
  commit 3 'feat: a' internal/domain/a.go
  merge 2 t
  check estrutura-sem-adr ok || return 1
  branch u
  commit 1 'feat: b' internal/domain/b.go
  merge 1 u
  check estrutura-sem-adr alerta '1 '
}

case_estrutura_sem_verificador() {
  new_repo
  rm "$REPO/scripts/governance/paths.sh"
  commit 1 'feat: b' b
  check estrutura-sem-adr 'não medido' check-governance && expect_code 2
}

# 30 dias com hoje: a entrada de 29 dias conta, a de 30 não.
case_estrutura_janela() {
  new_repo
  commit 30 'feat: a' internal/domain/a.go
  check estrutura-sem-adr ok || return 1
  commit 29 'feat: b' internal/domain/b.go
  check estrutura-sem-adr alerta '1 '
}

# <n> testes de shell no total, um deles estático.
static_tests() { # <n>
  local i
  for ((i = 2; i < $1; i++)); do
    printf '#!/usr/bin/env bash\nexit 0\n' > "$REPO/scripts/t${i}_test.sh"
  done
  # O grep num script é o que o L-TXT acusa; o texto é montado aqui para este
  # arquivo não ter o padrão que ele testa.
  printf '#!/usr/bin/env bash\n%s -c x alvo.sh\n' grep > "$REPO/scripts/s_test.sh"
  "${GIT[@]}" -C "$REPO" add "$REPO"/scripts/*_test.sh
  commit 40 'test: t'
}

case_estaticos() {
  new_repo
  static_tests 20
  check testes-estaticos-shell ok '1 de 20' || return 1
  "${GIT[@]}" -C "$REPO" rm -q scripts/t2_test.sh
  commit 40 'test: menos um'
  check testes-estaticos-shell alerta '1 de 19'
}

# Teste em Go não é medido nem entra na conta.
case_estaticos_go() {
  new_repo
  static_tests 19
  commit 40 'test: go' internal/a/a_test.go
  check testes-estaticos-shell alerta '1 de 19'
}

case_estaticos_sem_verificador() {
  new_repo
  rm "$REPO/scripts/shell-lints/rules.awk"
  check testes-estaticos-shell 'não medido' check-shell-lints && expect_code 2
}

run_case case_estrutura "estrutura sem ADR: nenhuma é ok, uma é alerta"
run_case case_estrutura_janela "estrutura sem ADR: a janela é de 30 dias"
run_case case_estrutura_merge "estrutura sem ADR: a conta é por entrada na main"
run_case case_estrutura_sem_verificador "estrutura sem ADR: verificador que sai 2 não é medido"
run_case case_estaticos "testes estáticos: 5% é ok, acima é alerta"
run_case case_estaticos_go "testes estáticos: o Go não entra na conta"
run_case case_estaticos_sem_verificador "testes estáticos: verificador que sai 2 não é medido"
finish
