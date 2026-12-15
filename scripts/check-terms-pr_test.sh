#!/usr/bin/env bash
# Testes do job terms-verifier (ADR 0016): roda o passo "Verificar termos
# proibidos" do governance.yml, lido do próprio arquivo, com o check-terms.sh
# real em verifier/ e um PR em pr/, como no workflow.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=check-terms_testlib.sh
source "$SCRIPT_DIR/check-terms_testlib.sh"

WORKFLOW="$SCRIPT_DIR/../.github/workflows/governance.yml"
BASE=""
BASE_DIR=""
# Campos do evento, em JSON; o head.ref vazio sai do evento.
EV_REF="" EV_TITLE="" EV_BODY=""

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
    -c commit.gpgsign=false "$@"
}

# pr/ com um commit limpo (a base) e a branch $1 nascida dele; verifier/ com
# o check-terms.sh real e a biblioteca dele, como os dois checkouts do
# workflow. O evento padrão: head.ref $1, título limpo, descrição nula.
pr_repo() { # <branch>
  new_repo_named pr
  BASE_DIR="${REPO%/pr}"
  mkdir -p "$BASE_DIR/verifier/scripts"
  cp "$CHECK" "$BASE_DIR/verifier/scripts/"
  cp -R "$SCRIPT_DIR/terms" "$BASE_DIR/verifier/scripts/terms"
  echo limpo > "$REPO/LEIA"
  cgit add LEIA && cgit commit -q -m base || return 1
  BASE="$(git -C "$REPO" rev-parse HEAD)"
  EV_REF="\"$1\"" EV_TITLE='"titulo limpo"' EV_BODY=null
  cgit switch -q -c "$1"
}

pr_commit() { # <conteúdo de LEIA> <mensagem>
  printf '%s\n' "$1" > "$REPO/LEIA"
  cgit commit -q -a -m "$2"
}

short() {
  git -C "$REPO" rev-parse --short "$1"
}

# Roda o passo com o evento montado de EV_REF, EV_TITLE e EV_BODY.
run_step() {
  local ev="$BASE_DIR/event.json"
  [ -n "$STEP" ] || return 1
  printf '{"pull_request":{"head":{%s},"title":%s,"body":%s}}\n' \
    "${EV_REF:+\"ref\":$EV_REF}" "$EV_TITLE" "$EV_BODY" > "$ev"
  run_check env FORBIDDEN_TERMS="$T_A" BASE_SHA="$BASE" \
    HEAD_SHA="$(git -C "$REPO" rev-parse HEAD)" GITHUB_EVENT_PATH="$ev" \
    bash --noprofile --norc -eo pipefail -c "$STEP"
}

