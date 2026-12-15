#!/usr/bin/env bash
# Testes do R3 de scripts/check-governance.sh sobre o que é shell (ADR 0017,
# DIV da leva 4): o shell sem .sh pelo shell_shebang do gate, o link com
# caminho de shell, o shebang em workflow e .shellcheckrc e o arquivo que
# vira shell no merge. Mesma fixture do check-governance_test.sh:
# repositório em mktemp -d, verificador de verdade.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-governance.sh"

# shellcheck source-path=SCRIPTDIR source=governance/test-fixture.sh
source "$SCRIPT_DIR/governance/test-fixture.sh"

# Leva o que já foi escrito para a base do caso: commit na main, e a pr
# recomeça dele.
to_base() {
  g switch -q main &&
    g add -A &&
    g commit -q -m 'base do caso' &&
    BASE="$(g rev-parse HEAD)" &&
    g switch -q -C pr
}

# Link relativo <link> → <alvo>, no lugar do que houver em <link>.
link() { # <alvo> <link>
  mkdir -p "$(dirname "$REPO/$2")" &&
    rm -f "$REPO/$2" &&
    ln -s "$(realpath -m --relative-to="$(dirname "$REPO/$2")" "$REPO/$1")" "$REPO/$2"
}

# DIV da leva 4: o R3 decide o shell sem .sh pelo mesmo shell_shebang do
# gate.sh (scripts/shell/shebang.sh), lido do blob do PR. As formas que o
# gate manda ao shellcheck e a regex antiga não via pedem ADR; pwsh não é
# shell; env com opção que a função não conhece sai 2.
case_shell_pelo_shebang_do_gate() {
  local first
  for first in '#!/usr/bin/env -Sbash' '#!/usr/bin/env VAR=1 bash' '#!/usr/bin/env -i bash' \
    $'\xef\xbb\xbf#!/bin/bash' '#!bash' '#!/bin/ksh93' '#!/usr/bin/bash5' '#!/bin/ash' \
    '#!/bin/busybox sh'; do
    new_fixture
    w tools/run "$first" '# shellcheck disable=SC2086' 'echo ok'
    pr_commit
    sign operador
    run_gov
    expect 1 controle-desligado || { OUT="$first: $OUT"; return 1; }
  done
  new_fixture
  w tools/run '#!/usr/bin/env pwsh' '# shellcheck disable=SC2086'
  pr_commit
  run_gov
  expect 0 || return 1
  new_fixture
  w tools/run '#!/usr/bin/env --frobnicate bash' 'echo ok'
  pr_commit
  run_gov
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"o shebang de tools/run não dá para classificar"* ]]
}

# Link com caminho de shell: o gate passa ao shellcheck o link .sh ou de
# scripts/hooks/, que lê o alvo; o alvo sem extensão e sem shebang não é
# shell para o R3. Todo link assim na árvore do merge falha fechado como
# link-de-shell: novo (também .bash, falso positivo aceito), já na base sem
# mudança com o disable posto só no alvo, com destino trocado e .sh regular
# que vira link.
case_link_de_shell() {
  local c
  for c in novo:tools/x.sh novo:scripts/hooks/x novo:tools/x.bash na-base destino vira-link; do
    new_fixture
    w tools/alvo '# shellcheck shell=bash' 'echo ok'
    w tools/outro '# shellcheck shell=bash' '# shellcheck disable=SC2086' "echo \$x"
    case "$c" in
      novo:*) link tools/outro "${c#novo:}" ;;
      na-base)
        link tools/alvo tools/x.sh
        to_base
        w tools/alvo '# shellcheck shell=bash' '# shellcheck disable=SC2086' "echo \$x"
        ;;
      destino) link tools/alvo tools/x.sh && to_base && link tools/outro tools/x.sh ;;
      vira-link) w tools/x.sh '#!/bin/bash' 'echo ok' && to_base && link tools/outro tools/x.sh ;;
    esac
    pr_commit
    sign operador
    run_gov
    expect 1 link-de-shell || { OUT="$c: $OUT"; return 1; }
  done
}

# Workflow e .shellcheckrc com shebang de shell vão ao shellcheck do gate:
# a regra de shell vale também neles.
case_shebang_em_workflow_e_shellcheckrc() {
  local p
  for p in .github/workflows/x.yml tools/.shellcheckrc; do
    new_fixture
    w "$p" '#!/bin/sh' '# shellcheck disable=SC2086' 'on: pull_request' 'jobs:' '  x:' \
      '    runs-on: ubuntu-latest' '    steps:' '      - run: "true"'
    pr_commit
    sign operador
    run_gov
    expect 1 controle-desligado && [[ "$OUT" == *"ganha '# shellcheck disable'"* ]] ||
      { OUT="$p: $OUT"; return 1; }
  done
}

# Arquivo que vira shell no merge (python3 → bash) conta inteiro: o disable
# que já estava na base passa a valer. Se já era shell na base, só as linhas
# novas contam.
case_vira_shell() {
  local from
  for from in '#!/usr/bin/env python3' '#!/usr/bin/env bash'; do
    new_fixture
    w tools/run "$from" '# shellcheck disable=SC2086' 'echo ok'
    to_base
    w tools/run '#!/usr/bin/env bash' '# shellcheck disable=SC2086' 'echo ok2'
    pr_commit
    run_gov
    if [ "$from" = '#!/usr/bin/env bash' ]; then
      expect 0 || { OUT="$from: $OUT"; return 1; }
    else
      expect 1 controle-desligado || { OUT="$from: $OUT"; return 1; }
    fi
  done
}

case_shell_pelo_shebang_do_gate; report "DIV shell sem .sh pelo shell_shebang do gate, lido do PR" $?
case_link_de_shell; report "DIV link com caminho de shell falha fechado, novo, na base ou trocado" $?
case_shebang_em_workflow_e_shellcheckrc; report "DIV workflow e .shellcheckrc com shebang de shell" $?
case_vira_shell; report "DIV arquivo que vira shell no merge conta inteiro" $?

finish
