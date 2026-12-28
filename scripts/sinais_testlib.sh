#!/usr/bin/env bash
# Biblioteca dos testes do scripts/sinais.sh: repositório temporário com
# datas fixas, uma cópia dos verificadores (fora do índice) e um gh falso, o
# único no PATH que os testes usam. Nenhum acesso à rede.
unset CDPATH GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
GIT=(git -c user.name=sinais-test -c user.email=autor-secreto@example.invalid
  -c commit.gpgsign=false -c init.defaultBranch=main -c core.hooksPath=/dev/null)
TODAY=2026-03-31
WORK="" REPO="" GH="" OUT="" ERR="" STATUS=0 FAILED=0
CI_MODE=true
TMPDIRS=()

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

# Data de <n> dias antes de TODAY, ao meio-dia UTC.
ago() { # <n>
  printf '%sT12:00:00Z' "$(date -u -d "$TODAY - $1 days" +%F)"
}

# gh falso: responde só aos pedidos esperados, com os arquivos de $GH; o resto
# vai para $GH/inesperado e sai 97. $GH/falha.<nome> faz o pedido falhar.
fake_gh() {
  mkdir -p "$WORK/bin" "$GH"
  cat > "$WORK/bin/gh" << 'EOT'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$GH/log"
reply() { # <nome> <arquivo>
  [[ ! -e "$GH/falha.$1" ]] || exit 1
  cat -- "$2"
  exit 0
}
unexpected() {
  printf '%s\n' "$*" >> "$GH/inesperado"
  exit 97
}
[[ "$1" == api ]] || unexpected "$@"
shift
paged=0
if [[ "$1" == --paginate ]]; then
  paged=1
  shift
fi
path=$1
shift
# Paginar um per_page=1 faria um pedido por run da história.
[[ "$paged" -eq 0 || "$path" != *per_page=1 && "$path" != *'per_page=1&'* ]] || unexpected --paginate "$path"
base=repos/dono/repo
if [[ "$path" == "$base/issues" && $# -gt 0 ]]; then
  [[ ! -e "$GH/falha.create" ]] || exit 1
  printf '%s\n' "$@" >> "$GH/criadas"
  echo '{}'
  exit 0
fi
[[ $# -eq 0 ]] || unexpected "$path" "$@"
# Uma lista sem --paginate perderia as páginas seguintes.
[[ "$paged" -eq 1 || "$path" != *per_page=100* ]] || unexpected sem-paginate "$path"
case "$path" in
  "$base/actions/workflows/e2e.yml/runs?branch=main&event=push&status=success&per_page=1") reply runs "$GH/runs.json" ;;
  "$base/actions/workflows/e2e.yml/runs?branch=main&event=push&status=success&per_page=1&created="*)
    day=${path##*=}
    [[ -e "$GH/dia.$day" ]] && reply day "$GH/dia.$day"
    reply day "$GH/dia.nada"
    ;;
  "$base/pulls?state=open&per_page=100") reply pulls "$GH/pulls.json" ;;
  "$base/commits/"*"/check-runs?check_name=e2e-wsl&per_page=100")
    sha=${path#"$base/commits/"}
    sha=${sha%%/*}
    [[ -e "$GH/checks.$sha" ]] && reply checks "$GH/checks.$sha"
    reply checks "$GH/checks.nada"
    ;;
  "$base/issues?state=open&per_page=100") reply issues "$GH/issues.json" ;;
  user) reply user "$GH/user.json" ;;
  *) unexpected "$path" ;;
esac
EOT
  chmod +x "$WORK/bin/gh"
  echo '[]' > "$GH/pulls.json"
  echo '[]' > "$GH/issues.json"
  echo '{"total_count":0,"workflow_runs":[]}' > "$GH/dia.nada"
  echo '{"check_runs":[]}' > "$GH/checks.nada"
  echo '{"login":"pessoa"}' > "$GH/user.json"
}

# Último e2e verde: <commit> rodado há <n> dias.
green() { # <commit> <n>
  jq -n --arg s "$1" --arg d "$(ago "$2")" \
    '{total_count: 1, workflow_runs: [{head_sha: $s, created_at: $d}]}' > "$GH/runs.json"
}

# Commit com data de <n> dias atrás e o trailer Entrega: avulso, se a
# mensagem não traz outro; cada caminho ganha uma linha.
commit() { # <n> <mensagem> [caminho...]
  local msg=$2
  [[ "$msg" == *Entrega:* ]] || msg+=$'\n\nEntrega: avulso'
  bare "$1" "$msg" "${@:3}"
}

# Igual, com a mensagem como veio.
bare() { # <n> <mensagem> [caminho...]
  local d
  d="$(ago "$1")"
  shift
  dated "$d" "$@"
}

# Igual, com a data e a hora dadas.
dated() { # <data ISO> <mensagem> [caminho...]
  local d=$1 msg=$2 p
  shift 2
  for p in "$@"; do
    mkdir -p -- "$REPO/$(dirname -- "$p")"
    printf 'linha\n' >> "$REPO/$p"
    "${GIT[@]}" -C "$REPO" add -- "$p"
  done
  GIT_AUTHOR_DATE="$d" GIT_COMMITTER_DATE="$d" "${GIT[@]}" -C "$REPO" commit -q --allow-empty -m "$msg"
}

head_sha() {
  "${GIT[@]}" -C "$REPO" rev-parse HEAD
}

# Merge --no-ff da branch <nome> na main, com data de <n> dias atrás.
merge() { # <n> <branch>
  local d
  d="$(ago "$1")"
  "${GIT[@]}" -C "$REPO" checkout -q main
  GIT_AUTHOR_DATE="$d" GIT_COMMITTER_DATE="$d" "${GIT[@]}" -C "$REPO" merge -q --no-ff -m "Merge $2" "$2"
}

branch() { # <nome>
  "${GIT[@]}" -C "$REPO" checkout -q -b "$1"
}

# Repositório em que todo sinal está ok: um commit antigo e o e2e verde nele.
new_repo() {
  WORK="$(mktemp -d)"
  TMPDIRS+=("$WORK")
  REPO="$WORK/repo" GH="$WORK/gh" CI_MODE=true
  "${GIT[@]}" init -q "$REPO"
  mkdir -p "$REPO/scripts"
  cp -R "$SCRIPT_DIR"/{sinais.sh,sinais,check-governance.sh,governance,shell,limits,check-shell-lints.sh,shell-lints,check-trailer.sh} \
    "$REPO/scripts/"
  printf '/scripts/%s\n' sinais.sh sinais/ check-governance.sh governance/ shell/ \
    check-shell-lints.sh shell-lints/ limits/ check-trailer.sh >> "$REPO/.git/info/exclude"
  fake_gh
  commit 60 'chore: base' scripts/base_test.sh
  green "$(head_sha)" 0
}

run() { # <argumento...>
  STATUS=0
  OUT="$(cd "$WORK" && env PATH="$WORK/bin:$PATH" GH="$GH" GITHUB_REPOSITORY=dono/repo \
    GITHUB_REPOSITORY_OWNER=dono GITHUB_ACTIONS="$CI_MODE" bash "$REPO/scripts/sinais.sh" --hoje "$TODAY" "$@" 2> "$WORK/err")" ||
    STATUS=$?
  ERR="$(<"$WORK/err")"
}

show_failure() {
  printf '  código %s\n  stdout: %q\n  stderr: %q\n' "$STATUS" "$OUT" "$ERR"
  [[ ! -s "$GH/inesperado" ]] || printf '  gh inesperado: %s\n' "$(< "$GH/inesperado")"
}

# A linha do sinal <nome> tem o estado <estado> e o valor contém <trecho>.
expect_row() { # <nome> <estado> [trecho do valor]
  local name value limit state
  while IFS=$'\t' read -r name value limit state; do
    [[ "$name" == "$1" ]] || continue
    [[ "$state" == "$2" && "$value" == *"${3:-}"* && -n "$limit" && ! -s "$GH/inesperado" ]] && return 0
    break
  done <<< "$OUT"
  show_failure
  return 1
}

# Roda e confere a linha de um sinal.
check() { # <nome> <estado> [trecho do valor]
  run --hoje "$TODAY"
  expect_row "$@"
}

expect_code() { # <código>
  [[ "$STATUS" -eq "$1" && ! -s "$GH/inesperado" ]] && return 0
  show_failure
  return 1
}

run_case() { # <função> <descrição>
  if "$1"; then
    echo "ok $2"
  else
    echo "FAIL $2"
    FAILED=$((FAILED + 1))
  fi
}

finish() {
  [[ "$FAILED" -eq 0 ]] || exit 1
  exit 0
}
