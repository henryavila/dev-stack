#!/usr/bin/env bash
# Testes de comportamento de scripts/gate.sh: verificadores, --ci, shellcheck
# e testes de scripts/. Cada caso monta um repositório git temporário com uma
# cópia do gate e verificadores falsos (gate_testlib.sh).
# Os casos de Go ficam em gate-go_test.sh; os de pacotes permitidos, em
# gate-packages_test.sh; os de hooks, em hooks_test.sh.
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do gate, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/gate_testlib.sh"

case_todos_zero() {
  local c
  new_repo
  run_gate
  [[ "$STATUS" -eq 0 ]] || return 1
  for c in "${CHECKS[@]}"; do
    called "$c" && step_is "$c" 0 || return 1
  done
}

case_um_achado() {
  new_repo
  fake_check check-limits.sh 1
  run_gate
  [[ "$STATUS" -eq 1 ]] && step_is check-limits.sh 1
}

case_um_incompleto() {
  new_repo
  fake_check check-coverage.sh 2
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is check-coverage.sh 2
}

case_um_ausente() {
  new_repo
  rm "$REPO/scripts/check-nongoals.sh"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is check-nongoals.sh 2
}

# Os dois verificadores da camada de IA (ADR 0013) contam como os outros.
case_verificadores_de_ia() {
  local c code
  for c in ai-context-lint.sh adversarial-review.sh; do
    for code in 1 2; do
      new_repo
      fake_check "$c" "$code"
      run_gate
      { [[ "$STATUS" -eq "$code" ]] && step_is "$c" "$code"; } || { echo "  $c com $code: $STATUS"; return 1; }
    done
  done
}

# Um que falha não impede os outros; 2 vence 1 no código final.
case_falha_nao_para() {
  local c
  new_repo
  fake_check check-terms.sh 1
  fake_check check-limits.sh 3
  run_gate
  [[ "$STATUS" -eq 2 ]] || return 1
  for c in "${CHECKS[@]}"; do
    called "$c" || return 1
  done
  step_is check-terms.sh 1 && step_is check-limits.sh 3 && lint_is 0
}

case_sem_pacote_go() {
  local s
  new_repo
  run_gate
  [[ "$STATUS" -eq 0 ]] || return 1
  for s in "go vet (linux)" "go vet (darwin)" "go vet (windows)" "go test" \
    "golangci-lint (linux)" "golangci-lint (darwin)" "golangci-lint (windows)"; do
    step_is "$s" 0 || return 1
    [[ "$OUT" == *"== $s"$'\n'"sem pacotes Go"$'\n'* ]] || return 1
  done
}

case_ferramenta_ausente() {
  new_repo
  rm "$REPO/.tools"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is shellcheck 2 && step_is "go vet (linux)" 2 &&
    [[ "$ERR" == *"scripts/tools.sh"* ]]
}

# A raiz é a pasta acima do script; ela precisa ser a raiz de um repositório.
case_raiz_invalida() {
  local d
  new_dir d
  mkdir -p "$d/scripts"
  cp "$SCRIPT_DIR/gate.sh" "$d/scripts/gate.sh"
  STATUS=0
  (cd "$d" && bash scripts/gate.sh > /dev/null 2>&1) || STATUS=$?
  [[ "$STATUS" -eq 2 ]] || return 1
  new_repo
  mkdir -p "$REPO/sub/scripts"
  cp "$SCRIPT_DIR/gate.sh" "$REPO/sub/scripts/gate.sh"
  STATUS=0
  (cd "$REPO/sub" && bash scripts/gate.sh > /dev/null 2>&1) || STATUS=$?
  [[ "$STATUS" -eq 2 ]]
}

# --ci pula só o check-terms; sem --ci, falta de lista é 2 (falha fechada).
case_ci_sem_lista() {
  new_repo
  cp "$SCRIPT_DIR/check-terms.sh" "$REPO/scripts/check-terms.sh"
  gate_env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$MARKS/sem-lista.txt" \
    GITHUB_ACTIONS=true
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is check-terms.sh 2 || return 1
  run_gate --ci
  [[ "$STATUS" -eq 0 ]] && step_is check-limits.sh 0 && called check-limits.sh &&
    [[ "$OUT" == *$'\n'"check-terms: SKIP (roda no job terms-verifier, pull_request_target)"$'\n'* ]] &&
    ! step_is check-terms.sh 2
}

# --ci fora da CI sai 2 sem rodar nenhum passo.
case_ci_fora_da_ci() {
  local v
  new_repo
  for v in "-u GITHUB_ACTIONS" GITHUB_ACTIONS=false GITHUB_ACTIONS=; do
    # shellcheck disable=SC2086 # "-u GITHUB_ACTIONS" são dois argumentos do env
    gate_env $v
    run_gate --ci
    [[ "$STATUS" -eq 2 && "$OUT" != *"== "* ]] || return 1
    [[ "$ERR" == *"--ci só roda na CI (GITHUB_ACTIONS=true)"* ]] || return 1
  done
}

