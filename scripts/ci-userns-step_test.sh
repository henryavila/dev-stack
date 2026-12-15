#!/usr/bin/env bash
# Teste estrutural do passo do scripts/ci-userns.sh no .github/workflows/ci.yml
# (ADR 0014; D05-82 no ADR 0019): o passo está no job gate, antes do
# "bash scripts/gate.sh --ci", e não está desligado nem desviado.
#
# Leitura textual, sem parser YAML (o gate não tem um):
#   - job é chave de dois espaços sob "jobs:";
#   - passo é item "- " na indentação do primeiro item sob o "steps:" do job;
#   - a coluna das chaves do passo é a do primeiro caractere depois do "- "
#     (em "-   run: x", a do "r"); as chaves são a da linha do item e as das
#     linhas seguintes nessa coluna; linha mais funda (sob "with:", por
#     exemplo) não é do passo;
#   - chave é texto que casa com ^[A-Za-z0-9_-]+: ; linha do passo que não
#     casa ("if" entre aspas, a merge key "<<: *x", linha entre o "- " e a
#     coluna das chaves) conta como chave desconhecida, "?";
#   - o comando é o valor do "run:" do passo, de uma linha só.
# O passo do ci-userns.sh só vale com as chaves "run" e "name": "if",
# "continue-on-error", "working-directory", "env", "shell", "?" e qualquer
# outra o recusam. Passo em fluxo ("- {run: x}") ou "run: |" de várias
# linhas não é reconhecido, e o caso falha fechado.
set -uo pipefail
unset CDPATH

ROOT="$(cd "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)" || exit 2
CI_YML="$ROOT/.github/workflows/ci.yml"
USERNS_STEP="bash scripts/ci-userns.sh"
GATE_STEP="bash scripts/gate.sh --ci"

TMP="$(mktemp -d)" || exit 2
trap 'rm -rf "$TMP"' EXIT
FAILED=0

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

# Passos do ci.yml, um por linha, na ordem: "<job><TAB><run><TAB><chaves>",
# com as chaves do passo separadas por vírgula. Passo sem "run:" não sai.
ci_steps() { # <ci.yml>
  awk '
    function flush() {
      if (job != "" && run != "") print job "\t" run "\t" keys
      run = ""; keys = ""; instep = 0
    }
    function addkey(line,   k, v) {
      k = line
      sub(/^[ ]*(-[ ]+)?/, "", k)
      if (k !~ /^[A-Za-z0-9_-]+:/) k = "?"
      sub(/:.*/, "", k)
      keys = keys (keys == "" ? "" : ",") k
      if (k != "run") return
      v = line
      sub(/^[ ]*(-[ ]+)?run:[ ]*/, "", v)
      sub(/[ \t\r]+$/, "", v)
      run = (v == "" ? "|" : v)
    }
    /^jobs:[ \t]*$/ { flush(); injobs = 1; job = ""; next }
    /^[^ \t#]/ { flush(); injobs = 0 }
    !injobs || /^[ \t]*(#.*)?$/ { next }
    /^  [A-Za-z0-9_-]+:[ \t]*$/ {
      flush(); job = $1; sub(/:$/, "", job); sind = -1; iind = -1; next
    }
    job == "" { next }
    {
      match($0, /^ */); ind = RLENGTH
      if ($0 ~ /^ *steps:[ \t]*$/) { flush(); sind = ind; iind = -1; next }
      if (sind < 0) next
      if (ind <= sind) { flush(); sind = -1; next }
      if ($0 ~ /^ *-[ ]/ && (iind < 0 || ind == iind)) {
        iind = ind; flush(); instep = 1
        match($0, /^ *-[ ]+/); kcol = RLENGTH
        addkey($0); next
      }
      if (!instep || ind > kcol) next
      if (ind == kcol) addkey($0)
      else addkey("?")
    }
    END { flush() }
  ' "$1"
}

# 0 se o job gate tem o passo do ci-userns.sh, só com run e name, antes do
# passo do gate.sh --ci.
ci_userns_before_gate() { # <ci.yml>
  local steps job run keys i=0 userns=-1 gate=-1
  steps="$(ci_steps "$1")" || return 2
  while IFS=$'\t' read -r job run keys; do
    [[ "$job" == gate ]] || continue
    i=$((i + 1))
    case "$run" in
      "$USERNS_STEP")
        [[ ",$keys," =~ ^(,(run|name))+,$ ]] || return 1
        [[ "$userns" -lt 0 ]] && userns=$i ;;
      "$GATE_STEP") [[ "$gate" -lt 0 ]] && gate=$i ;;
    esac
  done <<< "$steps"
  [[ "$userns" -gt 0 && "$gate" -gt 0 && "$userns" -lt "$gate" ]]
}

