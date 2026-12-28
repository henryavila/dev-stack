#!/usr/bin/env bash
# Testes do scripts/check-trailer.sh e do hook commit-msg (ADR 0030, item 7),
# em repositórios temporários com datas fixas. A data de início é lida do
# próprio script.
set -uo pipefail
unset CDPATH GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY \
  GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS GIT_AUTHOR_DATE GIT_COMMITTER_DATE \
  GIT_EDITOR GITHUB_EVENT_NAME
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
CHECK="$SCRIPT_DIR/check-trailer.sh"
GIT=(git -c user.name=trailer-test -c user.email=trailer-test@example.invalid
  -c commit.gpgsign=false -c init.defaultBranch=main)
OLD=2026-12-28T23:59:59Z
NEW=2026-12-29T00:00:00Z
TMPDIRS=()
REPO="" OUT="" STATUS=0 FAILED=0

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  "${GIT[@]}" init -q "$REPO"
  dated "$OLD" 'chore: base'
}

# Commit vazio com a data de committer dada, sem hook.
dated() { # <data ISO> <mensagem>
  GIT_AUTHOR_DATE="$1" GIT_COMMITTER_DATE="$1" "${GIT[@]}" -C "$REPO" \
    -c core.hooksPath=/dev/null commit -q --allow-empty --cleanup=verbatim -m "$2"
}

head_sha() {
  git -C "$REPO" rev-parse HEAD
}

run() { # <argumento...>
  STATUS=0
  OUT="$(cd "$REPO" && bash "$CHECK" "$@" 2>&1)" || STATUS=$?
}

# Roda --message com a data de committer dada.
message() { # <data ISO> <mensagem>
  printf '%s\n' "$2" > "$REPO/.git/MSG"
  GIT_COMMITTER_DATE="$1" GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.invalid run --message .git/MSG
}

