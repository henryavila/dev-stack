#!/usr/bin/env bash
# Testes de comportamento de scripts/check-governance.sh para o R4 (job
# homônimo de um check obrigatório: os dos verificadores e o gate) e o R5 (estrutura nova). Mesma
# fixture do check-governance_test.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-governance.sh"

# shellcheck source-path=SCRIPTDIR source=governance/test-fixture.sh
source "$SCRIPT_DIR/governance/test-fixture.sh"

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
# o do job conta em qualquer indentação do corpo, também diferente da do job
# anterior.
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
  w .github/workflows/outro.yml 'on: pull_request' 'jobs:' '  antes:' '    runs-on: ubuntu-latest' \
    '    steps:' '      - run: "true"' '  outro:' \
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

# Rodada 3: a chave jobs entre aspas simples ou duplas também abre os jobs,
# para o name: e para o id.
case_jobs_entre_aspas() {
  local key job
  for key in "'jobs':" '"jobs":'; do
    for job in '  outro:|    name: terms-verifier' '  terms-verifier:|    name: outro'; do
      new_fixture
      w .github/workflows/outro.yml 'on: pull_request' "$key" "${job%%|*}" "${job#*|}" \
        '    runs-on: ubuntu-latest' '    steps:' '      - run: "true"'
      pr_commit
      sign operador
      run_gov
      expect 1 job-homonimo || { OUT="$key $job: $OUT"; return 1; }
    done
  done
}

# Rodada 3: o R4 lê o YAML por linha. Num workflow novo ou alterado, jobs em
# fluxo, job em fluxo e name: de job em bloco (> ou |) são recusados com
# motivo próprio, em vez de passar sem o nome lido.
case_yaml_nao_suportado() {
  local -a wf
  local i
  for i in 1 2 3 4; do
    case "$i" in
      1) wf=('jobs: {lint: {name: governance-verifier, runs-on: ubuntu-latest}}') ;;
      2) wf=('jobs:' '  lint: {name: governance-verifier, runs-on: ubuntu-latest}') ;;
      3) wf=('jobs:' '  lint:' '    name: >-' '      governance-verifier' '    runs-on: ubuntu-latest') ;;
      4) wf=('jobs:' '  lint:' '    name: |' '      terms-verifier' '    runs-on: ubuntu-latest') ;;
    esac
    new_fixture
    w .github/workflows/outro.yml 'on: pull_request' "${wf[@]}"
    pr_commit
    sign operador
    run_gov
    expect 1 yaml-nao-suportado || { OUT="caso $i: $OUT"; return 1; }
  done
}

# Outras formas em que o nome escaparia da leitura por linha: name: por
# alias, com escape entre aspas duplas, com aspas que não fecham na linha ou
# com o valor na linha seguinte, job ou corpo do job em fluxo na linha de
# baixo e workflow inteiro em fluxo (JSON), sem jobs: na coluna 0.
case_yaml_nao_suportado_outras() {
  local -a wf
  local i
  for i in 1 2 3 4 5 6 7; do
    case "$i" in
      1) wf=('env: {N: &n governance-verifier}' 'jobs:' '  lint:' '    name: *n') ;;
      2) wf=('jobs:' '  lint:' '    name: "governance-\u0076erifier"') ;;
      3) wf=('jobs:' '  lint:' '    name: "governance-' '      verifier"') ;;
      4) wf=('jobs:' '  lint:' '    name:' '      governance-verifier') ;;
      5) wf=('jobs:' '  lint:' '    {name: governance-verifier, runs-on: ubuntu-latest}') ;;
      6) wf=('{"jobs": {"lint": {"name": "governance-verifier"}}}') ;;
      7) wf=('jobs:' '  {lint: {name: governance-verifier, runs-on: ubuntu-latest}}') ;;
    esac
    new_fixture
    w .github/workflows/outro.yml "${wf[@]}"
    pr_commit
    sign operador
    run_gov
    expect 1 yaml-nao-suportado || { OUT="caso $i: $OUT"; return 1; }
  done
}

# Rodada 4, F01: CR solto no meio da linha, NEL (U+0085 em UTF-8 ou o byte
# 0x85 sozinho), U+2028 e U+2029 quebram a linha para o YAML e não para a
# leitura por linha; uma linha que começa com TAB (o YAML não aceita TAB na
# indentação), inclusive só com comentário ou vazia, zerava os jobs. Todos
# escondiam um name: ou um id homônimo.
case_yaml_quebra_de_linha() {
  local -a sep=($'\r' $'\xc2\x85' $'\x85' $'\xe2\x80\xa8' $'\xe2\x80\xa9')
  local -a hide=('    name: governance-verifier' '  terms-verifier:')
  local i s h
  for i in "${!sep[@]}"; do
    for h in "${hide[@]}"; do
      s="${sep[i]}"
      new_fixture
      w .github/workflows/outro.yml 'on: pull_request' 'jobs:' '  lint:' \
        "    runs-on: ubuntu-latest${s}${h}" '    steps:' '      - run: "true"'
      pr_commit
      sign operador
      run_gov
      expect 1 yaml-nao-suportado || { OUT="separador $i, $h: $OUT"; return 1; }
    done
  done
  for s in $'\t# comentário' $'\t' $'\tsteps: []'; do
    new_fixture
    w .github/workflows/outro.yml 'on: pull_request' 'jobs:' '  lint:' '    runs-on: ubuntu-latest' \
      "$s" '  outro:' '    name: governance-verifier'
    pr_commit
    sign operador
    run_gov
    expect 1 yaml-nao-suportado || { OUT="TAB ${s#?}: $OUT"; return 1; }
  done
}

