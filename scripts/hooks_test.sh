#!/usr/bin/env bash
# Testes dos hooks (scripts/hooks/), de scripts/install-hooks.sh, do gate
# chamado de dentro de um hook numa worktree ligada e do .gitignore do .tools.
# Tudo em repositórios temporários (gate_testlib.sh).
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do gate, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/gate_testlib.sh"

# O commit-msg chama o check-trailer; o trailer tem os próprios testes.
fake_trailer() {
  printf '#!/usr/bin/env bash\nexit 0\n' > "$REPO/scripts/check-trailer.sh"
}

# Repositório com os hooks reais, um check-terms e um check-trailer falsos que
# passam e um gate falso que grava os argumentos e as variáveis GIT_DIR e GIT_INDEX_FILE que
# recebeu.
hooks_repo() {
  new_dir REPO
  new_dir MARKS
  git -C "$REPO" init -q
  mkdir -p "$REPO/scripts"
  cp -R "$SCRIPT_DIR/hooks" "$REPO/scripts/hooks"
  cp "$SCRIPT_DIR/install-hooks.sh" "$REPO/scripts/"
  printf "#!/usr/bin/env bash\necho \"args=\$*;dir=\${GIT_DIR-};index=\${GIT_INDEX_FILE-}\" >> '%s/gate'\nexit \"\${GATE_EXIT:-0}\"\n" \
    "$MARKS" > "$REPO/scripts/gate.sh"
  printf '#!/usr/bin/env bash\nexit 0\n' > "$REPO/scripts/check-terms.sh"
  fake_trailer
}

# Toda chamada do gate veio sem argumento e sem as variáveis do git.
gate_calls_clean() { # <número de chamadas>
  local line n=0
  while IFS= read -r line; do
    [[ "$line" == "args=;dir=;index=" ]] || return 1
    n=$((n + 1))
  done < "$MARKS/gate"
  [[ "$n" -eq "$1" ]]
}

case_install_hooks() {
  local v
  hooks_repo
  git -C "$REPO" config --add core.hooksPath x
  git -C "$REPO" config --add core.hooksPath y
  (cd "$REPO/scripts" && bash install-hooks.sh > /dev/null) || return 1
  v="$(git -C "$REPO" config --get-all core.hooksPath)"
  [[ "$v" == "scripts/hooks" ]] || return 1
  (cd "$REPO" && bash scripts/install-hooks.sh > /dev/null) || return 1
  v="$(git -C "$REPO" config --get-all core.hooksPath)"
  [[ "$v" == "scripts/hooks" ]] || return 1
  new_dir v
  STATUS=0
  (cd "$v" && bash "$SCRIPT_DIR/install-hooks.sh" > /dev/null 2>&1) || STATUS=$?
  [[ "$STATUS" -eq 2 ]]
}

commits() {
  "${GIT[@]}" -C "$REPO" rev-list --all --count
}

case_pre_commit() {
  hooks_repo
  (cd "$REPO" && bash scripts/install-hooks.sh > /dev/null) || return 1
  "${GIT[@]}" -C "$REPO" add -A
  "${GIT[@]}" -C "$REPO" commit -q -m um || return 1
  [[ "$(commits)" -eq 1 ]] && gate_calls_clean 1 || return 1
  echo x > "$REPO/x"
  "${GIT[@]}" -C "$REPO" add x
  GATE_EXIT=1 "${GIT[@]}" -C "$REPO" commit -q -m dois 2> /dev/null && return 1
  [[ "$(commits)" -eq 1 ]] || return 1
  "${GIT[@]}" -C "$REPO" commit -q -a -m tres || return 1
  [[ "$(commits)" -eq 2 ]] && gate_calls_clean 3
}

# O push sai de uma worktree ligada, onde o git exporta GIT_DIR ao hook.
case_pre_push() {
  local bare base
  hooks_repo
  new_dir bare
  new_dir base
  git -C "$bare" init -q --bare
  "${GIT[@]}" -C "$REPO" add -A
  "${GIT[@]}" -C "$REPO" commit -q -m um || return 1
  (cd "$REPO" && bash scripts/install-hooks.sh > /dev/null) || return 1
  git -C "$REPO" worktree add -q "$base/wt" -b ligada 2> /dev/null || return 1
  GATE_EXIT=1 "${GIT[@]}" -C "$base/wt" push -q "$bare" HEAD:refs/heads/main 2> /dev/null &&
    return 1
  "${GIT[@]}" -C "$base/wt" push -q "$bare" HEAD:refs/heads/main 2> /dev/null || return 1
  [[ "$(git -C "$bare" rev-list --all --count)" -eq 1 ]] && gate_calls_clean 2
}