want() { # <código> [trecho da saída]
  [[ "$STATUS" -eq "$1" && "$OUT" == *"${2:-}"* ]] && return 0
  printf '  código %s, saída %q\n' "$STATUS" "$OUT"
  return 1
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

case_com() {
  local v
  new_repo
  for v in D12 D00 M1-45 avulso; do
    message "$NEW" $'feat: a\n\ncorpo\n\nEntrega: '"$v"$'\nCo-Authored-By: x <x@example.invalid>'
    want 0 || { echo "  id $v"; return 1; }
  done
}

case_sem_dois_errado() {
  local body why
  new_repo
  while IFS='|' read -r why body; do
    message "$NEW" "feat: a"$'\n\n'"$(printf '%b' "$body")"
    want 1 "$why" || { echo "  corpo $body"; return 1; }
  done << 'TABLE'
falta o trailer|corpo sem trailer
falta o trailer|Co-Authored-By: x <x@example.invalid>
falta o trailer|Entrega: D16\n\nparágrafo depois
falta o trailer|Entrega D16
mais de um|Entrega: D16\nEntrega: D16
mais de um|Entrega: D16\nentrega: avulso
fora da forma|entrega: D16
fora da forma|Entrega: D1
fora da forma|Entrega: D123
fora da forma|Entrega: M12-01
fora da forma|Entrega: M1-1
fora da forma|Entrega: Avulso
fora da forma|Entrega: D16 e D17
fora da forma|Entrega: D16\n  continuação
fora da forma|Entrega:
TABLE
  message "$NEW" 'Entrega: D16'
  want 1 'falta o trailer'
}

# Antes da data de início nada é exigido; na data, sim.
case_data() {
  local base
  new_repo
  message "$OLD" 'feat: sem'
  want 0 || return 1
  message "$NEW" 'feat: sem'
  want 1 || return 1
  base="$(head_sha)"
  dated "$OLD" 'feat: antigo'
  run --range "$base..HEAD"
  want 0 || return 1
  dated "$NEW" 'feat: novo'
  run --range "$base..HEAD"
  want 1 "$(git -C "$REPO" rev-parse --short=12 HEAD): falta o trailer" || return 1
  [[ "$OUT" != *"$(git -C "$REPO" rev-parse --short=12 HEAD~1)"* ]]
}

# O --range aceita os válidos, aponta todos os ruins e pula o merge.
case_range() {
  local base a b
  new_repo
  base="$(head_sha)"
  git -C "$REPO" checkout -q -b t
  dated "$NEW" $'feat: t\n\nEntrega: M1-45'
  git -C "$REPO" checkout -q main
  dated "$NEW" $'feat: m\n\nEntrega: D16'
  GIT_COMMITTER_DATE="$NEW" "${GIT[@]}" -C "$REPO" -c core.hooksPath=/dev/null merge -q --no-ff -m 'Merge t' t
  run --range "$base..HEAD"
  want 0 || return 1
  dated "$NEW" 'feat: um'
  a="$(git -C "$REPO" rev-parse --short=12 HEAD)"
  dated "$NEW" $'feat: dois\n\nEntrega: x'
  b="$(git -C "$REPO" rev-parse --short=12 HEAD)"
  run --range "$base..HEAD"
  want 1 "$a: falta" && want 1 "$b: id de Entrega fora"
}

# Nada da mensagem é executado nem impresso.
case_hostil() {
  local base
  new_repo
  base="$(head_sha)"
  dated "$NEW" $'feat: \e]0;x\a $(touch pwned)\n\nEntrega: `touch pwned`\e[31mzz'
  run --range "$base..HEAD"
  want 1 'fora da forma' || return 1
  [[ "$OUT" != *[$'\e\a']* && "$OUT" != *pwned* && "$OUT" != *zz* && ! -e "$REPO/pwned" ]]
}

case_invalido() {
  local r
  new_repo
  for r in '' .. HEAD 'HEAD..' '..HEAD' 'HEAD...HEAD' 'nada..HEAD' 'HEAD..nada' 'HEAD..HEAD..HEAD' '--all..HEAD'; do
    run --range "$r"
    want 2 || { echo "  intervalo '$r'"; return 1; }
  done
  run
  want 2 || return 1
  run --outro x
  want 2 || return 1
  run --message nao-existe
  want 2 || return 1
  dated "$NEW" $'feat: a\n\nEntrega: D16'
  "${GIT[@]}" clone -q --depth 1 "file://$REPO" "$REPO/raso"
  REPO="$REPO/raso"
  run --range HEAD..HEAD
  want 2 raso
}

# Fora de PR o passo da CI sai 0, mesmo com o intervalo vazio; no hook, o
# evento não conta.
case_evento() {
  local e
  new_repo
  for e in push workflow_dispatch; do
    GITHUB_EVENT_NAME=$e run --range ..
    want 0 'fora de PR' || return 1
  done
  GITHUB_EVENT_NAME=pull_request run --range ..
  want 2 || return 1
  GITHUB_EVENT_NAME=push message "$NEW" 'feat: sem'
  want 1
}

# Repositório com o hook real.
hook_repo() {
  new_repo
  mkdir -p "$REPO/scripts/hooks"
  cp "$SCRIPT_DIR/hooks/commit-msg" "$REPO/scripts/hooks/"
  cp "$CHECK" "$REPO/scripts/"
  cp "$SCRIPT_DIR/install-hooks.sh" "$REPO/scripts/"
  (cd "$REPO" && bash scripts/install-hooks.sh > /dev/null)
}

# Commit com os hooks do repositório, data depois do início.
hooked() { # <argumentos do git...>
  STATUS=0
  OUT="$(cd "$REPO" && GIT_COMMITTER_DATE="$NEW" "${GIT[@]}" "$@" 2>&1)" || STATUS=$?
}

case_hook() {
  local h
  hook_repo
  h="$(head_sha)"
  hooked commit -q --allow-empty -m 'feat: sem'
  want 1 'falta o trailer' && [[ "$(head_sha)" == "$h" ]] || return 1
  hooked commit -q --allow-empty -m 'feat: com' -m 'Entrega: D16'
  want 0 && [[ "$(head_sha)" != "$h" ]] || return 1
  rm "$REPO/scripts/check-trailer.sh"
  h="$(head_sha)"
  hooked commit -q --allow-empty -m 'feat: com' -m 'Entrega: D16'
  [[ "$STATUS" -ne 0 && "$(head_sha)" == "$h" ]]
}

# O merge limpo e o resolvido à mão passam sem trailer (MERGE_HEAD).
case_hook_merge() {
  hook_repo
  git -C "$REPO" checkout -q -b t
  echo t > "$REPO/f"
  git -C "$REPO" add f
  dated "$NEW" 'feat: t'
  git -C "$REPO" checkout -q main
  dated "$NEW" 'feat: m'
  hooked merge -q --no-ff -m 'Merge t' t
  want 0 || return 1
  git -C "$REPO" checkout -q -b u HEAD~1
  echo u > "$REPO/f"
  git -C "$REPO" add f
  dated "$NEW" 'feat: u'
  git -C "$REPO" checkout -q main
  hooked merge -q u
  [[ "$STATUS" -ne 0 ]] || return 1
  echo resolvido > "$REPO/f"
  git -C "$REPO" add f
  hooked commit -q -m 'Merge u'
  want 0
}

# Editor com -v: comentários, tesoura e diff depois do trailer, também com
# outro caractere de comentário.
case_hook_editor() {
  local char
  hook_repo
  for char in '#' ';'; do
    echo "$char" >> "$REPO/g"
    git -C "$REPO" add g
    GIT_EDITOR="sed -i '1i titulo\n\nEntrega: D16'" hooked -c core.commentChar="$char" commit -q -v
    want 0 || { echo "  comentário $char"; return 1; }
  done
}

# Configuração do usuário, do repositório e de comando que muda o que o
# interpret-trailers lê não muda o veredito.
case_config() {
  local h
  hook_repo
  printf '[trailer]\n\tseparators = "="\n' > "$REPO/.git/hostil"
  GIT_CONFIG_GLOBAL="$REPO/.git/hostil" hooked commit -q --allow-empty -m 'a' -m 'Entrega: D16'
  want 0 || return 1
  hooked -c trailer.separators== commit -q --allow-empty -m 'b' -m 'Entrega: D16'
  want 0 || return 1
  git -C "$REPO" config trailer.separators =
  h="$(head_sha)"
  hooked commit -q --allow-empty -m 'c' -m 'Entrega: D16'
  want 0 || return 1
  run --range "$h..HEAD"
  want 0
}

# Vale a data do committer, nunca a do autor, nos dois sentidos.
case_committer() {
  local base
  new_repo
  GIT_AUTHOR_DATE="$OLD" message "$NEW" 'feat: sem'
  want 1 || return 1
  GIT_AUTHOR_DATE="$NEW" message "$OLD" 'feat: sem'
  want 0 || return 1
  base="$(head_sha)"
  split_dates "$NEW" "$OLD"
  run --range "$base..HEAD"
  want 0 || return 1
  split_dates "$OLD" "$NEW"
  run --range "$base..HEAD"
  want 1 "$(git -C "$REPO" rev-parse --short=12 HEAD): falta"
}

split_dates() { # <data do autor> <data do committer>
  GIT_AUTHOR_DATE="$1" GIT_COMMITTER_DATE="$2" "${GIT[@]}" -C "$REPO" \
    -c core.hooksPath=/dev/null commit -q --allow-empty -m 'feat: sem'
}

# Numa worktree ligada o MERGE_HEAD não fica em .git/.
case_hook_merge_worktree() {
  local wt
  hook_repo
  git -C "$REPO" add scripts
  dated "$NEW" 'chore: hooks'
  git -C "$REPO" checkout -q -b t
  echo t > "$REPO/f"
  git -C "$REPO" add f
  dated "$NEW" 'feat: t'
  git -C "$REPO" checkout -q main
  wt="$(mktemp -d)"
  TMPDIRS+=("$wt")
  git -C "$REPO" worktree add -q "$wt/w" -b ligada 2> /dev/null || return 1
  REPO="$wt/w"
  echo ligada > "$REPO/f"
  git -C "$REPO" add f
  dated "$NEW" 'feat: ligada'
  hooked merge -q t
  [[ "$STATUS" -ne 0 ]] || return 1
  echo resolvido > "$REPO/f"
  git -C "$REPO" add f
  hooked commit -q -m 'Merge t'
  want 0
}

# Branch ou tag chamada MERGE_HEAD não é um merge em curso.
case_hook_ref_merge_head() {
  local ref h
  for ref in branch tag; do
    hook_repo
    git -C "$REPO" "$ref" MERGE_HEAD
    h="$(head_sha)"
    hooked commit -q --allow-empty -m 'feat: sem'
    want 1 'falta o trailer' && [[ "$(head_sha)" == "$h" ]] || return 1
  done
}

# A linha --- não encerra a mensagem: o que vem depois é o último parágrafo.
case_divisor() {
  local base body=$'feat: a\n\nEntrega: D16\n\n---\n\ntexto depois'
  new_repo
  message "$NEW" "$body"
  want 1 'falta o trailer' || return 1
  base="$(head_sha)"
  dated "$NEW" "$body"
  run --range "$base..HEAD"
  want 1 'falta o trailer'
}

# Entre commentChar e commentString vale a última definida, também entre
# arquivos: quem escreve os comentários é o próprio git.
case_hook_comentario_ultimo() {
  local pair
  hook_repo
  for pair in 'commentString commentChar' 'commentChar commentString'; do
    printf '[core]\n\t%s = "%%"\n' "${pair% *}" > "$REPO/.git/global"
    git -C "$REPO" config --unset-all core.commentChar
    git -C "$REPO" config --unset-all core.commentString
    git -C "$REPO" config "core.${pair#* }" ';'
    echo "$pair" >> "$REPO/g"
    git -C "$REPO" add g
    GIT_CONFIG_GLOBAL="$REPO/.git/global" GIT_EDITOR="sed -i '1i titulo\n\nEntrega: D16'" hooked commit -q
    want 0 || { echo "  ordem $pair"; return 1; }
  done
}

# Com auto e uma linha com # na mensagem, o git comenta com outro caractere: o
# hook não o sabe, e a recusa diz a causa.
case_hook_comentario_auto() {
  hook_repo
  hooked -c core.commentChar=auto commit -q --allow-empty -m 'feat: sem'
  want 1 'fixe um caractere' || return 1
  hooked commit -q --allow-empty -m 'feat: sem'
  [[ "$OUT" != *'fixe um caractere'* ]]
}

case_com; report "os três formatos de id passam" $?
case_sem_dois_errado; report "sem, dois ou errado sai 1" $?
case_data; report "commit antes da data passa; na data, não" $?
case_range; report "--range aponta cada commit ruim e pula o merge" $?
case_hostil; report "mensagem hostil não é executada nem impressa" $?
case_invalido; report "intervalo inválido, raso e uso errado saem 2" $?
case_evento; report "fora de PR o --range sai 0" $?
case_hook; report "o hook recusa o commit sem trailer e sem o script" $?
case_hook_merge; report "o hook deixa o merge passar" $?
case_hook_editor; report "o hook lê a mensagem do editor" $?
case_config; report "configuração de trailer não muda o veredito" $?

case_committer; report "vale a data do committer, não a do autor" $?
case_hook_merge_worktree; report "o hook deixa o merge passar numa worktree ligada" $?
case_hook_ref_merge_head; report "branch ou tag MERGE_HEAD não dispensa o trailer" $?
case_divisor; report "a linha --- não esconde o que vem depois" $?
case_hook_comentario_ultimo; report "vale o último caractere de comentário definido" $?
case_hook_comentario_auto; report "com commentChar=auto a recusa diz a causa" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
