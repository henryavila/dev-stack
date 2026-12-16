#!/usr/bin/env bash
# Testes de comportamento de scripts/check-governance.sh para a lista de
# caminhos do R2 (governance/paths.sh): a .ai/memory/ da D05-06, a
# gatelint/ do ADR 0024 e a entrada com o nome exato de um prefixo da raiz. Mesma fixture do
# check-governance_test.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-governance.sh"

# shellcheck source-path=SCRIPTDIR source=governance/test-fixture.sh
source "$SCRIPT_DIR/governance/test-fixture.sh"

# D05-06: .ai/memory/ inteira é governança (criar, alterar, apagar, renomear
# para dentro ou para fora, mudar modo, symlink); a aprovação assinada a libera.
memory_change() { # <caso>
  case "$1" in
    novo) w .ai/memory/novo.md '# novo' ;;
    indice) w .ai/memory/MEMORY.md '# Memória' '- [x](x.md)' '- [novo](novo.md)' ;;
    apagado) g rm -q .ai/memory/x.md ;;
    para-fora) mkdir -p "$REPO/.ai/plans" && g mv .ai/memory/x.md .ai/plans/x.md ;;
    para-dentro) g mv README.md .ai/memory/README.md ;;
    modo) chmod +x "$REPO/.ai/memory/x.md" ;;
    symlink) ln -s ../../README.md "$REPO/.ai/memory/link.md" ;;
    caixa) w .AI/Memory/novo.md '# novo' ;;
  esac
}

case_memoria_sem_aprovacao() {
  local c
  for c in novo indice apagado para-fora para-dentro modo symlink caixa; do
    new_fixture
    memory_change "$c"
    pr_commit
    run_gov
    expect 1 assinatura || { OUT="$c: $OUT"; return 1; }
    sign operador
    run_gov
    expect 0 || { OUT="$c assinado: $OUT"; return 1; }
  done
}

case_memoria_nome_parecido() {
  new_fixture
  w .ai/memoryx/a.md 'nota'
  w .ai/plans/memory.md 'nota'
  w .ai/memory.md 'nota'
  pr_commit
  run_gov
  expect 0 || return 1
  w .ai/memory/a.md 'nota'
  pr_commit
  run_gov
  expect 1 assinatura
}

# O base passa a não ter <caminho>; o PR recomeça sobre esse base.
base_without() { # <caminho>
  g switch -q main
  g rm -r -q "$1"
  g commit -q -m "base sem $1"
  BASE="$(g rev-parse HEAD)"
  g switch -q -C pr
  HEAD="$BASE"
}

# Revisão da L3C, F1: a entrada com o nome exato do prefixo, sem a barra
# (symlink, gitlink ou arquivo), também é governança.
case_entrada_exata_do_prefixo() {
  local c
  for c in memoria-symlink memoria-gitlink scripts-arquivo; do
    new_fixture
    case "$c" in
      memoria-*) base_without .ai/memory ;;
      scripts-*) base_without scripts ;;
    esac
    case "$c" in
      memoria-symlink) mkdir -p "$REPO/.ai" && ln -s plans "$REPO/.ai/memory" && g add -A ;;
      memoria-gitlink) g update-index --add --cacheinfo "160000,$BASE,.ai/memory" ;;
      scripts-arquivo) w scripts 'não é pasta' && g add -A ;;
    esac
    # Sem o add -A do pr_commit, que tiraria do índice o gitlink sem pasta.
    g commit -q -m pr
    HEAD="$(g rev-parse HEAD)"
    run_gov
    expect 1 assinatura || { OUT="$c: $OUT"; return 1; }
    sign operador
    run_gov
    expect 0 || { OUT="$c assinado: $OUT"; return 1; }
  done
}

# ADR 0024: gatelint/ inteira é governança, sem caixa; nome parecido não é.
case_gatelint() {
  local c
  for c in gatelint/notas.txt Gatelint/notas.txt gatelint/testdata/x.txt; do
    new_fixture
    w "$c" 'nota'
    pr_commit
    run_gov
    expect 1 assinatura || { OUT="$c: $OUT"; return 1; }
    sign operador
    run_gov
    expect 0 || { OUT="$c assinado: $OUT"; return 1; }
  done
  new_fixture
  w gatelintx/notas.txt 'nota'
  w docs/gatelint.txt 'nota'
  pr_commit
  run_gov
  expect 0
}

case_memoria_sem_aprovacao; report "D05-06 .ai/memory/ pede aprovação: novo, índice, apagado, rename, modo, symlink" $?
case_memoria_nome_parecido; report "D05-06 caminho parecido com .ai/memory/ não é governança" $?
case_entrada_exata_do_prefixo; report "F1 .ai/memory e scripts com o nome exato, sem a barra" $?
case_gatelint; report "ADR 0024 gatelint/ pede aprovação; nome parecido não" $?

finish
