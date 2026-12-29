#!/usr/bin/env bash
# Testes do scripts/consumer-job.sh (ADR 0027, item 5), com repositório
# temporário e gh falso, e dos passos do e2e.yml que o alimentam. Nenhum
# acesso à rede.
set -uo pipefail

# shellcheck source=/dev/null # repositório de teste do verificador
source "$(dirname -- "${BASH_SOURCE[0]}")/check-consumer_testlib.sh"
# shellcheck source-path=SCRIPTDIR source=consumer-job_testlib.sh
source "$SCRIPT_DIR/consumer-job_testlib.sh"
# shellcheck source=/dev/null # a saída real do run.sh do container
source "$SCRIPT_DIR/consumer-job-real_testlib.sh"

E2E_YML="$SCRIPT_DIR/../.github/workflows/e2e.yml"
case_completo() {
  new_pr
  expect_job 0 '1 par'
}

# O evento traz o corpo certo e a API não: vale a API.
case_corpo_da_api() {
  new_pr
  event $'Consumidor: app-a-redis\nProva: container/redis_responde'
  api 'sem par'
  expect_job 1 'nenhum par' || return 1
  jq '.body = null' "$WORK/pr.json" > "$WORK/nulo" && mv "$WORK/nulo" "$WORK/pr.json"
  expect_job 1 'nenhum par'
}

case_corpo_hostil() {
  new_pr
  api $'$(touch pwned)`touch pwned`\nConsumidor: $(touch pwned)\nProva: x/y'
  expect_job 1 'id inválido' || return 1
  [[ ! -e "$WORK/pwned" && ! -e "$REPO/pwned" ]]
}

case_api_falha() {
  new_pr
  ENVS=(GH_FAIL=1)
  expect_job 2 'API falhou' || return 1
  ENVS=()
  printf '{}' > "$WORK/pr.json"
  expect_job 2 'API não tem' || return 1
  api x
  jq 'del(.body)' "$WORK/pr.json" > "$WORK/sem" && mv "$WORK/sem" "$WORK/pr.json"
  expect_job 2 'não tem o corpo'
}

case_pr_andou() {
  new_pr
  pr_json "$BASE" "$BASE" main x > "$WORK/pr.json"
  expect_job 2 'outro head' || return 1
  pr_json "$HEAD" "$BASE" outra x > "$WORK/pr.json"
  expect_job 2 'mudou de branch de base'
}

case_fora_de_pr() {
  new_pr
  rm -r "$ART"
  ENVS=(GITHUB_EVENT_NAME=push RESULT_LINUX=failure)
  expect_job 0 'nada a conferir' || return 1
  ENVS=(GITHUB_EVENT_NAME=)
  expect_job 2 'GITHUB_EVENT_NAME'
}

# Também no PR sem funcionalidade: o e2e que não passou nunca deixa verde.
case_e2e_sem_sucesso() {
  local job result
  new_pr README.md
  expect_job 0 'sem funcionalidade' || return 1
  for job in RESULT_LINUX RESULT_WSL; do
    for result in failure cancelled skipped ''; do
      ENVS=("$job=$result")
      expect_job 2 'não em success' || return 1
    done
  done
}

case_sem_artefato() {
  local kind
  new_pr README.md && rm -r "$ART" && expect_job 2 'falta a saída do e2e-linux' || return 1
  for kind in linux wsl; do
    new_pr README.md
    rm -r "$ART/casos-$kind-$RUN"
    expect_job 2 "falta a saída do e2e-$kind" || return 1
    mkdir "$ART/casos-$kind-$RUN"
    : > "$ART/casos-$kind-$RUN/casos-$kind.txt"
    expect_job 2 "falta a saída do e2e-$kind" || return 1
  done
}

# De outra execução, ou link para fora da pasta.
case_artefato_que_nao_serve() {
  new_pr
  mv "$ART/casos-linux-$RUN" "$ART/casos-linux-4241"
  expect_job 2 'falta a saída do e2e-linux desta execução' || return 1
  new_pr
  mv "$ART/casos-wsl-$RUN/casos-wsl.txt" "$WORK/fora"
  ln -s "$WORK/fora" "$ART/casos-wsl-$RUN/casos-wsl.txt"
  expect_job 2 'falta a saída do e2e-wsl'
}

# Vazia é 2 mesmo no PR sem funcionalidade; um ambiente só com casos basta.
case_lista_vazia() {
  new_pr README.md
  artifact wsl 'e2e/windows: suíte passou'
  expect_job 0 || return 1
  artifact linux '    x_test.go:1: caso container/c consumidores=app-a-redis'
  expect_job 2 'lista de casos do e2e está vazia'
}

case_linha_invalida() {
  local line
  new_pr
  for line in 'caso wsl/c consumidores=app-a-redis' 'caso container/c consumidores=' \
    'caso container/c consumidores=app-a-redis FAIL' 'caso container/c d consumidores=a' \
    "$LINE"$'\r'; do
    artifact linux "$line"
    expect_job 2 'linha de caso inválida' || return 1
  done
  artifact linux "$LINE"$'\n'"$LINE"
  expect_job 2 'caso repetido'
}

