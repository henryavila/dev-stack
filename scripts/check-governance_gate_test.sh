#!/usr/bin/env bash
# Testes do R3 de scripts/check-governance.sh sobre o scripts/gate.sh,
# comparado por passo (ADR 0017, D05-94): o nome dado ao run_step, lido por
# governance/gate-steps.awk. Mesma fixture do check-governance_test.sh:
# repositório em mktemp -d, verificador de verdade. Todo PR é assinado, para
# o R2 (scripts/ é governança) não esconder o R3.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-governance.sh"

# shellcheck source-path=SCRIPTDIR source=governance/test-fixture.sh
source "$SCRIPT_DIR/governance/test-fixture.sh"

# $1: edição do scripts/gate.sh da fixture (sed); o PR assinado roda.
gate_pr() {
  new_fixture
  sed -i "$1" "$REPO/scripts/gate.sh"
  pr_commit
  sign operador
  run_gov
}

# $1: edição (sed); $2: passo que o motivo tem de citar.
gate_loses() {
  gate_pr "$1"
  expect 1 controle-desligado || return 1
  [[ "$OUT" == *"scripts/gate.sh perde o passo '$2'"* ]]
}

case_passo_removido() {
  gate_loses '/^run_step "go test"/d' 'go test' || return 1
  # Item do array literal e palavra da lista do laço também são passos.
  gate_loses 's/^CHECKS=(check-a.sh check-b.sh)$/CHECKS=(check-a.sh)/' check-b.sh || return 1
  gate_loses 's/^for goos in linux darwin; do$/for goos in linux; do/' 'lint darwin' || return 1
  # Apagar o gate.sh tira todos os passos.
  new_fixture
  g rm -q scripts/gate.sh
  pr_commit
  sign operador
  run_gov
  expect 1 controle-desligado && [[ "$OUT" == *"perde o passo 'check-a.sh'"* ]]
}

case_passo_renomeado() {
  gate_loses 's/^run_step "go test"/run_step "go tests"/' 'go test' || return 1
  gate_loses "s/\"lint \\\$goos\"/\"lint-\$goos\"/" 'lint linux'
}

# Editar o comando de um passo, o corpo do run_step ou a forma do laço (o
# mesmo nome por outra lista literal) fica com o R2: o R3 aceita.
case_linha_editada_no_passo() {
  local ed
  for ed in 's/go test \.\/\.\.\./go test -race .\/.../' 's/^  "\$@"$/  "$@" || return/' \
    "s/^for goos in linux darwin; do\$/for goos in \"\${GOOSES[@]}\"; do/;s/^CHECKS=/GOOSES=(linux darwin)\nCHECKS=/" \
    "s/^for c in \"\\\${CHECKS\\[@\\]}\"; do\$/for c in check-a.sh check-b.sh; do/;/^CHECKS=/d" \
    's/^  run_step/    run_step/'; do
    gate_pr "$ed"
    expect 0 || { OUT="$ed: $OUT"; return 1; }
  done
}

case_passo_novo() {
  gate_pr 's/^run_step "go test"/run_step vet go vet .\/...\n&/'
  expect 0 || return 1
  gate_pr 's/^CHECKS=(check-a.sh check-b.sh)$/CHECKS=(check-a.sh check-b.sh check-c.sh)/'
  expect 0
}

# Forma que o gate-steps.awk não lê: recusada, nunca aceita sem ler. Também
# quando o nome some só por o array deixar de ser literal.
case_gate_nao_lido() {
  local ed
  for ed in 's/^run_step "go test"/cat <<EOF\nEOF\n&/' 's/^run_step "go test"/true \&\& &/' \
    "s/^run_step \"go test\"/run_step \"\$(echo go test)\"/" 's/^run_step "go test"/run_step\n/' \
    's/^done$/true; done/' 's/^run_step "go test"/run_step "go test/' \
    's/^for goos in linux darwin; do$/for goos in linux darwin; do :; done/'; do
    gate_pr "$ed"
    expect 1 gate-nao-suportado || { OUT="$ed: $OUT"; return 1; }
  done
  gate_loses '/^CHECKS=/a unset "CHECKS[1]"' check-a.sh
}

# Laço e continuação que o awk não acompanha falham fechado (F4).
case_laco_e_continuacao() {
  local ed
  for ed in 's/^run_step "go test"/done\n&/' "\$a for x in a; do" \
    's/^run_step "go test"/echo \\\n&/' "s/^run_step \"go test\"/x=\"a\\n&/;\$a \""; do
    gate_pr "$ed"
    expect 1 gate-nao-suportado || { OUT="$ed: $OUT"; return 1; }
  done
  # \ no fim de um comentário não continua a linha.
  gate_pr 's/^run_step "go test"/# fim \\\n&/'
  expect 0
}

