#!/usr/bin/env bash
# Testes do R3 de scripts/check-governance.sh sobre o que muda como os passos
# de um workflow rodam (ADR 0017, D05-95): shell:, defaults:, BASH_ENV e a
# chave YAML que a tabela não lê por texto. Mesma fixture do
# check-governance_test.sh: repositório em mktemp -d, verificador de verdade.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-governance.sh"

# shellcheck source-path=SCRIPTDIR source=governance/test-fixture.sh
source "$SCRIPT_DIR/governance/test-fixture.sh"

# D05-95: shell: e defaults: novos ou alterados em workflow pedem ADR novo;
# um shell: que já está na base e não muda não conta.
case_shell_e_defaults() {
  local ed
  for ed in 's/^jobs:$/defaults:\n  run:\n    shell: true {0}\njobs:/' \
    's/^jobs:$/defaults:\n  run:\n    working-directory: tmp\njobs:/' \
    's/^  test:$/  test:\n    defaults:\n      run:\n        shell: true {0}/' \
    's/^      - run: bash scripts\/gate.sh$/&\n        shell: bash/' \
    's/^      - run: echo lint$/      - {run: echo lint, shell: bash}/'; do
    r3_workflow "$ed" || { OUT="$ed: $OUT"; return 1; }
  done
  new_fixture
  g switch -q main
  sed -i 's/^      - run: echo lint$/&\n        shell: bash/' "$REPO/.github/workflows/ci.yml"
  g commit -q -am 'shell na base'
  BASE="$(g rev-parse HEAD)"
  g switch -q -C pr
  sed -i 's/^      - run: echo lint$/      - run: echo lint2/' "$REPO/.github/workflows/ci.yml"
  pr_commit
  sign operador
  run_gov
  expect 0
}

# Chave que a tabela não lê por texto (escape em aspas duplas, tag, chave
# explícita, âncora, alias, merge): o R3 recusa como yaml-nao-suportado, no
# topo, no job e no passo, também como item "- " e em fluxo.
case_chave_yaml_disfarcada() {
  local ed
  for ed in 's/^jobs:$/"\\x64efaults":\n  run:\n    working-directory: tmp\njobs:/' \
    's/^jobs:$/!!str defaults:\n  run:\n    working-directory: tmp\njobs:/' \
    's/^jobs:$/? defaults\n:\n  run:\n    working-directory: tmp\njobs:/' \
    's/^  test:$/&\n    "\\x69f": false/' 's/^  test:$/&\n    !!str if: false/' \
    's/^  test:$/&\n    ? if\n    : false/' \
    's/^      - run: bash scripts\/gate.sh$/&\n        "\\x73hell": "true {0}"/' \
    's/^      - run: bash scripts\/gate.sh$/&\n        !!str shell: "true {0}"/' \
    's/^      - run: bash scripts\/gate.sh$/&\n        ?\n          shell\n        : "true {0}"/' \
    's/^      - run: echo lint$/      - !str continue-on-error: true\n        run: echo lint/' \
    's/^      - run: echo lint$/      - {run: echo lint, "\\x69f": false}/' \
    's/^      - run: echo lint$/      - {run: echo lint, ? if : false}/' \
    's/^      - run: echo lint$/&\n        \&s shell: "true {0}"/' \
    's/^      - run: echo lint$/&\n        *k : "true {0}"/' 's/^      - run: echo lint$/&\n        <<: *d/'; do
    new_fixture
    sed -i "$ed" "$REPO/.github/workflows/ci.yml"
    pr_commit
    sign operador
    run_gov
    expect 1 yaml-nao-suportado && [[ "$OUT" == *"o R3 não lê essa forma de YAML"* ]] ||
      { OUT="$ed: $OUT"; return 1; }
  done
  # ${{ !x }} e "C:\x" num valor não são chave.
  new_fixture
  sed -i "s/^      - run: echo lint\$/&\n        env:\n          A: \${{ !github.event.x }}\n          B: \"C:\\\\x\"/" \
    "$REPO/.github/workflows/ci.yml"
  pr_commit
  sign operador
  run_gov
  expect 0
}

# F12: TAB em linha nova de workflow falha fechado (as regexes só aceitam
# espaço), também depois da chave e depois de "- ".
case_tab_em_workflow() {
  local ed
  for ed in "s/^      - run: bash scripts\/gate.sh\$/&\n        shell\t: \"true {0}\"/" \
    "s/^      - run: echo lint\$/      -\tshell: \"true {0}\"\n        run: echo lint/" \
    "s/^jobs:\$/defaults:\n  run:\n    working-directory:\ttmp\njobs:/"; do
    new_fixture
    sed -i "$ed" "$REPO/.github/workflows/ci.yml"
    pr_commit
    sign operador
    run_gov
    expect 1 yaml-nao-suportado && [[ "$OUT" == *"ganha TAB"* ]] || { OUT="$ed: $OUT"; return 1; }
  done
}

# Os workflows reais, inteiros como linhas novas, não têm chave disfarçada.
case_workflows_reais_sem_chave_disfarcada() {
  local wf
  new_fixture
  for wf in ci.yml governance.yml; do
    cp "$SCRIPT_DIR/../.github/workflows/$wf" "$REPO/.github/workflows/novo-$wf"
  done
  pr_commit
  sign operador
  run_gov
  ! has_reason yaml-nao-suportado
}

# D05-95: BASH_ENV e ENV (com caixa, palavra inteira) em linha nova de
# workflow são controle; env:, GITHUB_ENV e ENVIRONMENT não.
case_bash_env() {
  local ed
  for ed in 's/^jobs:$/env:\n  BASH_ENV: .github\/x.sh\njobs:/' \
    's/^      - run: echo lint$/&\n        env: {ENV: x.sh}/' \
    "s/^      - run: echo lint\$/      - run: echo BASH_ENV=x.sh >> \"\$GITHUB_ENV\"/"; do
    r3_workflow "$ed" || { OUT="$ed: $OUT"; return 1; }
  done
  new_fixture
  sed -i "s/^      - run: echo lint\$/&\n        env:\n          ENVIRONMENT: x\n      - run: echo A=1 >> \"\$GITHUB_ENV\"/" \
    "$REPO/.github/workflows/ci.yml"
  pr_commit
  sign operador
  run_gov
  expect 0
}

case_shell_e_defaults; report "D05-95 shell: e defaults: novos em workflow pedem ADR" $?
case_chave_yaml_disfarcada; report "D05-95 chave com escape, tag, ?, âncora, alias ou merge falha fechado" $?
case_tab_em_workflow; report "F12 TAB em linha nova de workflow falha fechado" $?
case_workflows_reais_sem_chave_disfarcada; report "D05-95 os workflows reais não têm chave disfarçada" $?
case_bash_env; report "D05-95 BASH_ENV e ENV novos em workflow pedem ADR" $?

finish
