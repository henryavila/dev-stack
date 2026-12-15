#!/usr/bin/env bash
# Testes de comportamento de scripts/check-governance.sh.
# Cada caso monta um repositório git de fixture em mktemp -d (um commit base e
# um PR por cima, na branch pr) e roda o verificador de verdade. O teste
# negativo do AP-9 é este: diffs de fixture que precisam ser recusados.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-governance.sh"

# shellcheck source-path=SCRIPTDIR source=governance/test-fixture.sh
source "$SCRIPT_DIR/governance/test-fixture.sh"

# --- R1, R2 e o caminho sem governança ----------------------------------

case_sem_governanca() {
  new_fixture
  w README.md '# fixture' 'mais texto'
  pr_commit
  run_gov
  expect 0 || return 1
  [[ "$ERR" == *"R1 (fork) não verificada"* ]]
}

case_fork() {
  new_fixture
  w README.md '# fixture' 'mais texto'
  pr_commit
  run_gov --event "$(event_file outro/devstack dono/devstack)"
  expect 1 fork || return 1
  run_gov --event "$(event_file dono/devstack dono/devstack)"
  expect 0
}

case_scripts_assinado() {
  new_fixture
  w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
  pr_commit
  sign operador
  run_gov
  expect 0
}

case_scripts_sem_assinatura() {
  new_fixture
  w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
  pr_commit
  run_gov
  expect 1 assinatura
}

case_assinado_pela_intrusa() {
  new_fixture
  w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
  pr_commit
  sign intrusa
  run_gov
  expect 1 assinatura
}

case_intrusa_no_allowed_signers_do_pr() {
  new_fixture
  w .github/allowed_signers "$(signer_line operador)" "$(signer_line intrusa)"
  pr_commit
  sign intrusa
  run_gov
  expect 1 assinatura
}

case_commit_depois_da_aprovacao() {
  new_fixture
  w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
  pr_commit
  sign operador
  w README.md '# fixture' 'depois da aprovação'
  pr_commit
  run_gov
  expect 1 assinatura
}

case_base_sem_allowed_signers() {
  new_fixture --no-signers
  w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
  pr_commit
  sign operador
  run_gov
  expect 1 allowed-signers-ausente assinatura
}

# --- R3: desligar controle ----------------------------------------------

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

# --- R4: job homônimo ---------------------------------------------------

case_job_homonimo() {
  local wf
  for wf in '  governance-verifier:' "  'governance-verifier':" '  outro:'; do
    new_fixture
    w .github/workflows/outro.yml 'on: pull_request' 'jobs:' "$wf" \
      '    name: Governance-Verifier' '    runs-on: ubuntu-latest' '    steps:' '      - run: "true"'
    pr_commit
    sign operador
    run_gov
    expect 1 job-homonimo || return 1
  done
}

# --- R5: estrutura nova -------------------------------------------------

# $1: arquivo .go novo que conta como estrutura.
r5_estrutura() {
  new_fixture
  w "$1" 'package x'
  pr_commit
  run_gov
  expect 1 estrutura-sem-adr || return 1
  add_adr
  pr_commit
  sign operador
  run_gov
  expect 1 estrutura-sem-regra estrutura-sem-adr || return 1
  w .claude/rules/keeping-rules-current.md '# regra' 'atualizada'
  pr_commit
  run_gov
  expect 1 assinatura estrutura-sem-regra || return 1
  sign operador
  run_gov
  expect 0
}

case_domain() { r5_estrutura internal/domain/novo.go; }
case_pacote_de_topo_internal() { r5_estrutura internal/novo/novo.go; }
case_pacote_de_topo_cmd() { r5_estrutura cmd/outro/main.go; }

case_pacote_existente() {
  new_fixture
  w internal/app/extra.go 'package app'
  pr_commit
  run_gov
  expect 0
}

# --- Nada do PR é executado ---------------------------------------------

case_conteudo_hostil() {
  local mark evil
  new_fixture
  mark="$(new_tmp)/marcador"
  evil="$REPO/tools/evil.sh"
  w tools/evil.sh '#!/bin/sh' "touch '$mark'" "cat \"\$1\""
  w tools/evil-ssh.sh '#!/bin/sh' "touch '$mark'" 'exec ssh-keygen "$@"'
  w hooks/post-checkout '#!/bin/sh' "touch '$mark'"
  chmod +x "$evil" "$REPO/tools/evil-ssh.sh" "$REPO/hooks/post-checkout"
  w .gitattributes '* diff=evil filter=evil'
  w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
  pr_commit
  sign operador
  git -C "$REPO" config core.hooksPath hooks
  git -C "$REPO" config core.fsmonitor "$evil"
  git -C "$REPO" config core.pager "$evil"
  git -C "$REPO" config diff.external "$evil"
  git -C "$REPO" config diff.evil.textconv "$evil"
  git -C "$REPO" config diff.evil.command "$evil"
  git -C "$REPO" config filter.evil.clean "$evil"
  git -C "$REPO" config filter.evil.smudge "$evil"
  git -C "$REPO" config gpg.ssh.program "$REPO/tools/evil-ssh.sh"
  run_gov
  expect 0 || return 1
  [ ! -e "$mark" ]
}