# A saída real do run.sh do container, com as linhas dos dois usuários: todas
# chegam ao verificador, e um PR prova com a de container-dono.
case_saida_real() {
  local want
  new_pr
  want="$(grep -c '^caso container-dono/' <<< "$REAL_OUTPUT")"
  [[ "$want" -eq 16 ]] || { echo "  a saída real tem $want linhas de caso"; return 1; }
  artifact linux "$REAL_OUTPUT"
  api $'Consumidor: app-a-site\nProva: container-dono/site_com_cadeado'
  expect_job 0 '1 par' || return 1
  api $'Consumidor: app-a-redis\nProva: container-dono/umask_fechada'
  expect_job 0 '1 par' || return 1
  # O ambiente faz parte da prova: o mesmo nome no outro não serve.
  api $'Consumidor: app-a-site\nProva: container/site_com_cadeado'
  expect_job 1 'caso não rodou ou não passou: container/site_com_cadeado'
}

# O nome repetido é recusado também de um ambiente para o outro, e só os dois do
# container servem, inteiros.
case_dois_ambientes() {
  local env
  new_pr
  artifact linux "$LINE"$'\ncaso container-dono/outro consumidores=app-a-site'
  expect_job 0 '1 par' || return 1
  artifact linux "$LINE"$'\ncaso container-dono/redis_responde consumidores=app-a-redis'
  expect_job 2 'caso repetido' || return 1
  for env in container-don container-dono2 xcontainer windows wsl container-; do
    artifact linux "$LINE"$'\n'"caso $env/outro consumidores=app-a-site"
    expect_job 2 'linha de caso inválida' || { echo "  $env"; return 1; }
  done
  artifact linux "$LINE"
  artifact wsl 'caso container-dono/outro consumidores=app-a-site'
  expect_job 2 'linha de caso inválida na saída do e2e-wsl'
}

# A base andou depois do ramo: o que entrou nela não é do PR.
case_base_andou() {
  new_pr README.md
  "${GIT[@]}" -C "$REPO" checkout -q main
  change catalog/outro.toml
  merge_onto main
  expect_job 0 'sem funcionalidade'
}

case_checkout_no_head() {
  new_pr
  "${GIT[@]}" -C "$REPO" checkout -q --detach "$HEAD"
  expect_job 0 '1 par' || return 1
  api 'sem par'
  expect_job 1 'nenhum par'
}

# Checkout que não é o PR daria "sem funcionalidade" e sairia 0.
case_checkout_errado() {
  new_pr
  "${GIT[@]}" -C "$REPO" checkout -q --detach "$BASE"
  expect_job 2 'não é o commit do PR' || return 1
  ENVS=(GITHUB_SHA="$BASE")
  expect_job 2 'não é o merge do head' || return 1
  ENVS=()
  "${GIT[@]}" -C "$REPO" checkout -q --detach "$MERGE"
  change outro.txt
  expect_job 2 'não é o commit do PR' || return 1
  ENVS=(GITHUB_SHA="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)")
  expect_job 2 'não é o merge do head'
}

# O merge de outra branch sobre a base certa também não é o PR.
case_merge_de_outra_branch() {
  local head
  new_pr
  head="$HEAD"
  "${GIT[@]}" -C "$REPO" checkout -q -b outra "$BASE"
  change README.md
  HEAD="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)"
  merge_onto "$BASE"
  HEAD="$head"
  expect_job 2 'não é o merge do head'
}

case_base_errada() {
  new_pr
  BASE="$HEAD"
  event x
  "${GIT[@]}" -C "$REPO" checkout -q --detach "$HEAD"
  expect_job 2 'já está na base' || return 1
  "${GIT[@]}" -C "$REPO" checkout -q --detach "$MERGE"
  expect_job 2 'não é sobre a base' || return 1
  BASE=0000000000000000000000000000000000000000
  event x
  expect_job 2 'base do PR não está no checkout'
}

case_evento_ruim() {
  local filter
  new_pr
  for filter in '.pull_request.number = "7; x"' '.pull_request.number = -1' 'del(.pull_request)' \
    '.pull_request.head.sha = "HEAD"' '.pull_request.base.sha = null' '.pull_request.base.ref = ""'; do
    event x
    jq "$filter" "$EVENT" > "$WORK/ruim" && mv "$WORK/ruim" "$EVENT"
    expect_job 2 'evento' || { echo "  $filter"; return 1; }
  done
  rm "$EVENT"
  expect_job 2 'GITHUB_EVENT_PATH' || return 1
  [[ ! -e "$WORK/gh.log" ]]
}

# O check-consumer.sh que morre com outro código não vira 0 nem 1.
case_verificador_quebrado() {
  new_pr
  printf 'exit 7\n' > "$REPO/scripts/check-consumer.sh"
  expect_job 2
}

case_uso() {
  new_pr
  ! bash "$REPO/scripts/consumer-job.sh" 2> "$WORK/err" || return 1
  [[ "$(<"$WORK/err")" == *'uso: consumer-job.sh'* ]]
}

