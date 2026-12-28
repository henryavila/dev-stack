#!/usr/bin/env bash
# Testes dos termos proibidos pelos hooks reais: o pre-commit confere o índice
# que vai virar o commit (commit -a, commit -- <caminho>, commit -i) e o
# pre-push confere a árvore e a mensagem de cada commit novo do push, a
# mensagem de tag anotada e o nome da ref, não só o índice atual. Usa o
# check-terms.sh real, com um termo inventado, em repositórios temporários.
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do gate, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/gate_testlib.sh"

# Termo inventado, montado em tempo de execução: o literal não fica no
# arquivo, que o próprio check-terms confere.
TERM_X="$(printf 'termo-%s-%s' inventado hooks)"
BARE=""
RUIM=""

# Repositório com o gate, os hooks e o check-terms reais e os outros
# verificadores falsos; um commit limpo inicial. [sem-hooks] deixa os hooks
# para depois (para pôr um termo no histórico sem passar pelo pre-commit).
terms_repo() { # [sem-hooks]
  new_repo
  cp -R "$SCRIPT_DIR/hooks" "$REPO/scripts/hooks"
  cp "$SCRIPT_DIR/install-hooks.sh" "$SCRIPT_DIR/check-terms.sh" "$REPO/scripts/"
  cp -R "$SCRIPT_DIR/terms" "$REPO/scripts/terms"
  # O commit-msg chama o check-trailer, que tem os próprios testes.
  printf '#!/usr/bin/env bash\nexit 0\n' > "$REPO/scripts/check-trailer.sh"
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
    [[ "$OUT" == *"commit $ruim: LEIA:2: termo proibido"* ]] &&
    [[ "$OUT" == *"pre-push: o push leva termo proibido"* ]] &&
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

# Termo num commit que só o remoto priv tem; feat nasce de priv/wip e
# corrige por cima. O push para origin confere os commits que origin não
# tem, inclusive os de priv (as refs de outro remoto não contam como
# publicadas). Grava em RUIM o sha curto do commit com o termo.
priv_repo() {
  local priv
  terms_repo sem-hooks || return 1
  new_dir priv
  git -C "$priv" init -q --bare
  git -C "$REPO" remote add priv "$priv"
  git -C "$REPO" remote add origin "$BARE"
  git -C "$REPO" switch -q -c wip
  echo "$TERM_X" >> "$REPO/LEIA"
  commit_all ruim > /dev/null || return 1
  RUIM="$(git -C "$REPO" rev-parse --short HEAD)"
  git -C "$REPO" push -q priv wip 2> /dev/null || return 1
  git -C "$REPO" switch -q --detach
  git -C "$REPO" branch -q -D wip
  install_hooks || return 1
  git -C "$REPO" switch -q -c feat priv/wip || return 1
  echo limpo > "$REPO/LEIA"
  tgit commit -q -a -m correcao
  [[ "$STATUS" -eq 0 ]]
}

# Push recusado pelo achado $1 (padrão: o termo na árvore do commit RUIM);
# nada chegou ao BARE.
push_refused() { # [achado]
  [[ "$STATUS" -eq 1 && "${OUT,,}" != *"${TERM_X,,}"* ]] &&
    [[ "$OUT" == *"${1:-"commit $RUIM: LEIA:2: termo proibido"}"* ]] &&
    [[ "$OUT" == *"pre-push: o push leva termo proibido"* ]] &&
    [[ -z "$(git -C "$BARE" for-each-ref)" ]]
}

case_push_outro_remoto() {
  priv_repo || return 1
  tgit push -q origin feat
  push_refused
}

# Push por URL: não há refs do destino para excluir; confere tudo.
case_push_url() {
  priv_repo || return 1
  tgit push -q "$BARE" feat
  push_refused
}

# Avança o main do BARE por outro clone: o sha remoto que o clone <dir>
# vai ver no push é desconhecido para ele.
advance_bare() { # <base>
  local o="$1/outro"
  rm -rf -- "$o"
  git clone -q --no-local -b main "$BARE" "$o" 2> /dev/null || return 1
  echo "outro $RANDOM" >> "$o/LEIA"
  "${GIT[@]}" -C "$o" commit -q -a -m outro || return 1
  git -C "$o" push -q origin HEAD:main 2> /dev/null
}

# Clone --no-local com push --force e sha remoto desconhecido: o que origin
# já tinha (um termo antigo) não é conferido de novo; um termo novo é.
case_push_force_clone() {
  local base c h
  terms_repo sem-hooks || return 1
  echo "$TERM_X" >> "$REPO/LEIA"
  commit_all ruim > /dev/null || return 1
  echo limpo > "$REPO/LEIA"
  commit_all correcao > /dev/null || return 1
  git -C "$REPO" push -q "$BARE" HEAD:refs/heads/main 2> /dev/null || return 1
  new_dir base
  c="$base/clone"
  git clone -q --no-local -b main "$BARE" "$c" 2> /dev/null || return 1
  ln -s "$TOOLS" "$c/.tools"
  echo novo >> "$c/LEIA"
  "${GIT[@]}" -C "$c" commit -q -a -m novo || return 1
  advance_bare "$base" || return 1
  (cd "$c" && bash scripts/install-hooks.sh > /dev/null) || return 1
  STATUS=0
  OUT="$(cd "$c" && FORBIDDEN_TERMS="$TERM_X" "${GIT[@]}" push -q --force origin HEAD:main 2>&1)" ||
    STATUS=$?
  [[ "$STATUS" -eq 0 && "$(git -C "$BARE" rev-parse main)" == "$(git -C "$c" rev-parse HEAD)" ]] ||
    return 1
  git -C "$c" config --unset core.hooksPath
  echo "$TERM_X" >> "$c/LEIA"
  "${GIT[@]}" -C "$c" commit -q -a -m ruim2 || return 1
  RUIM="$(git -C "$c" rev-parse --short HEAD)"
  echo limpo > "$c/LEIA"
  "${GIT[@]}" -C "$c" commit -q -a -m correcao2 || return 1
  advance_bare "$base" || return 1
  h="$(git -C "$BARE" rev-parse main)"
  (cd "$c" && bash scripts/install-hooks.sh > /dev/null) || return 1
  STATUS=0
  OUT="$(cd "$c" && FORBIDDEN_TERMS="$TERM_X" "${GIT[@]}" push -q --force origin HEAD:main 2>&1)" ||
    STATUS=$?
  [[ "$STATUS" -eq 1 && "$OUT" == *"commit $RUIM: LEIA:3: termo proibido"* ]] &&
    [[ "$(git -C "$BARE" rev-parse main)" == "$h" ]]
}

# Blob, árvore e tag anotada de árvore numa ref não têm commit para conferir:
# o push é recusado com saída 1 e diz a ref e o tipo; nada chega ao BARE.
case_push_nao_commit() {
  local blob tree
  terms_repo || return 1
  blob="$(echo dado | git -C "$REPO" hash-object -w --stdin)" || return 1
  tgit push -q "$BARE" "$blob:refs/tags/x"
  [[ "$STATUS" -eq 1 && "$OUT" == *"pre-push: ${blob:0:7} não é commit (blob)"* ]] ||
    return 1
  tree="$(git -C "$REPO" rev-parse "HEAD^{tree}")"
  tgit push -q "$BARE" "$tree:refs/tags/t"
  [[ "$STATUS" -eq 1 && "$OUT" == *"pre-push: ${tree:0:7} não é commit (tree)"* ]] ||
    return 1
  "${GIT[@]}" -C "$REPO" tag -a -m arvore ta "$tree" || return 1
  tgit push -q "$BARE" refs/tags/ta
  [[ "$STATUS" -eq 1 && "$OUT" == *"pre-push: "*"não é commit (tag de tree)"* ]] &&
    [[ -z "$(git -C "$BARE" for-each-ref)" ]]
}

# Tag anotada de commit é conferida pelo commit: a do commit com termo é
# recusada (mesmo com a árvore atual limpa); a do commit limpo sobe.
case_push_tag_anotada() {
  terms_repo sem-hooks || return 1
  "${GIT[@]}" -C "$REPO" tag -a -m limpa v0 || return 1
  echo "$TERM_X" >> "$REPO/LEIA"
  commit_all ruim > /dev/null || return 1
  RUIM="$(git -C "$REPO" rev-parse --short HEAD)"
  "${GIT[@]}" -C "$REPO" tag -a -m suja v1 || return 1
  echo limpo > "$REPO/LEIA"
  commit_all correcao > /dev/null || return 1
  install_hooks || return 1
  tgit push -q "$BARE" refs/tags/v1
  push_refused || return 1
  tgit push -q "$BARE" refs/tags/v0
  [[ "$STATUS" -eq 0 && "$(git -C "$BARE" rev-parse 'v0^{commit}')" == "$(git -C "$REPO" rev-parse 'v0^{commit}')" ]]
}

# D05-05: termo só na mensagem de um commit novo (aqui com outra caixa); a
# árvore está limpa.
case_push_mensagem() {
  terms_repo || return 1
  echo outro >> "$REPO/LEIA"
  tgit commit -q -a -m "assunto ${TERM_X^^}"
  [[ "$STATUS" -eq 0 ]] || return 1
  RUIM="$(git -C "$REPO" rev-parse --short HEAD)"
  tgit push -q "$BARE" HEAD:refs/heads/main
  push_refused "commit $RUIM (mensagem):1: termo proibido"
}

# D05-05: termo só no nome da ref remota; o commit está limpo.
case_push_nome_ref() {
  terms_repo || return 1
  tgit push -q "$BARE" "HEAD:refs/heads/x-$TERM_X"
  push_refused "nome de ref oculto (registro 1): nome contém termo proibido"
}

# D05-05: termo só na mensagem de tag anotada de um commit limpo.
case_push_mensagem_tag() {
  local t
  terms_repo || return 1
  "${GIT[@]}" -C "$REPO" tag -a -m "nota $TERM_X" v1 || return 1
  t="$(git -C "$REPO" rev-parse --short v1)"
  tgit push -q "$BARE" refs/tags/v1
  push_refused "tag $t (mensagem):1: termo proibido"
}

# Re-revisão F1: um marcador de assinatura falso na mensagem da tag não
# esconde o termo que vem depois, em PGP e em SSH.
case_push_tag_assinatura_falsa() {
  local kind t
  terms_repo || return 1
  for kind in PGP SSH; do
    printf 'nota\n-----BEGIN %s SIGNATURE-----\n%s\n' "$kind" "$TERM_X" > "$REPO/.git/msg-tag"
    "${GIT[@]}" -C "$REPO" tag -a -F "$REPO/.git/msg-tag" "v-$kind" || return 1
    t="$(git -C "$REPO" rev-parse --short "v-$kind")"
    tgit push -q "$BARE" "refs/tags/v-$kind"
    push_refused "tag $t (mensagem):3: termo proibido" || return 1
  done
}

# F4: o xtrace herdado pelo SHELLOPTS não mostra o nome da ref.
case_push_xtrace() {
  terms_repo || return 1
  STATUS=0
  OUT="$(cd "$REPO" && env SHELLOPTS=xtrace FORBIDDEN_TERMS="$TERM_X" \
    "${GIT[@]}" push -q "$BARE" "HEAD:refs/heads/x-$TERM_X" 2>&1)" || STATUS=$?
  # O xtrace estava ligado: o hook mostra a própria primeira linha.
  [[ "$OUT" == *"+ set +"* ]] &&
    push_refused "nome de ref oculto (registro 1): nome contém termo proibido"
}

# F5: um enxerto (git replace --graft) que pula o commit com termo não o tira
# do push: o push leva o histórico real.
case_push_graft() {
  terms_repo sem-hooks || return 1
  echo "$TERM_X" >> "$REPO/LEIA"
  commit_all ruim > /dev/null || return 1
  RUIM="$(git -C "$REPO" rev-parse --short HEAD)"
  echo limpo > "$REPO/LEIA"
  commit_all correcao > /dev/null || return 1
  git -C "$REPO" replace --graft HEAD HEAD~2 || return 1
  install_hooks || return 1
  tgit push -q "$BARE" HEAD:refs/heads/main
  push_refused
}

case_commit_a; report "pre-commit recusa termo que entra por commit -a" $?
case_commit_caminho; report "pre-commit recusa termo que entra por commit -- <caminho>" $?
case_commit_i; report "pre-commit recusa termo que entra por commit -i" $?
case_commit_a_worktree; report "pre-commit recusa commit -a numa worktree ligada" $?
case_commit_a_limpo; report "pre-commit aceita commit -a limpo" $?
case_push_historico; report "pre-push recusa termo no histórico corrigido por cima" $?
case_push_limpo; report "pre-push aceita histórico limpo" $?
case_push_intervalo; report "pre-push confere só os commits que o remoto não tem" $?
case_push_outro_remoto; report "pre-push não exclui os commits de outro remoto" $?
case_push_url; report "pre-push por URL confere todos os commits alcançáveis" $?
case_push_force_clone; report "pre-push com sha remoto desconhecido exclui só o destino" $?
case_push_nao_commit; report "pre-push recusa blob, árvore e tag de árvore" $?
case_push_tag_anotada; report "pre-push confere tag anotada pelo commit" $?
case_push_mensagem; report "pre-push recusa termo só na mensagem de commit, com outra caixa" $?
case_push_nome_ref; report "pre-push recusa termo só no nome da ref" $?
case_push_mensagem_tag; report "pre-push recusa termo só na mensagem de tag anotada" $?
case_push_tag_assinatura_falsa; report "pre-push recusa termo depois de marcador de assinatura falso na tag" $?
case_push_xtrace; report "pre-push com SHELLOPTS=xtrace não mostra o nome da ref" $?
case_push_graft; report "pre-push confere o commit que um enxerto esconde" $?
finish