# --- Incompleto (2) -----------------------------------------------------

case_argumentos_ausentes() {
  new_fixture
  run_raw bash "$CHECK"
  expect 2 || return 1
  run_raw bash "$CHECK" --repo "$REPO" --base "$BASE"
  expect 2 || return 1
  run_raw bash "$CHECK" --repo "$REPO" --base "$BASE" --head "$HEAD" --outro x
  expect 2 || return 1
  run_raw bash "$CHECK" --repo "$REPO" --base "$BASE" --head
  expect 2
}

case_sha_inexistente() {
  new_fixture
  run_raw bash "$CHECK" --repo "$REPO" --base "$BASE" --head "$(printf '0%.0s' {1..40})"
  expect 2 || return 1
  run_raw bash "$CHECK" --repo "$REPO" --base HEAD --head "$HEAD"
  expect 2
}

case_evento_invalido() {
  local f bin c
  new_fixture
  f="$(new_tmp)/event.json"
  printf '{}\n' > "$f"
  run_gov --event "$f"
  expect 2 || return 1
  printf '{"pull_request":{"head":{"repo":{"full_name":"a/b"}}}}\n' > "$f"
  run_gov --event "$f"
  expect 2 || return 1
  run_gov --event "$(dirname "$f")/ausente.json"
  expect 2 || return 1
  # Sem jq no PATH, o evento não pode ser lido.
  bin="$(new_tmp)"
  for c in git awk grep tr mktemp rm dirname cat ssh-keygen; do
    ln -s "$(type -P "$c")" "$bin/$c"
  done
  run_raw env PATH="$bin" "$(type -P bash)" "$CHECK" --repo "$REPO" --base "$BASE" \
    --head "$HEAD" --event "$(event_file dono/devstack dono/devstack)"
  expect 2
}

# Falha que não é motivo de recusa (aqui, o awk quebrado) sai 2, sem
# deixar temporário para trás.
case_falha_inesperada() {
  local bin td
  new_fixture
  w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
  pr_commit
  sign operador
  bin="$(new_tmp)"
  td="$(new_tmp)"
  printf '#!/bin/sh\nexit 3\n' > "$bin/awk"
  chmod +x "$bin/awk"
  run_raw env PATH="$bin:$PATH" TMPDIR="$td" bash "$CHECK" --repo "$REPO" \
    --base "$BASE" --head "$HEAD"
  expect 2 || return 1
  [ -z "$(ls -A "$td")" ]
}

# F04: a fixture e o verificador não deixam nada no TMPDIR, nem as chaves
# privadas de teste.
case_temporarios_limpos() {
  local td script
  td="$(new_tmp)"
  script="$(new_tmp)/smoke.sh"
  cat > "$script" <<'EOF'
source "$1"
new_fixture
w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
pr_commit
sign operador
run_gov --event "$(event_file dono/devstack dono/devstack)"
[ "$STATUS" -eq 0 ] || exit 1
mark="$(new_tmp)/marcador"
: > "$mark"
EOF
  env TMPDIR="$td" CHECK="$CHECK" bash "$script" "$SCRIPT_DIR/governance/test-fixture.sh" \
    > /dev/null 2>&1 || return 1
  [ -z "$(ls -A "$td")" ]
}

case_sem_governanca; report "PR sem caminho de governança é aceito" $?
case_fork; report "R1 PR de fork é recusado" $?
case_scripts_assinado; report "R2 scripts/ com head assinado pela chave do base" $?
case_scripts_sem_assinatura; report "R2 scripts/ sem assinatura" $?
case_assinado_pela_intrusa; report "R2 assinado pela chave intrusa" $?
case_intrusa_no_allowed_signers_do_pr; report "R2 allowed_signers lido do base" $?
case_commit_depois_da_aprovacao; report "R2 commit novo depois do assinado" $?
case_base_sem_allowed_signers; report "R2 base sem allowed_signers" $?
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
case_job_homonimo; report "R4 job governance-verifier em outro workflow" $?
case_domain; report "R5 internal/domain" $?
case_pacote_de_topo_internal; report "R5 pacote de topo novo em internal/" $?
case_pacote_de_topo_cmd; report "R5 pacote de topo novo em cmd/" $?
case_pacote_existente; report "R5 arquivo novo em pacote existente" $?
case_conteudo_hostil; report "conteúdo do PR nunca é executado" $?
case_argumentos_ausentes; report "argumentos ausentes saem 2" $?
case_sha_inexistente; report "SHA inexistente ou inválido sai 2" $?
case_evento_invalido; report "evento inválido ou jq ausente sai 2" $?
case_falha_inesperada; report "falha inesperada sai 2 e limpa o temporário" $?
case_temporarios_limpos; report "F04 fixture e verificador não deixam temporário" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