# As linhas de um job do e2e.yml, sem os comentários.
job_lines() { # <id>
  awk -v id="$1" '/^ *#/ { next } /^  [^ ]/ { on = ($0 == "  " id ":") } on' "$E2E_YML"
}

# O bloco "run: |" do passo do e2e-linux, rodado como o GitHub o roda sem
# "shell:" (bash -e, sem pipefail): o código é o do run.sh.
case_passo_do_linux() {
  local script code rc
  script="$(job_lines e2e-linux | awk '/^        run: \|$/ { on = 1; next } on && !/^          / { exit } on')"
  [[ "$script" == *e2e/linux/run.sh* ]] || return 1
  new_repo
  mkdir -p "$WORK/co/e2e/linux"
  printf '%s\n' "$script" > "$WORK/passo.sh"
  for code in 0 1 2; do
    printf 'echo caso; echo ruido >&2; exit %s\n' "$code" > "$WORK/co/e2e/linux/run.sh"
    rc=0
    (cd "$WORK/co" && RUNNER_TEMP="$WORK" bash -e "$WORK/passo.sh") > /dev/null 2>&1 || rc=$?
    [[ "$rc" -eq "$code" && "$(<"$WORK/casos-linux.txt")" == caso ]] ||
      { echo "  run.sh saiu $code, o passo saiu $rc"; return 1; }
  done
}

# O job <id> inteiro, tirados os SHA das actions, é o texto do stdin: chave a
# mais, a menos ou outra permissão muda o texto.
same_job() { # <id>
  local got want
  got="$(job_lines "$1" | sed -E 's/@[0-9a-f]{40} # v[0-9.]+$/@SHA/')"
  want="$(cat)"
  [[ "$got" == "$want" ]] || { diff <(printf '%s\n' "$want") <(printf '%s\n' "$got"); return 1; }
}

case_job_do_linux() {
  same_job e2e-linux << 'EOF'
  e2e-linux:
    name: e2e-linux
    runs-on: ubuntu-26.04
    timeout-minutes: 65
    steps:
      - uses: actions/checkout@SHA
        with:
          persist-credentials: false
      - uses: actions/cache@SHA
        with:
          path: .tools/cache
          key: tools-${{ runner.os }}-${{ hashFiles('scripts/tools.versions') }}
      - run: bash scripts/tools.sh
      - name: rodar o e2e
        run: |
          set -o pipefail
          bash e2e/linux/run.sh | tee "$RUNNER_TEMP/casos-linux.txt"
      - name: publicar a saída
        uses: actions/upload-artifact@SHA
        with:
          name: casos-linux-${{ github.run_id }}
          path: ${{ runner.temp }}/casos-linux.txt
          if-no-files-found: error
          overwrite: true
EOF
}

# O artefato com o nome e o arquivo que cada job publica no e2e.yml é o que o
# consumer-job.sh acha.
case_nome_do_artefato() {
  local kind name path
  new_pr
  for kind in linux wsl; do
    read -r name path <<< "$(job_lines "e2e-$kind" | awk -v run="$RUN" '
      /uses: actions\/upload-artifact@/ { on = 1 }
      on && $1 == "name:" { sub(/\$\{\{ github\.run_id \}\}/, run); name = $2 }
      on && $1 == "path:" { path = $NF }
      END { print name, path }')"
    mv "$ART/casos-$kind-$RUN" "$WORK/saida-$kind"
    mkdir "$ART/${name:-sem-nome}"
    mv "$WORK/saida-$kind/casos-$kind.txt" "$ART/${name:-sem-nome}/${path##*/}"
  done
  expect_job 0 '1 par'
}

# Nada do PR entra por expressão.
case_job_do_workflow() {
  same_job consumidor << 'EOF'
  consumidor:
    name: consumidor
    needs: [e2e-linux, e2e-wsl]
    if: always()
    runs-on: ubuntu-26.04
    timeout-minutes: 10
    permissions:
      contents: read
      pull-requests: read
    steps:
      - uses: actions/checkout@SHA
        with:
          persist-credentials: false
          fetch-depth: 0
      - uses: actions/download-artifact@SHA
        with:
          pattern: casos-*
          path: ${{ runner.temp }}/casos
      - name: conferir o consumidor
        env:
          GH_TOKEN: ${{ github.token }}
          RESULT_LINUX: ${{ needs.e2e-linux.result }}
          RESULT_WSL: ${{ needs.e2e-wsl.result }}
        run: bash scripts/consumer-job.sh --artifacts "$RUNNER_TEMP/casos"
EOF
}

for c in completo corpo_da_api corpo_hostil api_falha pr_andou fora_de_pr e2e_sem_sucesso \
  sem_artefato artefato_que_nao_serve lista_vazia linha_invalida saida_real dois_ambientes \
  base_andou checkout_no_head checkout_errado merge_de_outra_branch \
  base_errada evento_ruim verificador_quebrado uso passo_do_linux job_do_linux \
  nome_do_artefato job_do_workflow; do
  "case_$c"
  report "$c" $?
done
finish