# Repositório com o gate real, os hooks reais e um teste de scripts/ que usa
# o git num repositório temporário próprio (como os testes de verdade).
worktree_repo() {
  new_repo
  cp -R "$SCRIPT_DIR/hooks" "$REPO/scripts/hooks"
  cp "$SCRIPT_DIR/install-hooks.sh" "$REPO/scripts/"
  fake_trailer
  cat > "$REPO/scripts/repo_test.sh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
# Nenhum índice ou repositório do hook chega aos testes.
[[ -z "${GIT_DIR:-}${GIT_INDEX_FILE:-}${DEVSTACK_HOOK_INDEX:-}" ]] || exit 1
d="$(mktemp -d)"
git init -q "$d"
echo x > "$d/f"
git -C "$d" add f
git -C "$d" -c user.name=t -c user.email=t@example.invalid \
  -c commit.gpgsign=false commit -q -m t
git -C "$d" config core.bare true
rm -rf -- "$d"
EOF
  echo um > "$REPO/LEIA"
  commit_all base
}

# O commit <mensagem> entrou sozinho na worktree <wt>, o índice dela bate com
# o HEAD, e o checkout principal (HEAD <head>, <n> entradas) não mudou.
intact() { # <wt> <head anterior da wt> <mensagem> <head principal> <n>
  local wt=$1
  [[ "$(git -C "$wt" rev-parse HEAD^)" == "$2" ]] || return 1
  [[ "$(git -C "$wt" log -1 --format=%s)" == "$3" ]] || return 1
  [[ "$(git -C "$wt" ls-files | wc -l)" -eq "$(git -C "$wt" ls-tree -r HEAD | wc -l)" ]] ||
    return 1
  [[ "$(git -C "$REPO" rev-parse HEAD)" == "$4" ]] || return 1
  [[ "$(git -C "$REPO" ls-files | wc -l)" -eq "$5" ]] || return 1
  [[ "$(git -C "$REPO" config --bool core.bare)" == false ]] || return 1
  git -C "$REPO" status --porcelain > /dev/null && git -C "$wt" status --porcelain > /dev/null
}

# F01: dentro do hook, numa worktree ligada, o git exporta GIT_DIR e
# GIT_INDEX_FILE absolutos; o gate não pode deixá-los chegar aos testes.
case_worktree_ligada() {
  local base wt head main n gitdir
  worktree_repo
  new_dir base
  wt="$base/wt"
  git -C "$REPO" worktree add -q "$wt" -b ligada 2> /dev/null || return 1
  ln -s "$TOOLS" "$wt/.tools"
  (cd "$REPO" && bash scripts/install-hooks.sh > /dev/null) || return 1
  main="$(git -C "$REPO" rev-parse HEAD)"
  n="$(git -C "$REPO" ls-files | wc -l)"

  head="$(git -C "$wt" rev-parse HEAD)"
  echo dois >> "$wt/LEIA"
  git -C "$wt" add LEIA
  "${GIT[@]}" -C "$wt" commit -q -m wt1 > /dev/null 2>&1 || return 1
  intact "$wt" "$head" wt1 "$main" "$n" || return 1

  head="$(git -C "$wt" rev-parse HEAD)"
  echo tres >> "$wt/LEIA"
  "${GIT[@]}" -C "$wt" commit -q -a -m wt2 > /dev/null 2>&1 || return 1
  intact "$wt" "$head" wt2 "$main" "$n" || return 1

  # O gate chamado direto com o ambiente de um hook também se protege.
  head="$(git -C "$wt" rev-parse HEAD)"
  gitdir="$(git -C "$wt" rev-parse --absolute-git-dir)"
  (cd "$wt" && GIT_DIR="$gitdir" GIT_INDEX_FILE="$gitdir/index" \
    bash scripts/gate.sh > /dev/null 2>&1) || return 1
  [[ "$(git -C "$wt" rev-parse HEAD)" == "$head" ]] &&
    intact "$wt" "$(git -C "$wt" rev-parse HEAD^)" wt2 "$main" "$n"
}

# O .gitignore cobre o .tools também quando ele é um symlink.
case_gitignore_tools() {
  local d
  new_dir d
  git -C "$d" init -q
  cp "$ROOT/.gitignore" "$d/.gitignore"
  ln -s "$TOOLS" "$d/.tools"
  git -C "$d" check-ignore -q .tools || return 1
  [[ "$(git -C "$d" status --porcelain)" == "?? .gitignore" ]]
}

case_install_hooks; report "install-hooks aponta core.hooksPath e é idempotente" $?
case_pre_commit; report "pre-commit chama o gate sem argumento nem GIT_*" $?
case_pre_push; report "pre-push chama o gate sem argumento nem GIT_*" $?
case_worktree_ligada; report "gate num hook de worktree ligada não toca o repositório" $?
case_gitignore_tools; report ".gitignore cobre o symlink .tools" $?
finish
