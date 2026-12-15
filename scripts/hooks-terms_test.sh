#!/usr/bin/env bash
# Testes dos termos proibidos pelos hooks reais: o pre-commit confere o índice
# que vai virar o commit (commit -a, commit -- <caminho>, commit -i) e o
# pre-push confere cada commit novo do push, não só o índice atual. Usa o
# check-terms.sh real, com um termo inventado, em repositórios temporários.
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do gate, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/gate_testlib.sh"

# Termo inventado, montado em tempo de execução: o literal não fica no
# arquivo, que o próprio check-terms confere.
TERM_X="$(printf 'termo-%s-%s' inventado hooks)"
BARE=""

# Repositório com o gate, os hooks e o check-terms reais e os outros
# verificadores falsos; um commit limpo inicial. [sem-hooks] deixa os hooks
# para depois (para pôr um termo no histórico sem passar pelo pre-commit).
terms_repo() { # [sem-hooks]
  new_repo
  cp -R "$SCRIPT_DIR/hooks" "$REPO/scripts/hooks"
  cp "$SCRIPT_DIR/install-hooks.sh" "$SCRIPT_DIR/check-terms.sh" "$REPO/scripts/"
  echo limpo > "$REPO/LEIA"
  commit_all base > /dev/null || return 1
  new_dir BARE
  git -C "$BARE" init -q --bare
  [[ "${1:-}" == sem-hooks ]] || install_hooks
}

install_hooks() {
  (cd "$REPO" && bash scripts/install-hooks.sh > /dev/null)
}

# Roda o git no repositório com a lista de termos do teste; guarda a saída.
tgit() { # <argumentos do git...>
  STATUS=0
  OUT="$(cd "$REPO" && FORBIDDEN_TERMS="$TERM_X" "${GIT[@]}" "$@" 2>&1)" || STATUS=$?
}

head_is() { # <sha>
  [[ "$(git -C "$REPO" rev-parse HEAD)" == "$1" ]]
}

# Commit recusado pelo check-terms: o HEAD não muda, a saída diz o caminho e
# a linha e não traz o termo.
refused() { # <head anterior>
  [[ "$STATUS" -ne 0 && "$OUT" != *"$TERM_X"* ]] && head_is "$1" &&
    [[ "$OUT" == *"LEIA:2: termo proibido"* ]]
}

case_commit_a() {
  local h
  terms_repo || return 1
  h="$(git -C "$REPO" rev-parse HEAD)"
  echo "$TERM_X" >> "$REPO/LEIA"
  tgit commit -q -a -m a
  refused "$h"
}

case_commit_caminho() {
  local h
  terms_repo || return 1
  h="$(git -C "$REPO" rev-parse HEAD)"
  echo "$TERM_X" >> "$REPO/LEIA"
  tgit commit -q -m caminho -- LEIA
  refused "$h"
}

case_commit_i() {
  local h
  terms_repo || return 1
  h="$(git -C "$REPO" rev-parse HEAD)"
  echo "$TERM_X" >> "$REPO/LEIA"
  tgit commit -q -i -m incluir LEIA
  refused "$h"
}

# Numa worktree ligada o índice do hook é um caminho absoluto em outro lugar.
case_commit_a_worktree() {
  local base h
  terms_repo || return 1
  new_dir base
  git -C "$REPO" worktree add -q "$base/wt" -b ligada 2> /dev/null || return 1
  ln -s "$TOOLS" "$base/wt/.tools"
  h="$(git -C "$base/wt" rev-parse HEAD)"
  echo "$TERM_X" >> "$base/wt/LEIA"
  STATUS=0
  OUT="$(cd "$base/wt" && FORBIDDEN_TERMS="$TERM_X" "${GIT[@]}" commit -q -a -m wt 2>&1)" ||
    STATUS=$?
  [[ "$STATUS" -ne 0 && "$OUT" != *"$TERM_X"* && "$(git -C "$base/wt" rev-parse HEAD)" == "$h" ]] &&
    [[ "$OUT" == *"LEIA:2: termo proibido"* ]]
}

# Controle: commit -a limpo passa.
case_commit_a_limpo() {
  local h
  terms_repo || return 1
  h="$(git -C "$REPO" rev-parse HEAD)"
  echo outro >> "$REPO/LEIA"
  tgit commit -q -a -m limpo
  [[ "$STATUS" -eq 0 && "$(git -C "$REPO" rev-parse HEAD^)" == "$h" ]]
}

# Termo num commit e correção por cima: o índice atual está limpo, mas o push
# levaria o termo pelo histórico. O push sai 1 e diz o commit, sem o termo.
case_push_historico() {
  local ruim
  terms_repo sem-hooks || return 1
  echo "$TERM_X" >> "$REPO/LEIA"
  commit_all ruim > /dev/null || return 1
  ruim="$(git -C "$REPO" rev-parse --short HEAD)"
  echo limpo > "$REPO/LEIA"
  commit_all correcao > /dev/null || return 1
  install_hooks || return 1
  tgit push -q "$BARE" HEAD:refs/heads/main
  [[ "$STATUS" -eq 1 && "$OUT" != *"$TERM_X"* ]] &&
    [[ "$OUT" == *"pre-push: commit $ruim tem termo proibido"* ]] &&
    [[ -z "$(git -C "$BARE" for-each-ref)" ]]
}

# Controle: histórico limpo sobe; o commit seguinte também (intervalo a
# partir do sha remoto).
case_push_limpo() {
  terms_repo || return 1
  tgit push -q "$BARE" HEAD:refs/heads/main
  [[ "$STATUS" -eq 0 ]] || return 1
  echo outro >> "$REPO/LEIA"
  tgit commit -q -a -m dois
  [[ "$STATUS" -eq 0 ]] || return 1
  tgit push -q "$BARE" HEAD:refs/heads/main
  [[ "$STATUS" -eq 0 && "$(git -C "$BARE" rev-parse main)" == "$(git -C "$REPO" rev-parse HEAD)" ]]
}

# O que o remoto já tem não é conferido de novo: só o intervalo a partir do
# sha remoto (um termo antigo já publicado não trava todo push seguinte).
case_push_intervalo() {
  terms_repo sem-hooks || return 1
  echo "$TERM_X" >> "$REPO/LEIA"
  commit_all ruim > /dev/null || return 1
  echo limpo > "$REPO/LEIA"
  commit_all correcao > /dev/null || return 1
  tgit push -q "$BARE" HEAD:refs/heads/main
  [[ "$STATUS" -eq 0 ]] || return 1
  install_hooks || return 1
  echo outro >> "$REPO/LEIA"
  tgit commit -q -a -m novo
  [[ "$STATUS" -eq 0 ]] || return 1
  tgit push -q "$BARE" HEAD:refs/heads/main
  [[ "$STATUS" -eq 0 && "$(git -C "$BARE" rev-parse main)" == "$(git -C "$REPO" rev-parse HEAD)" ]]
}

case_commit_a; report "pre-commit recusa termo que entra por commit -a" $?
case_commit_caminho; report "pre-commit recusa termo que entra por commit -- <caminho>" $?
case_commit_i; report "pre-commit recusa termo que entra por commit -i" $?
case_commit_a_worktree; report "pre-commit recusa commit -a numa worktree ligada" $?
case_commit_a_limpo; report "pre-commit aceita commit -a limpo" $?
case_push_historico; report "pre-push recusa termo no histórico corrigido por cima" $?
case_push_limpo; report "pre-push aceita histórico limpo" $?
case_push_intervalo; report "pre-push confere só os commits que o remoto não tem" $?
finish