# Cópia do ci.yml real com a linha do passo trocada pelo texto de $REPL
# (vazio apaga). Imprime o caminho.
mutant() { # <nome>
  local m="$TMP/ci-$1.yml"
  awk '
    /^ *- run: bash scripts\/ci-userns\.sh[ \t]*$/ {
      if (ENVIRON["REPL"] != "") print ENVIRON["REPL"]
      next
    }
    { print }
  ' "$CI_YML" > "$m" || return 2
  cmp -s "$m" "$CI_YML" && return 2
  printf '%s' "$m"
}

# Recusada: a mutação foi aplicada e o leitor diz não.
refused() { # <nome> <texto do passo>
  local m
  m="$(REPL=$2 mutant "$1")" || return 1
  ! ci_userns_before_gate "$m"
}

case_ci_yml_real() {
  ci_userns_before_gate "$CI_YML"
}

# Controle positivo: um "name:" no passo não o recusa.
case_com_name() {
  local m
  m="$(REPL=$'      - name: userns\n        run: '"$USERNS_STEP" mutant name)" || return 1
  ci_userns_before_gate "$m"
}

case_sem_passo() {
  refused sem ""
}

case_depois_do_gate() {
  local m
  m="$(REPL="" mutant depois)" || return 1
  awk -v s="$USERNS_STEP" -v g="$GATE_STEP" '
    { print }
    index($0, "- run: " g) { print "      - run: " s }
  ' "$m" > "$m.2" || return 1
  [[ "$(ci_steps "$m.2")" == *"gate"$'\t'"$USERNS_STEP"* ]] || return 1
  ! ci_userns_before_gate "$m.2"
}

# O job "outro" vem antes do job gate: só o filtro de job o recusa.
case_outro_job() {
  local m
  m="$(REPL="" mutant outro)" || return 1
  awk -v s="$USERNS_STEP" '
    { print }
    /^jobs:/ {
      print "  outro:"; print "    runs-on: ubuntu-latest"; print "    steps:"
      print "      - run: " s
    }
  ' "$m" > "$m.2" || return 1
  [[ "$(ci_steps "$m.2")" == "outro"$'\t'"$USERNS_STEP"$'\t'"run"$'\n'* ]] || return 1
  ! ci_userns_before_gate "$m.2"
}

case_run_bloco() {
  refused bloco $'      - run: |\n          '"$USERNS_STEP"
}

case_if_false() {
  refused if $'      - if: false\n        run: '"$USERNS_STEP"
}

case_continue_on_error() {
  refused coe $'      - run: '"$USERNS_STEP"$'\n        continue-on-error: true'
}

case_working_directory() {
  refused wd $'      - run: '"$USERNS_STEP"$'\n        working-directory: /tmp'
}

# "run:" sob o "with:" de outra action não é passo: o leitor nem o vê como
# comando, e o caso é recusado.
case_run_em_with() {
  local m
  m="$(REPL=$'      - uses: exemplo/acao@0000000000000000000000000000000000000000\n        with:\n          run: '"$USERNS_STEP" mutant with)" || return 1
  [[ "$(ci_steps "$m")" != *"$USERNS_STEP"* ]] || return 1
  ! ci_userns_before_gate "$m"
}

# Chave que o leitor não reconhece recusa o passo.
case_if_com_aspas() {
  refused ifq $'      - run: '"$USERNS_STEP"$'\n        "if": false'
}

case_coe_com_aspas() {
  refused coeq $'      - run: '"$USERNS_STEP"$'\n        \'continue-on-error\': true'
}

case_merge_key() {
  refused merge $'      - run: '"$USERNS_STEP"$'\n        <<: *x'
}

# A coluna das chaves é a do que vem depois do "- ", não item + 2.
case_coluna_das_chaves() {
  local m
  m="$(REPL=$'      -   run: '"$USERNS_STEP" mutant coluna)" || return 1
  ci_userns_before_gate "$m" || return 1
  refused colunaif $'      -   run: '"$USERNS_STEP"$'\n          if: false'
}

case_ci_yml_real; report "ci.yml: passo no job gate, antes do gate.sh --ci" $?
case_com_name; report "controle: passo com name: é aceito" $?
case_sem_passo; report "mutação: passo removido é recusado" $?
case_depois_do_gate; report "mutação: passo depois do gate é recusado" $?
case_outro_job; report "mutação: passo em outro job, antes do gate, é recusado" $?
case_run_bloco; report "mutação: run em bloco não é lido (falha fechado)" $?
case_if_false; report "mutação: passo com if: é recusado" $?
case_continue_on_error; report "mutação: passo com continue-on-error: é recusado" $?
case_working_directory; report "mutação: passo com working-directory: é recusado" $?
case_run_em_with; report "mutação: run: sob o with: de outra action é recusado" $?
case_if_com_aspas; report "mutação: passo com \"if\": é recusado" $?
case_coe_com_aspas; report "mutação: passo com 'continue-on-error': é recusado" $?
case_merge_key; report "mutação: passo com a merge key <<: é recusado" $?
case_coluna_das_chaves; report "mutação: -   run: com if: na coluna das chaves é recusado" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
