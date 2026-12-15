#!/usr/bin/env bash
# Testes de comportamento do R3 de scripts/check-governance.sh (desligar
# controle sem ADR novo, governance/controls.sh). Mesma fixture do
# check-governance_test.sh: repositório em mktemp -d, verificador de verdade.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$(dirname "$SCRIPT_DIR")/check-governance.sh"

# shellcheck source-path=SCRIPTDIR source=test-fixture.sh
source "$SCRIPT_DIR/test-fixture.sh"

# $1: edição do ci.yml (sed) que desliga um controle.
r3_workflow() {
  new_fixture
  sed -i "$1" "$REPO/.github/workflows/ci.yml"
  pr_commit
  sign operador
  run_gov
  expect 1 controle-desligado || return 1
  add_adr
  pr_commit
  sign operador
  run_gov
  expect 0
}

case_job_removido() { r3_workflow "/^  lint:/,\$d"; }
case_job_if_false() { r3_workflow "s/^  test:\$/  test:\n    if: \${{ false }}/"; }
case_job_continue_on_error() { r3_workflow "s/^  lint:\$/  lint:\n    continue-on-error: 'true'/"; }

case_nolint() {
  new_fixture
  w internal/app/app.go 'package app' '' 'func Run() {} //nolint:unused'
  pr_commit
  run_gov
  expect 1 controle-desligado || return 1
  add_adr
  pr_commit
  sign operador
  run_gov
  expect 0
}

# Só um ADR novo (status A, docs/adr/NNNN-*.md) libera o R3: mudar um ADR
# existente ou criar outro arquivo em docs/adr/ não basta.
case_adr_que_nao_libera() {
  local adr
  for adr in docs/adr/0001-inicial.md docs/adr/notas.md; do
    new_fixture
    sed -i "/^  lint:/,\$d" "$REPO/.github/workflows/ci.yml"
    w "$adr" '# texto novo'
    pr_commit
    sign operador
    run_gov
    expect 1 controle-desligado || return 1
  done
}

case_hook_apagado() {
  new_fixture
  git -C "$REPO" rm -q scripts/hooks/pre-push
  pr_commit
  sign operador
  run_gov
  expect 1 controle-desligado || return 1
  [[ "$OUT" == *"pre-push foi apagado"* ]]
}

case_hook_sem_execucao() {
  new_fixture
  chmod -x "$REPO/scripts/hooks/pre-push"
  pr_commit
  sign operador
  run_gov
  expect 1 controle-desligado
}

case_gate_perde_passo() {
  new_fixture
  w scripts/gate.sh '#!/usr/bin/env bash' 'set -euo pipefail' '  go test ./...' 'shellcheck x.sh'
  pr_commit
  sign operador
  run_gov
  expect 1 controle-desligado || return 1
  [[ "$OUT" == *"golangci-lint run"* ]] || return 1
  new_fixture
  w scripts/gate.sh '#!/usr/bin/env bash' 'set -euo pipefail' '  go test ./...' \
    '# lint' 'golangci-lint run' 'shellcheck x.sh'
  pr_commit
  sign operador
  run_gov
  expect 0
}

case_shellcheck_disable() {
  new_fixture
  w scripts/util.sh '#!/usr/bin/env bash' '# shellcheck disable=SC2086' 'echo util'
  pr_commit
  sign operador
  run_gov
  expect 1 controle-desligado || return 1
  # Citar a diretiva num texto ou no meio de um comentário não a cria.
  new_fixture
  w scripts/util.sh '#!/usr/bin/env bash' '# o R3 recusa "# shellcheck disable" novo' \
    "echo '# shellcheck disable=SC2086'"
  pr_commit
  sign operador
  run_gov
  expect 0
}

case_exclusao_golangci() {
  new_fixture
  sed -i 's/^        linters: \[dupl\]$/&\n      - path: novo.go\n        linters: [errcheck]/' \
    "$REPO/.golangci.yml"
  pr_commit
  sign operador
  run_gov
  expect 1 controle-desligado || return 1
  new_fixture
  sed -i 's/^  enable: \[gofmt\]$/  enable: [gofmt, goimports]/' "$REPO/.golangci.yml"
  pr_commit
  sign operador
  run_gov
  expect 0
}

case_job_removido; report "R3 job removido" $?
case_job_if_false; report "R3 job com if: false" $?
case_job_continue_on_error; report "R3 job com continue-on-error" $?
case_nolint; report "R3 //nolint novo" $?
case_adr_que_nao_libera; report "R3 ADR alterado ou fora do padrão não libera" $?
case_hook_apagado; report "R3 hook apagado" $?
case_hook_sem_execucao; report "R3 hook sem bit de execução" $?
case_gate_perde_passo; report "R3 passo removido do gate.sh" $?
case_shellcheck_disable; report "R3 shellcheck disable novo" $?
case_exclusao_golangci; report "R3 exclusão nova no .golangci.yml" $?

finish
