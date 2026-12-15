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

# Rodada 2, F01: instrução e configuração de outros agentes também são
# governança, em qualquer pasta.
case_config_de_outros_agentes() {
  local p
  for p in opencode.json internal/opencode.jsonc .opencode/plugin/x.ts \
    tools/.opencode/agent.md .codex/config.toml GEMINI.md internal/app/GEMINI.md \
    .gemini/settings.json .cursor/rules/x.mdc internal/.cursor/mcp.json .cursorrules \
    internal/.cursorrules .windsurfrules .github/copilot-instructions.md \
    internal/.claude/settings.json .CLAUDE/settings.json Scripts/gate.sh CLAUDE.MD \
    internal/Agents.md .GitHub/workflows/x.yml; do
    new_fixture
    w "$p" 'conteúdo novo'
    pr_commit
    run_gov
    expect 1 assinatura || { OUT="$p: $OUT"; return 1; }
  done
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

# --- R4: job homônimo ---------------------------------------------------

case_job_homonimo() {
  local wf name
  for wf in '  governance-verifier:' "  'governance-verifier':" '  outro:' '  Terms-Verifier:'; do
    name='    name: Governance-Verifier'
    [ "$wf" != '  Terms-Verifier:' ] || name='    name: outro'
    new_fixture
    w .github/workflows/outro.yml 'on: pull_request' 'jobs:' "$wf" \
      "$name" '    runs-on: ubuntu-latest' '    steps:' '      - run: "true"'
    pr_commit
    sign operador
    run_gov
    expect 1 job-homonimo || return 1
  done
}

# F12: citar o nome num comentário ou num comando não é job homônimo.
# Rodada 2, F10: só o name: do job vira check. O do workflow, o de passo
# (também em sequência compacta) e o de uma chave dentro do job não contam;
# o do job conta em qualquer indentação do corpo.
case_homonimo_so_name_de_job() {
  new_fixture
  w .github/workflows/outro.yml 'name: governance-verifier' 'on: pull_request' 'jobs:' \
    '  outro:' '    runs-on: ubuntu-latest' '    environment:' '      name: terms-verifier' \
    '    steps:' '      - name: governance-verifier' '        run: "true"' \
    '  segundo:' '    steps:' '    - name: Terms-Verifier' '      run: "true"'
  pr_commit
  sign operador
  run_gov
  expect 0 || return 1
  new_fixture
  w .github/workflows/outro.yml 'on: pull_request' 'jobs:' '  outro:' \
    '      runs-on: ubuntu-latest' '      "name": "Terms-Verifier"  # x' '      steps:' '        - run: "true"'
  pr_commit
  sign operador
  run_gov
  expect 1 job-homonimo
}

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

# F08: assinatura SSH válida não salva um head que também traz um cabeçalho
# PGP (gpgsig-sha256): todo gpgsig tem de ser SSH.
case_assinatura_mista() {
  local c
  new_fixture
  w scripts/util.sh '#!/usr/bin/env bash' 'echo util 2'
  pr_commit
  sign operador
  c="$(g cat-file commit "$HEAD" | awk '
    !done && $0 == "" { print "gpgsig-sha256 -----BEGIN PGP SIGNATURE-----"
      print " "; print " iQ=="; print " -----END PGP SIGNATURE-----"; done = 1 }
    { print }' | g hash-object -t commit -w --stdin)"
  HEAD="$c"
  run_gov
  expect 1 assinatura
}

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
  mkdir -p "$REPO/.git/info"
  printf '* diff=evil filter=evil\n' > "$REPO/.git/info/attributes"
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

# Rodada 2, F09: o --attr-source chegou no git 2.41 e só funciona no
# merge-tree a partir do 2.43; git mais antigo sai 2 com mensagem clara.
fake_git() { # <pasta> <git de verdade> <versão anunciada>
  printf "#!/bin/sh\n[ \"\$1\" = version ] && { echo 'git version %s'; exit 0; }\nexec '%s' \"\$@\"\n" \
    "$3" "$2" > "$1/git"
  chmod +x "$1/git"
}

case_git_antigo() {
  local bin real v
  new_fixture
  w README.md '# fixture' 'mudou'
  pr_commit
  bin="$(new_tmp)"
  real="$(command -v git)"
  for v in '2.42.9' '2.39.3 (Apple Git-146)' '1.99.0' 'x'; do
    fake_git "$bin" "$real" "$v"
    run_raw env PATH="$bin:$PATH" bash "$CHECK" --repo "$REPO" --base "$BASE" --head "$HEAD"
    expect 2 && [[ "$ERR" == *"git 2.43"* ]] || { OUT="$v: $OUT"; return 1; }
  done
  fake_git "$bin" "$real" 2.43.0
  run_raw env PATH="$bin:$PATH" bash "$CHECK" --repo "$REPO" --base "$BASE" --head "$HEAD"
  expect 0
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
case_config_de_outros_agentes; report "config de outros agentes e caminhos em outra caixa" $?
case_assinado_pela_intrusa; report "R2 assinado pela chave intrusa" $?
case_intrusa_no_allowed_signers_do_pr; report "R2 allowed_signers lido do base" $?
case_commit_depois_da_aprovacao; report "R2 commit novo depois do assinado" $?
case_base_sem_allowed_signers; report "R2 base sem allowed_signers" $?
case_job_homonimo; report "R4 job governance-verifier em outro workflow" $?
case_homonimo_so_name_de_job; report "R4 só olha o name: do job" $?
case_homonimo_so_id_e_name; report "F12 R4 ignora o nome citado em comentário ou comando" $?
case_domain; report "R5 internal/domain" $?
case_pacote_de_topo_internal; report "R5 pacote de topo novo em internal/" $?
case_pacote_de_topo_cmd; report "R5 pacote de topo novo em cmd/" $?
case_estrutura_fora_do_lugar; report "F06 go.work, go.mod aninhado e .go fora de internal/ e cmd/" $?
case_pacote_existente; report "R5 arquivo novo em pacote existente" $?
case_assinatura_nao_ssh; report "F08 assinatura PGP ou X.509 não vale e nada do repo roda" $?
case_assinatura_mista; report "F08 SSH válida com cabeçalho PGP junto é recusada" $?
case_conteudo_hostil; report "conteúdo do PR nunca é executado" $?
case_argumentos_ausentes; report "argumentos ausentes saem 2" $?
case_sha_inexistente; report "SHA inexistente ou inválido sai 2" $?
case_evento_invalido; report "evento inválido ou jq ausente sai 2" $?
case_falha_inesperada; report "falha inesperada sai 2 e limpa o temporário" $?
case_git_antigo; report "git anterior ao 2.43 sai 2" $?
case_temporarios_limpos; report "F04 fixture e verificador não deixam temporário" $?

finish
