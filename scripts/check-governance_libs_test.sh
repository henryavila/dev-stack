#!/usr/bin/env bash
# Testes de scripts/check-governance.sh sem os auxiliares de
# scripts/governance/ (ADR 0021, D05-26) e com a lista do D05-07 mexida: uma
# cópia do verificador e da pasta em mktemp -d, mutilada caso a caso, roda
# sobre a mesma fixture do check-governance_test.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# shellcheck source-path=SCRIPTDIR source=governance/test-fixture.sh
source "$SCRIPT_DIR/governance/test-fixture.sh"

CHECK=""
GOV=""

# Cópia nova do verificador; CHECK aponta para ela e GOV para a pasta.
copy_verifier() {
  local d
  d="$(new_tmp)/scripts"
  mkdir -p "$d"
  cp "$SCRIPT_DIR/check-governance.sh" "$d/"
  cp -R "$SCRIPT_DIR/governance" "$SCRIPT_DIR/shell" "$d/"
  CHECK="$d/check-governance.sh" GOV="$d/governance"
}

# PR comum (README) sobre a fixture, pela cópia: 2, nada no stdout e a
# mensagem $1 no stderr.
expect_incomplete() {
  new_fixture
  w README.md '# fixture' 'mudou'
  pr_commit
  run_gov
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"$1"*"nada foi verificado"* ]]
}

case_copia_intacta() {
  copy_verifier
  new_fixture
  w README.md '# fixture' 'mudou'
  pr_commit
  run_gov
  expect 0
}

case_auxiliar_ausente() {
  local f
  for f in paths.sh controls.sh names.sh gate-steps.awk name-values.awk disabling-lines.tsv \
    shellcheck-allowed.txt; do
    copy_verifier
    rm "$GOV/$f"
    expect_incomplete "auxiliar ausente, ilegível ou não é arquivo regular: scripts/governance/$f" ||
      { OUT="$f: $OUT"; return 1; }
  done
  # O shell_shebang é o do gate.sh, em scripts/shell/.
  copy_verifier
  rm "$GOV/../shell/shebang.sh"
  expect_incomplete "auxiliar ausente, ilegível ou não é arquivo regular: scripts/shell/shebang.sh"
}

# O shell/shebang.sh ilegível, como link ou como pasta também sai 2.
case_shebang_nao_regular() {
  local m msg="ilegível ou não é arquivo regular: scripts/shell/shebang.sh"
  for m in ilegivel link pasta; do
    copy_verifier
    case "$m" in
      ilegivel) chmod 000 "$GOV/../shell/shebang.sh" ;;
      link)
        rm "$GOV/../shell/shebang.sh"
        ln -s "$SCRIPT_DIR/shell/shebang.sh" "$GOV/../shell/shebang.sh"
        ;;
      pasta)
        rm "$GOV/../shell/shebang.sh"
        mkdir "$GOV/../shell/shebang.sh"
        ;;
    esac
    expect_incomplete "$msg" || { OUT="$m: $OUT"; return 1; }
  done
}

case_auxiliar_nao_regular() {
  copy_verifier
  rm "$GOV/controls.sh"
  mkdir "$GOV/controls.sh"
  expect_incomplete "não é arquivo regular: scripts/governance/controls.sh" || return 1
  copy_verifier
  rm "$GOV/paths.sh"
  ln -s "$SCRIPT_DIR/governance/paths.sh" "$GOV/paths.sh"
  expect_incomplete "não é arquivo regular: scripts/governance/paths.sh" || return 1
  # F11: sem leitura, o auxiliar conta como ausente (o source e o awk não o
  # leriam).
  copy_verifier
  chmod 000 "$GOV/names.sh"
  expect_incomplete "ilegível ou não é arquivo regular: scripts/governance/names.sh"
}

case_biblioteca_nao_carrega() {
  copy_verifier
  printf '%s\n' 'quebrada() {' >> "$GOV/controls.sh"
  expect_incomplete "a biblioteca scripts/governance/controls.sh não carrega" || return 1
  copy_verifier
  printf '%s\n' 'return 3' > "$GOV/paths.sh"
  expect_incomplete "a biblioteca scripts/governance/paths.sh não carrega" || return 1
  copy_verifier
  printf '%s\n' '# vazia' > "$GOV/controls.sh"
  expect_incomplete "não definem rule_controls" || return 1
  copy_verifier
  printf '%s\n' '# vazia' > "$GOV/../shell/shebang.sh"
  expect_incomplete "não definem shell_shebang"
}

# F5: regex da tabela que o grep não compila sai 2, nunca vira "não casa".
case_regex_ilegivel() {
  copy_verifier
  printf 'workflow\t(\tregex quebrada\n' >> "$GOV/disabling-lines.tsv"
  new_fixture
  sed -i 's/^      - run: echo lint$/      - run: echo lint2/' "$REPO/.github/workflows/ci.yml"
  pr_commit
  run_gov
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"regex que o grep não lê"* ]] || return 1
  copy_verifier
  printf 'workflow\tlint2\tx\t(\n' >> "$GOV/disabling-lines.tsv"
  run_gov
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"regex que o grep não lê"* ]]
}

# D05-07: a lista é da main; linha que não é um código só sai 2, e a lista
# vazia não livra nem o SC2329.
case_lista_shellcheck() {
  copy_verifier
  printf '%s\n' 'SC2329,SC2086' > "$GOV/shellcheck-allowed.txt"
  new_fixture
  w tools/x.sh '#!/usr/bin/env bash' '# shellcheck disable=SC2329 # chamada por trap'
  pr_commit
  run_gov
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"shellcheck-allowed.txt tem linha que não é código"* ]] ||
    return 1
  copy_verifier
  printf '%s\n' '# vazia' > "$GOV/shellcheck-allowed.txt"
  run_gov
  expect 1 controle-desligado
}

case_copia_intacta; report "a cópia intacta do verificador aceita um PR comum" $?
case_auxiliar_ausente; report "D05-26 auxiliar ausente sai 2" $?
case_shebang_nao_regular; report "DIV shell/shebang.sh ilegível, link ou pasta sai 2" $?
case_auxiliar_nao_regular; report "D05-26 auxiliar que é pasta, link ou ilegível sai 2" $?
case_biblioteca_nao_carrega; report "D05-26 biblioteca que não carrega sai 2" $?
case_regex_ilegivel; report "F5 regex ilegível na tabela do R3 sai 2" $?
case_lista_shellcheck; report "D05-07 lista ilegível sai 2 e lista vazia não livra" $?

finish
