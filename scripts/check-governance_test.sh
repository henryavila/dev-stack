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
  run_gov_event "$(event_file outro/devstack dono/devstack)"
  expect 1 fork || return 1
  run_gov_event "$(event_file dono/devstack dono/devstack)"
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

# F07: instruções de agente, config de MCP, de shellcheck e de atributos são
# governança em qualquer pasta; um nome parecido não é.
case_governanca_em_qualquer_pasta() {
  local p
  for p in CLAUDE.md internal/CLAUDE.md AGENTS.md cmd/devstack/AGENTS.md \
    CLAUDE.local.md internal/app/CLAUDE.local.md .mcp.json .shellcheckrc \
    tools/.shellcheckrc .gitattributes internal/.gitattributes; do
    new_fixture
    w "$p" 'conteúdo novo'
    pr_commit
    run_gov
    expect 1 assinatura || { OUT="$p: $OUT"; return 1; }
  done
  new_fixture
  w internal/app/NOTCLAUDE.md 'nota'
  w docs/mcp.json '{}'
  pr_commit
  run_gov
  expect 0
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

# --- O que de fato entra na main (F02, F03) ------------------------------

g() { git -C "$REPO" "$@"; }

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

# Sem ancestral comum não há merge a avaliar: incompleto.
case_sem_ancestral_comum() {
  new_fixture
  g switch -q --orphan solto
  w README.md 'outro'
  pr_commit
  run_gov
  expect 2 && [[ "$ERR" == *"base e head não têm ancestral comum"* ]]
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

# F12: citar o nome num comentário ou num comando não é job homônimo.
case_homonimo_so_id_e_name() {
  new_fixture
  w .github/workflows/outro.yml 'on: pull_request' \
    '# roda depois do governance-verifier e do Terms-Verifier' 'jobs:' \
    '  outro:  # não é o governance-verifier' '    name: outro # terms-verifier' \
    '    runs-on: ubuntu-latest' '    steps:' '      - run: echo governance-verifier'
  pr_commit
  sign operador
  run_gov
  expect 0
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

# F06: módulo ou workspace novo e .go fora de internal/ e cmd/ (raiz, outra
# pasta de topo, pasta com _ ou . que o go ignora) são estrutura.
case_estrutura_fora_do_lugar() {
  local p
  for p in go.work internal/app/go.mod internal/_impl/x.go internal/app/.gen/x.go \
    novo.go pkg/novo/novo.go tools/gen/main.go; do
    r5_estrutura "$p" || { OUT="$p: $OUT"; return 1; }
  done
}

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

# F08: head com assinatura PGP ou X.509 e gpg.program/gpg.x509.program
# hostis no config do repositório: nada roda e só assinatura SSH vale.
case_assinatura_nao_ssh() {
  local mark evil tree kind c
  for kind in 'PGP SIGNATURE' 'SIGNED MESSAGE'; do
    new_fixture
    mark="$(new_tmp)/marcador"
    evil="$(dirname "$mark")/evil-gpg"
    printf '#!/bin/sh\ntouch "%s"\nexit 0\n' "$mark" > "$evil"
    chmod +x "$evil"
    w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
    pr_commit
    tree="$(g rev-parse "$HEAD^{tree}")"
    c="$(printf 'tree %s\nparent %s\nauthor a <a@example.invalid> 1 +0000\ncommitter a <a@example.invalid> 1 +0000\ngpgsig -----BEGIN %s-----\n \n iQ==\n -----END %s-----\n\nfalso\n' \
      "$tree" "$HEAD" "$kind" "$kind" | g hash-object -t commit -w --stdin)"
    HEAD="$c"
    g config gpg.program "$evil"
    g config gpg.openpgp.program "$evil"
    g config gpg.x509.program "$evil"
    run_gov
    expect 1 assinatura || return 1
    [ ! -e "$mark" ] || { OUT="$kind: o programa do repositório rodou"; return 1; }
  done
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
  run_gov_event "$f"
  expect 2 || return 1
  printf '{"pull_request":{"head":{"repo":{"full_name":"a/b"}}}}\n' > "$f"
  run_gov_event "$f"
  expect 2 || return 1
  run_gov_event "$(dirname "$f")/ausente.json"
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
run_gov_event "$(event_file dono/devstack dono/devstack)"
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
case_governanca_em_qualquer_pasta; report "F07 CLAUDE/AGENTS/.mcp.json/.shellcheckrc/.gitattributes em qualquer pasta" $?
case_assinado_pela_intrusa; report "R2 assinado pela chave intrusa" $?
case_intrusa_no_allowed_signers_do_pr; report "R2 allowed_signers lido do base" $?
case_commit_depois_da_aprovacao; report "R2 commit novo depois do assinado" $?
case_base_sem_allowed_signers; report "R2 base sem allowed_signers" $?
case_job_homonimo; report "R4 job governance-verifier em outro workflow" $?
case_homonimo_so_id_e_name; report "F12 R4 ignora o nome citado em comentário ou comando" $?
case_domain; report "R5 internal/domain" $?
case_pacote_de_topo_internal; report "R5 pacote de topo novo em internal/" $?
case_pacote_de_topo_cmd; report "R5 pacote de topo novo em cmd/" $?
case_estrutura_fora_do_lugar; report "F06 go.work, go.mod aninhado e .go fora de internal/ e cmd/" $?
case_pacote_existente; report "R5 arquivo novo em pacote existente" $?
case_assinatura_nao_ssh; report "F08 assinatura PGP ou X.509 não vale e nada do repo roda" $?
case_conteudo_hostil; report "conteúdo do PR nunca é executado" $?
case_argumentos_ausentes; report "argumentos ausentes saem 2" $?
case_sha_inexistente; report "SHA inexistente ou inválido sai 2" $?
case_evento_invalido; report "evento inválido ou jq ausente sai 2" $?
case_falha_inesperada; report "falha inesperada sai 2 e limpa o temporário" $?
case_temporarios_limpos; report "F04 fixture e verificador não deixam temporário" $?

case_criss_cross; report "F02 criss-cross (duas merge-bases) é recusado" $?
case_renomeacao_na_base; report "F03 edição levada a scripts/ por renomeação da base" $?

case_conflito_com_a_base; report "conflito com a base é recusado" $?
case_sem_ancestral_comum; report "base e head sem ancestral comum saem 2" $?

finish
