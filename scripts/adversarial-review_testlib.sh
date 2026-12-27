# shellcheck shell=bash
# Biblioteca dos testes do adversarial-review.sh, carregada por `source`:
# repositório temporário com uma cópia do verificador, execução e conferência.
unset CDPATH
unset GIT_DIR GIT_INDEX_FILE GIT_WORK_TREE GIT_COMMON_DIR

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
REPO=""
OUT=""
ERR=""
STATUS=0
FAILED=0
TMPDIRS=()

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    chmod -R u+rwX -- "$d" 2> /dev/null
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

# Grava o stdin em <arquivo> do repositório.
put() { # <arquivo>
  mkdir -p "$REPO/$(dirname "$1")"
  cat > "$REPO/$1"
}

# A base passa a ser a árvore como está.
commit_base() {
  git -C "$REPO" -c core.safecrlf=false add -A
  git -C "$REPO" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false \
    -c core.hooksPath=/dev/null commit -q --allow-empty -m base
}

new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
  mkdir -p "$REPO/scripts/governance" "$REPO/scripts/shell"
  cp -R "$SCRIPT_DIR/adversarial-review.sh" "$SCRIPT_DIR/check-shell-lints.sh" \
    "$SCRIPT_DIR/adversarial" "$SCRIPT_DIR/shell-lints" "$REPO/scripts/"
  cp "$SCRIPT_DIR/governance/golangci-exclusions.awk" "$REPO/scripts/governance/"
  cp "$SCRIPT_DIR/shell/shebang.sh" "$REPO/scripts/shell/"
  commit_base
}

# Roda o verificador na raiz do repositório com os argumentos como estão.
run_raw() {
  local errfile
  errfile="$(mktemp)"
  STATUS=0
  OUT="$(cd "$REPO" && bash scripts/adversarial-review.sh "$@" 2> "$errfile")" || STATUS=$?
  ERR="$(< "$errfile")"
  rm -f -- "$errfile"
}

run_check() {
  run_raw --base HEAD "$@"
}

# Confere o código e os achados ("arquivo: [id] linha N", em ordem).
expect() { # <código> <achado...>
  local code=$1 want="" a got
  shift
  for a in "$@"; do want+="$a"$'\n'; done
  [[ "$STATUS" -eq "$code" ]] || { echo "  código $STATUS, quero $code: $OUT $ERR"; return 1; }
  got="$(sed -E 's/^(.*: \[AR-[0-9]\] linha [0-9]+): .+$/\1/' <<< "$OUT")"
  [[ "$got" == "${want%$'\n'}" ]] ||
    { printf '  saída:\n%s\n  quero:\n%s\n' "$OUT" "$want"; return 1; }
}

# O par de cada regra: o stdin, novo em <arquivo>, dá um achado de <id> em
# cada uma das <linhas>; já na base, com outra linha mudada, não dá nenhum.
expect_pair() { # <arquivo> <id> <linhas separadas por espaço>
  local n want=()
  new_repo
  put "$1"
  for n in $3; do want+=("$1: [$2] linha $n"); done
  run_raw --base HEAD
  expect 1 "${want[@]}" || { echo "  nova: $1"; return 1; }
  commit_base
  printf '\n' >> "$REPO/$1"
  run_raw --base HEAD
  expect 0 || { echo "  já na base: $1"; return 1; }
}

# O stdin, novo em <arquivo>, não é achado.
expect_clean() { # <arquivo>
  new_repo
  put "$1"
  run_raw --base HEAD
  expect 0 || { echo "  devia passar: $1"; return 1; }
}

# Espera o código 2: aviso no stderr sem --json, item unverified com ele.
expect_unverified() { # <trecho do aviso> <argumentos...>
  local reason=$1
  shift
  run_raw "$@"
  [[ "$STATUS" -eq 2 && -z "$OUT" && "$ERR" == *"$reason"* ]] || { echo "  texto: $STATUS $OUT $ERR"; return 1; }
  run_raw --json "$@"
  { [[ "$STATUS" -eq 2 ]] && jq -e --arg w "$reason" '.schema == 1 and .exit == 2 and (.items | length) == 1 and
      .items[0].state == "unverified" and .items[0].id == "adversarial-review" and
      (.items[0].detail | contains($w))' <<< "$OUT" > /dev/null; } || { echo "  json: $STATUS $OUT"; return 1; }
}

report() { # <nome> <código>
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}