# Rodada 4, F03 e F04: '' dentro de aspas simples é uma aspa (YAML válido) e
# o valor é lido inteiro; \ entre aspas simples é texto; \ entre aspas duplas
# (escape) continua recusado, com motivo próprio. CRLF no fim da linha e
# letra cujo UTF-8 tem o byte 0x85 (Å, ą) não são quebra de linha.
case_yaml_aspas() {
  new_fixture
  w .github/workflows/outro.yml 'on: pull_request' 'jobs:' '  lint:' \
    "    name: 'It''s fine'" '    runs-on: ubuntu-latest' '  dir:' "    name: 'C:\dir'" \
    $'  crlf:\r' $'    name: "Ångström ąb"  # x\r' $'    runs-on: ubuntu-latest\r'
  pr_commit
  sign operador
  run_gov
  expect 0 || return 1
  new_fixture
  w .github/workflows/outro.yml 'on: pull_request' 'jobs:' '  lint:' \
    "    name: 'it''s the governance-verifier'"
  pr_commit
  sign operador
  run_gov
  expect 1 job-homonimo yaml-nao-suportado || return 1
  new_fixture
  w .github/workflows/outro.yml 'on: pull_request' 'jobs:' '  lint:' \
    '    name: "Release \"beta\""'
  pr_commit
  sign operador
  run_gov
  expect 1 yaml-nao-suportado && [[ "$OUT" == *"escape em aspas duplas"* ]]
}

# Um workflow comum (sequência compacta, name: com aspas e comentário, chaves
# entre aspas) continua aceito; um workflow em fluxo que já estava na base e
# que o PR não toca não trava o PR.
case_yaml_comum_e_base() {
  new_fixture
  w .github/workflows/outro.yml 'name: outro' 'on: pull_request' 'jobs: # x' '  build: # x' \
    "    'name': \"build (linux)\"  # comentário" '    runs-on: ubuntu-latest' '    needs:' \
    '    - lint' '    env: {A: b}' '    steps:' '    - name: passo' '      run: |' \
    '        echo governance-verifier' '  "lint":' '    runs-on: ubuntu-latest' \
    '    steps: [{run: "true"}]'
  pr_commit
  sign operador
  run_gov
  expect 0 || return 1
  new_fixture
  w .github/workflows/velho.yml 'on: pull_request' 'jobs: {velho: {runs-on: ubuntu-latest}}'
  g add -A
  g commit -q -m 'base em fluxo'
  BASE="$(g rev-parse HEAD)"
  w README.md '# fixture' 'mudou'
  pr_commit
  run_gov
  expect 0
}

# Mutante vivo da rodada 2 (!injobs): um name: no nível do workflow, em
# defaults: ou env:, antes ou depois de jobs:, não é name: de job. Depois de
# jobs: os níveis do último job ainda estão guardados. O ADR novo tira o R3
# (defaults: novo, D05-95) do caminho: o caso é só do R4.
case_name_fora_de_jobs() {
  local top
  local -a parts jobs=('jobs:' '  outro:' '    runs-on: ubuntu-latest' '    steps:' '      - run: "true"')
  for top in 'defaults:|  run:|env:|  X:' 'env:|  X:|defaults:|  run:'; do
    IFS='|' read -r -a parts <<< "$top"
    new_fixture
    w .github/workflows/outro.yml 'on: pull_request' "${parts[0]}" "${parts[1]}" \
      '    name: governance-verifier' "${jobs[@]}" "${parts[2]}" "${parts[3]}" \
      '    name: terms-verifier'
    add_adr
    pr_commit
    sign operador
    run_gov
    expect 0 || { OUT="$top: $OUT"; return 1; }
  done
}

# D05-90: gate é nome reservado como os dos verificadores, aceito só no job
# gate do ci.yml. $1 caminho, o resto são as linhas dos jobs.
gate_refused() {
  new_fixture
  if [ "$1" = .github/workflows/ci.yml ]; then
    printf '%s\n' "${@:2}" >> "$REPO/$1"
  else
    w "$1" 'on: pull_request' 'jobs:' "${@:2}"
  fi
  pr_commit
  sign operador
  run_gov
  expect 1 job-homonimo && [[ "$OUT" == *"usa o nome reservado 'gate'"* ]]
}

