#!/usr/bin/env bash
# Testes do job terms-verifier (ADR 0016, D05-04 e D05-05): roda o passo
# "Verificar termos proibidos" do governance.yml, lido do próprio arquivo, com
# o check-terms.sh real em verifier/ e um PR em pr/, como no workflow. Também
# confere o modo --objects do check-terms nos registros que o PR não usa.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=check-terms_testlib.sh
source "$SCRIPT_DIR/check-terms_testlib.sh"

WORKFLOW="$SCRIPT_DIR/../.github/workflows/governance.yml"
BASE=""
BASE_DIR=""

# O run: do passo de termos do job terms-verifier, numa linha (o YAML usa
# escalar dobrado, >-, que junta as linhas com espaço).
STEP="$(awk '
  /^  [a-z-]+:/ { job = ($0 ~ /^  terms-verifier:/); step = 0; run = 0; next }
  job && /^      - name: Verificar termos proibidos$/ { step = 1; next }
  step && /^      - / { step = 0 }
  step && /^        run: >-$/ { run = 1; next }
  run && /^          / { sub(/^ +/, ""); printf "%s%s", sep, $0; sep = " "; next }
  run { exit }
' "$WORKFLOW")"

cgit() {
  git -C "$REPO" -c user.name=t -c user.email=t@example.invalid \
    -c commit.gpgsign=false -c tag.gpgsign=false -c advice.nestedTag=false "$@"
}

# pr/ com um commit limpo (a base) e a branch $1 nascida dele; verifier/ com
# o check-terms.sh real, como os dois checkouts do workflow.
pr_repo() { # <branch>
  new_repo_named pr
  BASE_DIR="${REPO%/pr}"
  mkdir -p "$BASE_DIR/verifier/scripts"
  cp "$CHECK" "$BASE_DIR/verifier/scripts/"
  echo limpo > "$REPO/LEIA"
  cgit add LEIA && cgit commit -q -m base || return 1
  BASE="$(git -C "$REPO" rev-parse HEAD)"
  cgit switch -q -c "$1"
}

pr_commit() { # <conteúdo de LEIA> <mensagem>
  printf '%s\n' "$1" > "$REPO/LEIA"
  cgit commit -q -a -m "$2"
}

short() {
  git -C "$REPO" rev-parse --short "$1"
}

# Roda o passo com o evento do PR, cujo head.ref é $1 (vazio: sem head.ref).
run_step() { # <branch>
  local ev="$BASE_DIR/event.json"
  [ -n "$STEP" ] || return 1
  if [ -n "$1" ]; then
    printf '{"pull_request":{"head":{"ref":"%s"}}}\n' "$1" > "$ev"
  else
    printf '{"pull_request":{"head":{}}}\n' > "$ev"
  fi
  run_check env FORBIDDEN_TERMS="$T_A" BASE_SHA="$BASE" \
    HEAD_SHA="$(git -C "$REPO" rev-parse HEAD)" GITHUB_EVENT_PATH="$ev" \
    bash --noprofile --norc -eo pipefail -c "$STEP"
}