case_flag_desconhecida() {
  new_repo
  run_gate --nao-existe
  [[ "$STATUS" -eq 2 && "$OUT" != *"== "* ]] || return 1
  run_gate --ci --nao-existe
  [[ "$STATUS" -eq 2 && "$OUT" != *"== "* ]]
}

# A CI roda código do PR: nenhum segredo pode ir para o workflow.
case_ci_sem_segredo() {
  local yml
  yml="$(<"$ROOT/.github/workflows/ci.yml")" || return 1
  local re='(^|[^[:alnum:]_])secrets([^[:alnum:]_]|$)'
  [[ "$yml" != *FORBIDDEN_TERMS* && ! "$yml" =~ $re ]]
}

# D05-19: o job gate do ci.yml e os dois jobs do governance.yml fixam a
# mesma imagem do runner; nenhum usa um rótulo móvel (-latest). O texto é
# lido sem parser YAML, por isso tudo que foge da forma simples é achado:
#   - linha fora de comentário que tem runs-on (sem aspas, entre aspas, com
#     tag ou chave complexa) e não é `runs-on: <imagem>` com a imagem na
#     mesma linha, sem aspas, lista nem expressão;
#   - chave entre aspas com escape (\) ou chave com tag (!), que podem
#     esconder um runs-on.
same_runner_image() { # <ci.yml> <governance.yml>
  local i line images=""
  local -a count=(0 0) files=("$1" "$2")
  local re='^ +runs-on: ([A-Za-z0-9.-]+)( +#.*)?$'
  local escaped='^[[:space:]]*(-[[:space:]]+)?"([^"\\]|\\.)*\\([^"\\]|\\.)*"[[:space:]]*:'
  local tagged='^[[:space:]]*(-[[:space:]]+)?(\?[[:space:]]+)?![^[:space:]]*[[:space:]]+[^[:space:]]+[[:space:]]*:'
  for i in 0 1; do
    while IFS= read -r line || [[ -n "$line" ]]; do
      [[ ! "$line" =~ ^[[:space:]]*# ]] || continue
      if [[ "$line" =~ $escaped || "$line" =~ $tagged ]]; then
        printf '  chave com escape ou tag: %q\n' "$line"
        return 1
      fi
      [[ "$line" == *runs-on* ]] || continue
      [[ "$line" =~ $re ]] || { printf '  runs-on fora da forma simples: %q\n' "$line"; return 1; }
      images+="${BASH_REMATCH[1]}"$'\n'
      count[i]=$((count[i] + 1))
    done < "${files[i]}"
  done
  images="$(printf '%s' "$images" | sort -u)"
  [[ "${count[0]}" -ge 1 && "${count[1]}" -eq 2 ]] || { echo "  runs-on: ${count[*]}"; return 1; }
  [[ "$images" != *$'\n'* && "$images" == ubuntu-* && "$images" != *-latest ]] ||
    { printf '  imagens: %q\n' "$images"; return 1; }
}

case_imagem_fixada() {
  same_runner_image "$ROOT/.github/workflows/ci.yml" "$ROOT/.github/workflows/governance.yml"
}

# F6, R2 e R5: cada variante fica num segundo job do ci.yml, ao lado de um
# job gate válido, para a recusa vir da linha e não da contagem. Lista em
# bloco, só comentário, lista, expressão, aspas no valor, espaço antes do
# ":", chave entre aspas, com tag, complexa ou em mapa de fluxo, escape numa
# chave, -latest e outra imagem são achados; governance.yml com um job só
# também. O controle, com comentários e um valor com aspas e \ fora de
# chave, passa.
case_imagem_fixada_recusa() {
  local d v
  local gov=$'jobs:\n  a:\n    runs-on: ubuntu-26.04 # fixada\n  b:\n    # runs-on: outra\n    runs-on: ubuntu-26.04\n'
  local ci=$'jobs:\n  gate:\n    runs-on: ubuntu-26.04\n    steps:\n      - run: echo "a\\tb"\n'
  local -a bad=($'runs-on:\n      - ubuntu-26.04' 'runs-on: # ubuntu-26.04' 'runs-on: [ubuntu-26.04]'
    "runs-on: \${{ matrix.os }}" 'runs-on: "ubuntu-26.04"' 'runs-on : ubuntu-26.04'
    '"runs-on": ubuntu-latest' "'runs-on': ubuntu-latest" '!!str runs-on: ubuntu-latest'
    '? runs-on' '{runs-on: ubuntu-latest}' 'runs-on: *imagem' '"runs\u002Don": ubuntu-latest'
    '"run\x73-on": ubuntu-latest' '!!str "x": y' 'runs-on: ubuntu-latest' 'runs-on: ubuntu-24.04')
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  printf '%s' "$ci" > "$d/ci.yml"
  printf '%s' "$gov" > "$d/governance.yml"
  same_runner_image "$d/ci.yml" "$d/governance.yml" > /dev/null || { echo "  controle"; return 1; }
  printf '%s' "${gov%    runs-on: ubuntu-26.04$'\n'}" > "$d/governance.yml"
  ! same_runner_image "$d/ci.yml" "$d/governance.yml" > /dev/null || { echo "  um job só"; return 1; }
  printf '%s' "$gov" > "$d/governance.yml"
  for v in "${bad[@]}"; do
    printf '%s  outro:\n    %s\n' "$ci" "$v" > "$d/ci.yml"
    ! same_runner_image "$d/ci.yml" "$d/governance.yml" > /dev/null || { printf '  aceitou %q\n' "$v"; return 1; }
  done
}

case_testes_de_scripts() {
  new_repo
  printf '#!/usr/bin/env bash\nexit 1\n' > "$REPO/scripts/falha_test.sh"
  printf '#!/usr/bin/env bash\nexit 0\n' > "$REPO/scripts/passa_test.sh"
  git -C "$REPO" add scripts/falha_test.sh scripts/passa_test.sh
  run_gate
  [[ "$STATUS" -eq 1 ]] && step_is "teste scripts/falha_test.sh" 1 &&
    step_is "teste scripts/passa_test.sh" 0
}

# D05-24: *_test.sh em subpasta de scripts/ nunca rodaria; é achado (1),
# com a mensagem de onde o teste deve ficar, e não roda como teste.
case_teste_em_subpasta() {
  local f
  new_repo
  run_gate
  [[ "$STATUS" -eq 0 ]] && step_is "testes fora da raiz de scripts/" 0 || return 1
  for f in terms/x_test.sh gate/sub/y_test.sh hooks/z_test.sh; do
    mkdir -p "$REPO/scripts/$(dirname "$f")"
    printf '#!/usr/bin/env bash\nexit 0\n' > "$REPO/scripts/$f"
    git -C "$REPO" add "scripts/$f"
  done
  run_gate
  [[ "$STATUS" -eq 1 ]] && step_is "testes fora da raiz de scripts/" 1 || return 1
  for f in terms/x_test.sh gate/sub/y_test.sh hooks/z_test.sh; do
    [[ "$OUT" == *$'\n'"scripts/$f: teste em subpasta de scripts/ não roda; mova para a raiz de scripts/"$'\n'* ]] ||
      { echo "  sem achado para $f"; return 1; }
    ! step_is "teste scripts/$f" 0 || return 1
  done
  [[ "$OUT" == *$'\n'"total: 3 achado(s)"$'\n'* ]]
}

add_file() { # <arquivo> <conteúdo, com escapes de printf %b>
  mkdir -p "$REPO/$(dirname "$1")"
  printf '%b' "$2" > "$REPO/$1"
  git -C "$REPO" add -- "$1"
}

# O passo do shellcheck acha o arquivo; <arquivo> <conteúdo>.
shellcheck_finds() {
  new_repo
  add_file "$1" "$2"
  run_gate
  [[ "$STATUS" -eq 1 ]] && step_is shellcheck 1 && [[ "$OUT" == *"In $1 line"* ]]
}

# Um .shellcheckrc rastreado não desliga o shellcheck do gate.
case_shellcheck_norc() {
  new_repo
  add_file .shellcheckrc 'disable=all\n'
  add_file outro/ruim.sh "echo \$1\\n"
  run_gate
  [[ "$STATUS" -eq 1 ]] && step_is shellcheck 1 && [[ "$OUT" == *"In outro/ruim.sh line"* ]]
}

# Sem shebang: só a extensão .sh o leva ao shellcheck.
case_shellcheck_sh_fora_de_scripts() {
  shellcheck_finds outro/ruim.sh "echo \$1\\n"
}

# Hook sem extensão nem shebang: só o caminho scripts/hooks/ o pega.
case_shellcheck_hook() {
  shellcheck_finds scripts/hooks/pre-commit "echo \$1\\n"
}

case_shellcheck_shebang() {
  local s n=0
  for s in '#!/bin/sh' '#!/bin/bash' '#!/usr/bin/env bash' '#!/usr/bin/env sh' \
    '#!/usr/bin/bash' '#! /bin/bash' '#!/usr/bin/env -S bash -eu' '#!/bin/dash' '#!/bin/ksh' \
    '#!/usr/bin/env -Sbash' '#!/usr/bin/env VAR=1 bash' '\357\273\277#!/bin/bash' \
    '#!/opt/ferramentas/versao-com-nome-bem-comprido/e-mais-uma-pasta/bin/bash'; do
    n=$((n + 1))
    shellcheck_finds "bin/ferramenta$n" "$s\\necho \$1\\n" || return 1
  done
}

# F5: arquivo rastreado que não pode ser lido deixa o shellcheck incompleto.
case_shellcheck_ilegivel() {
  new_repo
  add_file bin/ferramenta '#!/bin/bash\necho ok\n'
  chmod 000 "$REPO/bin/ferramenta"
  run_gate
  chmod 644 "$REPO/bin/ferramenta"
  [[ "$STATUS" -eq 2 ]] && step_is shellcheck 2 && [[ "$ERR" == *"não foi possível classificar o shebang de bin/ferramenta"* ]]
}

# R1: env com opção que a biblioteca não conhece deixa o shellcheck em 2, em
# vez de adivinhar.
case_shellcheck_env_desconhecido() {
  new_repo
  add_file bin/ferramenta '#!/usr/bin/env --nova-opcao bash\necho ok\n'
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is shellcheck 2 && [[ "$ERR" == *"shebang de bin/ferramenta"* ]]
}

# Sem scripts/shell/shebang.sh, o gate sai 2 antes de qualquer passo.
case_sem_biblioteca_shebang() {
  new_repo
  rm -r "$REPO/scripts/shell"
  run_gate
  [[ "$STATUS" -eq 2 && "$OUT" != *"== "* && "$ERR" == *"scripts/shell/shebang.sh"* ]]
}

# Shebang de outra linguagem (e zsh, que o shellcheck não suporta) não vai
# para o shellcheck. R1: pwsh, xonsh e ssh-agent também não, e o PowerShell
# é classificado pela extensão antes do shebang, como no check-limits.
case_shellcheck_outro_shebang() {
  new_repo
  add_file bin/ferramenta '#!/usr/bin/env python3\nprint("x")\n'
  add_file bin/z "#!/bin/zsh\\necho \$1\\n"
  add_file bin/p "#!/usr/bin/env pwsh\\necho \$1\\n"
  add_file bin/x "#!/usr/bin/xonsh\\necho \$1\\n"
  add_file bin/a "#!/usr/bin/ssh-agent bash\\necho \$1\\n"
  add_file win/instala.ps1 "#!/usr/bin/env pwsh\\necho \$1\\n"
  add_file win/Modulo.PSM1 "#!/bin/bash\\necho \$1\\n"
  add_file LEIA 'texto sem shebang\n'
  run_gate
  [[ "$STATUS" -eq 0 ]] && step_is shellcheck 0
}

case_todos_zero; report "verificadores 0 dão 0" $?
case_um_achado; report "um verificador 1 dá 1" $?
case_um_incompleto; report "um verificador 2 dá 2" $?
case_um_ausente; report "verificador ausente dá 2" $?
case_verificadores_de_ia; report "ai-context-lint e adversarial-review: 1 dá 1 e 2 dá 2" $?
case_falha_nao_para; report "falha não impede os outros passos" $?
case_sem_pacote_go; report "módulo sem pacote Go passa" $?
case_ferramenta_ausente; report "ferramenta ausente dá 2" $?
case_raiz_invalida; report "raiz que não é de repositório git dá 2" $?
case_ci_sem_lista; report "--ci pula só o check-terms; sem --ci, sem lista dá 2" $?
case_ci_fora_da_ci; report "--ci fora da CI dá 2" $?
case_flag_desconhecida; report "flag desconhecida dá 2" $?
case_ci_sem_segredo; report "ci.yml sem FORBIDDEN_TERMS nem o token secrets" $?
case_imagem_fixada; report "ci.yml e governance.yml fixam a mesma imagem, sem -latest" $?
case_imagem_fixada_recusa; report "runs-on sem imagem na linha, -latest ou imagens diferentes são achado" $?
case_testes_de_scripts; report "testes de scripts rodam" $?
case_teste_em_subpasta; report "teste em subpasta de scripts/ é achado" $?
case_shellcheck_sh_fora_de_scripts; report "shellcheck pega .sh fora de scripts/" $?
case_shellcheck_norc; report "shellcheck ignora .shellcheckrc rastreado" $?
case_shellcheck_hook; report "shellcheck pega hook sem extensão" $?
case_shellcheck_shebang; report "shellcheck pega shebang de sh e bash" $?
case_shellcheck_outro_shebang; report "shellcheck ignora outro shebang e PowerShell pela extensão" $?
case_shellcheck_ilegivel; report "arquivo ilegível deixa o shellcheck em 2" $?
case_shellcheck_env_desconhecido; report "opção desconhecida do env deixa o shellcheck em 2" $?
case_sem_biblioteca_shebang; report "sem scripts/shell/shebang.sh dá 2" $?
finish
