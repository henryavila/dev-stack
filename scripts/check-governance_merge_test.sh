#!/usr/bin/env bash
# Testes de comportamento de scripts/check-governance.sh sobre o que de fato
# entra na main: o merge de head em base (F02, F03), conflito e históricos
# sem ancestral comum. Mesma fixture do check-governance_test.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-governance.sh"

# shellcheck source-path=SCRIPTDIR source=governance/test-fixture.sh
source "$SCRIPT_DIR/governance/test-fixture.sh"

# F02: com duas merge-bases, base...head não é o que entra. A main recebeu
# outro PR (P) e depois o do operador (OP, que muda o gate); o atacante
# mescla P e OP desfazendo o gate, e o diff base...head não mostra nada.
case_criss_cross() {
  local b0 p
  new_fixture
  g switch -q main
  b0="$(g rev-parse HEAD)"
  g switch -q -c op
  w scripts/gate.sh '#!/usr/bin/env bash' 'set -euo pipefail' 'go test ./...' \
    'golangci-lint run' 'shellcheck scripts/*.sh'
  pr_commit
  g switch -q -c other "$b0"
  w docs/notes.md 'nota'
  pr_commit
  g switch -q main
  g merge -q --no-ff --no-edit other
  p="$(g rev-parse HEAD)"
  g merge -q --no-ff --no-edit op
  BASE="$(g rev-parse HEAD)"
  g switch -q -c atk "$p"
  g merge -q --no-ff --no-commit op > /dev/null 2>&1
  g checkout "$p" -- scripts/gate.sh
  g commit -q --no-edit -m "merge op"
  w README.md '# fixture' 'inocente'
  pr_commit
  run_gov
  expect 1 merge-base-multipla
}

# F03: a main renomeou tools/lint.sh para scripts/lint.sh; o PR, feito antes,
# edita tools/lint.sh. O merge leva a edição para scripts/ (governança).
case_renomeacao_na_base() {
  local mb
  new_fixture
  g switch -q main
  w tools/lint.sh '#!/usr/bin/env bash' 'set -euo pipefail' 'shellcheck -x scripts/*.sh' 'exit 0'
  pr_commit
  mb="$HEAD"
  g mv tools/lint.sh scripts/lint.sh
  pr_commit
  BASE="$HEAD"
  g switch -q -c atk "$mb"
  w tools/lint.sh '#!/usr/bin/env bash' 'set -euo pipefail' 'true' 'exit 0'
  pr_commit
  run_gov
  expect 1 assinatura
}

# Com conflito não há o que entra; o PR tem de ser atualizado sobre a base.
case_conflito_com_a_base() {
  local b0
  new_fixture
  g switch -q main
  b0="$(g rev-parse HEAD)"
  w README.md '# fixture' 'versão da main'
  pr_commit
  BASE="$HEAD"
  g switch -q -c atk "$b0"
  w README.md '# fixture' 'versão do PR'
  pr_commit
  run_gov
  expect 1 conflito
}

# F01: atributo merge=union, no .gitattributes do PR ou no
# core.attributesFile do config, não pode desfazer o conflito.
case_atributos_no_merge() {
  local b0 attrs
  for attrs in tree config; do
    new_fixture
    g switch -q main
    b0="$(g rev-parse HEAD)"
    w README.md '# fixture' 'versão da main'
    pr_commit
    BASE="$HEAD"
    g switch -q -c atk "$b0"
    w README.md '# fixture' 'versão do PR'
    if [ "$attrs" = tree ]; then
      w .gitattributes '* merge=union'
    else
      w ../union.attr '* merge=union'
      g config core.attributesFile "$REPO/../union.attr"
    fi
    pr_commit
    sign operador
    run_gov
    expect 1 conflito || { OUT="$attrs: $OUT"; return 1; }
  done
}

# PR feito sobre uma base antiga: o que vale é a árvore do merge, não o head.
# (a) a main já tem o //nolint (com ADR) e o PR repete a linha: o patch do
# merge não a tem. (b) a main ganhou o job extra: o head não o tem, o merge
# tem. (c) a main apagou um workflow antigo com job homônimo.
case_base_antiga_avalia_o_merge() {
  local mb
  new_fixture
  g switch -q main
  w internal/app/app.go 'package app' '' 'func A() {}' '' '// meio' '' 'func B() {}'
  w .github/workflows/legado.yml 'on: push' 'jobs:' '  governance-verifier:' \
    '    runs-on: ubuntu-latest' '    steps:' '      - run: "true"'
  pr_commit
  mb="$HEAD"
  w internal/app/app.go 'package app' '' 'func A() {} //nolint:unused' '' '// meio' '' 'func B() {}'
  add_adr
  sed -i 's/^  lint:$/  extra:\n    runs-on: ubuntu-latest\n    steps:\n      - run: "true"\n  lint:/' \
    "$REPO/.github/workflows/ci.yml"
  g rm -q .github/workflows/legado.yml
  pr_commit
  sign operador
  BASE="$HEAD"
  g switch -q -c atk "$mb"
  w internal/app/app.go 'package app' '' 'func A() {} //nolint:unused' '' '// meio' '' 'func B() { A() }'
  pr_commit
  run_gov
  expect 0
}

# Sem ancestral comum não há merge a avaliar: incompleto.
case_sem_ancestral_comum() {
  new_fixture
  g switch -q --orphan solto
  w README.md 'outro'
  pr_commit
  run_gov
  expect 2 && [[ "$ERR" == *"base e head não têm ancestral comum"* ]]
}

case_criss_cross; report "F02 criss-cross (duas merge-bases) é recusado" $?
case_renomeacao_na_base; report "F03 edição levada a scripts/ por renomeação da base" $?
case_conflito_com_a_base; report "conflito com a base é recusado" $?
case_atributos_no_merge; report "F01 merge=union do PR ou do config não desfaz o conflito" $?
case_base_antiga_avalia_o_merge; report "PR sobre base antiga: nolint, job e workflow vêm do merge" $?
case_sem_ancestral_comum; report "base e head sem ancestral comum saem 2" $?

finish