no_leak() {
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

# Sai 1 com uma só linha de achado, $1, sem o termo na saída.
found() { # <linha>
  [ "$STATUS" -eq 1 ] && [ "$OUT" = "$1" ] && no_leak
}

# D05-04: termo posto e tirado dentro do PR; a árvore do head está limpa.
case_pr_posto_e_tirado() {
  local ruim
  pr_repo feat || return 1
  pr_commit "$T_A" ruim || return 1
  ruim="$(short HEAD)"
  pr_commit limpo correcao || return 1
  run_step
  found "commit $ruim: LEIA:1: termo proibido" && [[ "$ERR" == *"total: 1 ocorrência(s)"* ]]
}

# D05-04: o caminho de um commit intermediário também conta, sem ser impresso.
case_pr_caminho_intermediario() {
  local ruim
  pr_repo feat || return 1
  echo x > "$REPO/$T_A.txt"
  cgit add . && cgit commit -q -m ruim || return 1
  ruim="$(short HEAD)"
  cgit rm -q "$T_A.txt" && cgit commit -q -m correcao || return 1
  run_step
  found "commit $ruim: caminho oculto (entrada 2 de git ls-tree): caminho contém termo proibido"
}

# D05-05: termo só na mensagem de um commit.
case_pr_mensagem() {
  pr_repo feat || return 1
  pr_commit outro "assunto"$'\n\n'"corpo com $T_A" || return 1
  run_step
  found "commit $(short HEAD) (mensagem):3: termo proibido"
}

# D05-05: termo só no nome da branch do head.
case_pr_branch() {
  pr_repo "feat-$T_A" || return 1
  pr_commit outro limpo || return 1
  run_step
  found "nome de ref oculto (registro 2): nome contém termo proibido"
}

case_pr_caixa() {
  pr_repo feat || return 1
  pr_commit outro "${T_A^^} na mensagem" || return 1
  run_step
  found "commit $(short HEAD) (mensagem):1: termo proibido"
}

# Título e descrição do PR vão para a mensagem do merge commit: linha 1 do
# texto é o título; as seguintes, a descrição.
case_pr_titulo() {
  pr_repo feat || return 1
  pr_commit outro um || return 1
  EV_TITLE="\"titulo com $T_A\""
  run_step
  found "(texto):1: termo proibido"
}

case_pr_descricao() {
  pr_repo feat || return 1
  pr_commit outro um || return 1
  EV_BODY="\"primeira\\r\\nsegunda ${T_A^^}\""
  run_step
  found "(texto):3: termo proibido"
}

# Descrição nula ou vazia e título limpo: nada a acusar.
case_pr_descricao_vazia() {
  pr_repo feat || return 1
  pr_commit outro um || return 1
  run_step
  [ "$STATUS" -eq 0 ] && [ -z "$OUT" ] || return 1
  EV_BODY='""'
  run_step
  [ "$STATUS" -eq 0 ] && [ -z "$OUT" ] && [[ "$ERR" == *"total: 0 ocorrência(s)"* ]]
}

case_pr_limpo() {
  pr_repo feat || return 1
  pr_commit outro um || return 1
  pr_commit mais dois || return 1
  run_step
  [ "$STATUS" -eq 0 ] && [ -z "$OUT" ] && [[ "$ERR" == *"total: 0 ocorrência(s)"* ]]
}

# Falha fechada: base que o clone não tem sai 2; evento sem head.ref ou sem
# título falha.
case_pr_falha_fechada() {
  pr_repo feat || return 1
  pr_commit outro um || return 1
  BASE="$(printf '%040d' 0)"
  run_step
  [ "$STATUS" -eq 2 ] || return 1
  BASE="$(git -C "$REPO" rev-parse HEAD^)"
  EV_REF=""
  run_step
  [ "$STATUS" -ne 0 ] || return 1
  EV_REF='"feat"' EV_TITLE=null
  run_step
  [ "$STATUS" -ne 0 ]
}

# Um objeto de refs/replace/ não esconde o commit real: nem a troca do commit
# com termo por um limpo (git replace), nem o enxerto que pula o commit com
# termo (git replace --graft).
case_pr_replace() {
  local ruim limpo
  pr_repo feat || return 1
  cgit switch -q -c outra || return 1
  pr_commit outro limpo || return 1
  limpo="$(git -C "$REPO" rev-parse HEAD)"
  cgit switch -q feat || return 1
  pr_commit "$T_A" ruim || return 1
  ruim="$(git -C "$REPO" rev-parse HEAD)"
  git -C "$REPO" replace "$ruim" "$limpo" || return 1
  run_step
  found "commit $(short "$ruim"): LEIA:1: termo proibido"
}

case_pr_graft() {
  local ruim
  pr_repo feat || return 1
  pr_commit "$T_A" ruim || return 1
  ruim="$(short HEAD)"
  pr_commit limpo correcao || return 1
  git -C "$REPO" replace --graft HEAD "$BASE" || return 1
  run_step
  found "commit $ruim: LEIA:1: termo proibido"
}

case_pr_posto_e_tirado; report "PR: termo posto e tirado dentro do PR" $?
case_pr_caminho_intermediario; report "PR: termo no caminho de commit intermediário" $?
case_pr_mensagem; report "PR: termo só na mensagem de commit" $?
case_pr_branch; report "PR: termo só no nome da branch" $?
case_pr_caixa; report "PR: termo com caixa diferente" $?
case_pr_titulo; report "PR: termo no título do PR" $?
case_pr_descricao; report "PR: termo na descrição do PR" $?
case_pr_descricao_vazia; report "PR: descrição nula ou vazia passa" $?
case_pr_limpo; report "PR: PR limpo" $?
case_pr_falha_fechada; report "PR: base ausente sai 2; evento sem head.ref ou título falha" $?
case_pr_replace; report "PR: git replace não esconde o commit com termo" $?
case_pr_graft; report "PR: git replace --graft não pula o commit com termo" $?
finish