no_leak() {
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

# D05-04: termo posto e tirado dentro do PR; a árvore do head está limpa.
case_pr_posto_e_tirado() {
  local ruim
  pr_repo feat || return 1
  pr_commit "$T_A" ruim || return 1
  ruim="$(short HEAD)"
  pr_commit limpo correcao || return 1
  run_step feat
  [ "$STATUS" -eq 1 ] && [ "$OUT" = "commit $ruim: LEIA:1: termo proibido" ] &&
    [[ "$ERR" == *"total: 1 ocorrência(s)"* ]] && no_leak
}

# D05-04: o caminho de um commit intermediário também conta, sem ser impresso.
case_pr_caminho_intermediario() {
  local ruim
  pr_repo feat || return 1
  echo x > "$REPO/$T_A.txt"
  cgit add . && cgit commit -q -m ruim || return 1
  ruim="$(short HEAD)"
  cgit rm -q "$T_A.txt" && cgit commit -q -m correcao || return 1
  run_step feat
  [ "$STATUS" -eq 1 ] && no_leak &&
    [[ "$OUT" == "commit $ruim: caminho oculto (entrada 2 de git ls-tree): caminho contém termo proibido" ]]
}

# D05-05: termo só na mensagem de um commit.
case_pr_mensagem() {
  local c
  pr_repo feat || return 1
  pr_commit outro "assunto"$'\n\n'"corpo com $T_A" || return 1
  c="$(short HEAD)"
  run_step feat
  [ "$STATUS" -eq 1 ] && [ "$OUT" = "commit $c: mensagem:3: termo proibido" ] && no_leak
}

# D05-05: termo só no nome da branch do head.
case_pr_branch() {
  pr_repo "feat-$T_A" || return 1
  pr_commit outro limpo || return 1
  run_step "feat-$T_A"
  [ "$STATUS" -eq 1 ] && no_leak &&
    [ "$OUT" = "nome de ref oculto (registro 2): nome contém termo proibido" ]
}

case_pr_caixa() {
  local c
  pr_repo feat || return 1
  pr_commit outro "${T_A^^} na mensagem" || return 1
  c="$(short HEAD)"
  run_step feat
  [ "$STATUS" -eq 1 ] && [ "$OUT" = "commit $c: mensagem:1: termo proibido" ] && no_leak
}

case_pr_limpo() {
  pr_repo feat || return 1
  pr_commit outro um || return 1
  pr_commit mais dois || return 1
  run_step feat
  [ "$STATUS" -eq 0 ] && [ -z "$OUT" ] && [[ "$ERR" == *"total: 0 ocorrência(s)"* ]]
}

# Falha fechada: base que o clone não tem sai 2; evento sem head.ref falha.
case_pr_falha_fechada() {
  pr_repo feat || return 1
  pr_commit outro um || return 1
  BASE="$(printf '%040d' 0)"
  run_step feat
  [ "$STATUS" -eq 2 ] || return 1
  BASE="$(git -C "$REPO" rev-parse HEAD^)"
  run_step ""
  [ "$STATUS" -ne 0 ]
}

# --objects direto no check-terms; o stdin é $1.
run_objects() { # <registros>
  run_check env FORBIDDEN_TERMS="$T_A" bash -c 'printf "%s" "$1" | bash "$2" --objects' _ "$1" "$CHECK"
}

# D05-05: termo só na mensagem de uma tag anotada, também dentro de uma tag
# de tag; o commit da tag está limpo.
case_tag_anotada() {
  local t1 t2
  new_repo
  echo limpo > "$REPO/LEIA"
  cgit add LEIA && cgit commit -q -m base || return 1
  cgit tag -a -m "nota $T_A" v1 && cgit tag -a -m limpa v2 v1 || return 1
  t1="$(git -C "$REPO" rev-parse v1)"
  t2="$(git -C "$REPO" rev-parse v2)"
  run_objects "tag $t2"$'\n'
  [ "$STATUS" -eq 1 ] && no_leak &&
    [ "$OUT" = "tag $(short "$t1"): mensagem:1: termo proibido" ] || return 1
  cgit tag -a -m limpa v3 || return 1
  run_objects "tag $(git -C "$REPO" rev-parse v3)"$'\n'"commit $(git -C "$REPO" rev-parse HEAD)"$'\n'
  [ "$STATUS" -eq 0 ]
}

# Registro malformado sai 2 sem repetir o valor.
case_registro_invalido() {
  local blob rec
  new_repo
  echo limpo > "$REPO/LEIA"
  cgit add LEIA && cgit commit -q -m base || return 1
  blob="$(git -C "$REPO" rev-parse HEAD:LEIA)"
  for rec in "commit $T_A" "$T_A" "outro $T_A" "commit $blob" "tag $blob" "range $blob"; do
    run_objects "$rec"$'\n'
    [ "$STATUS" -eq 2 ] && no_leak || return 1
  done
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK" "--$T_A"
  [ "$STATUS" -eq 2 ] && no_leak
}

case_pr_posto_e_tirado; report "PR: termo posto e tirado dentro do PR" $?
case_pr_caminho_intermediario; report "PR: termo no caminho de commit intermediário" $?
case_pr_mensagem; report "PR: termo só na mensagem de commit" $?
case_pr_branch; report "PR: termo só no nome da branch" $?
case_pr_caixa; report "PR: termo com caixa diferente" $?
case_pr_limpo; report "PR: PR limpo" $?
case_pr_falha_fechada; report "PR: base ausente sai 2; evento sem head.ref falha" $?
case_tag_anotada; report "--objects: termo só na mensagem de tag anotada" $?
case_registro_invalido; report "--objects: registro malformado sai 2 sem o valor" $?
finish