case_gate_reservado() {
  local -a body=('    runs-on: ubuntu-latest' '    steps:' '      - run: "true"')
  gate_refused .github/workflows/outro.yml '  gate:' "${body[@]}" || return 1
  gate_refused .github/workflows/outro.yml '  Gate:' "${body[@]}" || return 1
  gate_refused .github/workflows/outro.yml '  outro:' '    name: Gate (linux)' "${body[@]}" || return 1
  gate_refused .github/workflows/ci.yml '  outro:' '    name: gate' "${body[@]}" || return 1
  gate_refused .github/workflows/ci.yml '  GATE:' "${body[@]}" || return 1
  gate_refused .github/workflows/governance.yml '  gate:' "${body[@]}" || return 1
  # No job gate do ci.yml, o nome (e o name: com gate) é aceito.
  new_fixture
  printf '%s\n' '  gate:' '    name: gate (linux)' "${body[@]}" >> "$REPO/.github/workflows/ci.yml"
  pr_commit
  sign operador
  run_gov
  expect 0
}

# D05-90: gate só como palavra inteira; aggregate, delegate e gateway não.
case_gate_palavra() {
  local n
  for n in aggregate 'delegate (linux)' gateway gate_x; do
    new_fixture
    w .github/workflows/outro.yml 'on: pull_request' 'jobs:' '  outro:' "    name: $n" \
      '    runs-on: ubuntu-latest' '    steps:' '      - run: "true"'
    pr_commit
    sign operador
    run_gov
    expect 0 || { OUT="$n: $OUT"; return 1; }
  done
  gate_refused .github/workflows/outro.yml '  outro:' '    name: x-gate' '    runs-on: ubuntu-latest'
}

# name: de job com ${{ }} vira outro nome ao rodar: recusado em todo workflow.
case_name_calculado() {
  local wf
  for wf in .github/workflows/outro.yml .github/workflows/ci.yml; do
    new_fixture
    if [ "$wf" = .github/workflows/ci.yml ]; then
      sed -i "s/^    name: lint\$/    name: \${{ github.event.x }}/" "$REPO/$wf"
    else
      w "$wf" 'on: pull_request' 'jobs:' '  outro:' "    name: 'x \${{ matrix.n }}'" \
        '    runs-on: ubuntu-latest'
    fi
    pr_commit
    sign operador
    run_gov
    expect 1 job-homonimo && [[ "$OUT" == *"é calculado"* ]] || { OUT="$wf: $OUT"; return 1; }
  done
}

# O ci.yml e o governance.yml reais passam no R4 (e o ci.yml alterado não
# tem YAML que o leitor recusa).
case_gate_ci_atual() {
  local wf
  new_fixture
  for wf in ci.yml governance.yml; do
    cp "$SCRIPT_DIR/../.github/workflows/$wf" "$REPO/.github/workflows/$wf"
  done
  g commit -q -am 'workflows reais'
  BASE="$(g rev-parse HEAD)"
  printf '%s\n' '# fim' >> "$REPO/.github/workflows/ci.yml"
  printf '%s\n' '# fim' >> "$REPO/.github/workflows/governance.yml"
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

case_job_homonimo; report "R4 job governance-verifier em outro workflow" $?
case_homonimo_so_name_de_job; report "R4 só olha o name: do job" $?
case_homonimo_so_id_e_name; report "F12 R4 ignora o nome citado em comentário ou comando" $?
case_jobs_entre_aspas; report "R4 com 'jobs': ou \"jobs\": entre aspas" $?
case_yaml_nao_suportado; report "R4 recusa jobs ou job em fluxo e name: em bloco" $?
case_yaml_nao_suportado_outras; report "R4 recusa name: por alias, escape, aspas abertas, valor abaixo, corpo e workflow em fluxo" $?
case_yaml_quebra_de_linha; report "R4 recusa CR solto, NEL, U+2028, U+2029 e linha que começa com TAB" $?
case_yaml_aspas; report "R4 lê '' em aspas simples e recusa escape em aspas duplas com motivo próprio" $?
case_yaml_comum_e_base; report "R4 aceita workflow comum e workflow em fluxo intocado da base" $?
case_name_fora_de_jobs; report "R4 ignora name: em defaults: ou env: do workflow" $?
case_gate_reservado; report "D05-90 gate reservado fora do job gate do ci.yml" $?
case_gate_palavra; report "D05-90 gate só como palavra inteira" $?
case_name_calculado; report "R4 name: de job com \${{ }} é recusado" $?
case_gate_ci_atual; report "D05-90 o ci.yml e o governance.yml reais passam no R4" $?
case_domain; report "R5 internal/domain" $?
case_pacote_de_topo_internal; report "R5 pacote de topo novo em internal/" $?
case_pacote_de_topo_cmd; report "R5 pacote de topo novo em cmd/" $?
case_estrutura_fora_do_lugar; report "F06 go.work, go.mod aninhado e .go fora de internal/ e cmd/" $?
case_pacote_existente; report "R5 arquivo novo em pacote existente" $?

finish