# Laço de dentro que reusa a variável: o nome sai da lista dele; lista que o
# awk não conhece (palavra com $, array que não é literal) tira o passo.
case_laco_aninhado_e_lista() {
  gate_loses "s/^  run_step \"\\\$c\"/  for c in outro; do\n&\n  done/" check-a.sh || return 1
  gate_loses "s/^  run_step \"\\\$c\"/  for c in \"\$@\"; do\n&\n  done/" check-a.sh || return 1
  gate_loses "s/^for c in \"\\\${CHECKS\\[@\\]}\"; do\$/for c in check-a.sh check-b.sh \$EXTRA; do/" \
    check-a.sh || return 1
  gate_loses "s/^for c in \"\\\${CHECKS\\[@\\]}\"; do\$/for c in \"\${OUTRO[@]}\" check-a.sh check-b.sh; do/" \
    check-a.sh
}

# Um base que o awk não lê também trava: a comparação não teria o que ler.
case_base_nao_lida() {
  new_fixture
  g switch -q main
  printf '%s\n' 'cat <<EOF' 'EOF' >> "$REPO/scripts/gate.sh"
  g commit -q -am 'base estranha'
  BASE="$(g rev-parse HEAD)"
  g switch -q -C pr
  w scripts/gate.sh '#!/usr/bin/env bash' 'run_step "go test" go test ./...'
  pr_commit
  sign operador
  run_gov
  expect 1 gate-nao-suportado && [[ "$OUT" == *"scripts/gate.sh (base): here-document"* ]]
}

# Com ADR novo, o R3 não roda: o passo removido segue para o R2.
case_com_adr() {
  new_fixture
  sed -i '/^run_step "go test"/d' "$REPO/scripts/gate.sh"
  add_adr
  pr_commit
  sign operador
  run_gov
  expect 0
}

# O gate.sh real: o awk o lê sem forma recusada, com os passos de cada laço,
# e o verificador acusa o passo que sai de um array dele.
case_gate_real() {
  local out
  out="$(LC_ALL=C awk -f "$SCRIPT_DIR/governance/gate-steps.awk" < "$SCRIPT_DIR/gate.sh")" || return 1
  [[ $'\n'"$out" != *$'\nu '* ]] || { OUT="$out"; return 1; }
  [[ "$out" == *$'n check-coverage.sh\n'* && "$out" == *$'n go vet (windows)\n'* &&
    "$out" == *$'n go test\n'* ]] || { OUT="$out"; return 1; }
  new_fixture
  cp "$SCRIPT_DIR/gate.sh" "$REPO/scripts/gate.sh"
  g commit -q -am 'gate real'
  BASE="$(g rev-parse HEAD)"
  HEAD="$BASE"
  sed -i 's/^CHECKS=(\(.*\) check-coverage.sh /CHECKS=(\1 /;s/^GOOSES=(linux darwin windows)$/GOOSES=(linux darwin)/' \
    "$REPO/scripts/gate.sh"
  pr_commit
  sign operador
  run_gov
  expect 1 controle-desligado && [[ "$OUT" == *"perde o passo 'check-coverage.sh'"* &&
    "$OUT" == *"perde o passo 'golangci-lint (windows)'"* ]]
}

case_passo_removido; report "D05-94 passo removido do gate.sh (linha, item de array, palavra do laço, arquivo)" $?
case_passo_renomeado; report "D05-94 passo renomeado" $?
case_linha_editada_no_passo; report "D05-94 linha editada dentro de um passo é aceita" $?
case_passo_novo; report "D05-94 passo novo é aceito" $?
case_gate_nao_lido; report "D05-94 gate.sh que o awk não lê falha fechado" $?
case_laco_e_continuacao; report "D05-94 done solto, laço sem done, continuação e aspas abertas falham fechado" $?
case_laco_aninhado_e_lista; report "D05-94 laço que reusa a variável e lista desconhecida tiram o passo" $?
case_base_nao_lida; report "D05-94 gate.sh da base que o awk não lê falha fechado" $?
case_com_adr; report "D05-94 passo removido com ADR novo segue para o R2" $?
case_gate_real; report "D05-94 gate.sh real é lido e o passo de um array dele é contado" $?

finish
