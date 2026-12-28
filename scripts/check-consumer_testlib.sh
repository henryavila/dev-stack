#!/usr/bin/env bash
# Biblioteca dos testes do scripts/check-consumer.sh: repositório temporário
# com uma cópia do verificador, um commit base e os arquivos de corpo e casos.
unset CDPATH GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
GIT=(git -c user.name=consumer-test -c user.email=consumer-test@example.invalid
  -c commit.gpgsign=false -c init.defaultBranch=main)
WORK="" REPO="" BASE="" BODY="" CASES="" OUT="" ERR="" STATUS=0 FAILED=0
TMPDIRS=()

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

# Tabela padrão: os ids vão como argumentos.
table() { # <id...>
  local id
  printf '# Consumidores\n\nTexto.\n\n| id | projeto | necessidade | marco |\n|---|---|---|---|\n'
  for id in "$@"; do
    printf '| %s | app-a | algo | M1 |\n' "$id"
  done
}

# Repositório com a tabela e um provider na base; o head ainda é a base.
new_repo() {
  WORK="$(mktemp -d)"
  TMPDIRS+=("$WORK")
  REPO="$WORK/repo" BODY="$WORK/body" CASES="$WORK/cases"
  "${GIT[@]}" init -q "$REPO"
  mkdir -p "$REPO/scripts" "$REPO/docs" "$REPO/internal/provider/velho"
  cp "$SCRIPT_DIR/check-consumer.sh" "$REPO/scripts/"
  table app-a-redis app-a-site > "$REPO/docs/consumers.md"
  printf 'package velho\n' > "$REPO/internal/provider/velho/velho.go"
  commit_all base
  BASE="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)"
  : > "$BODY"
  printf 'caso container/redis_responde consumidores=app-a-redis\n' > "$CASES"
}

commit_all() { # <mensagem>
  "${GIT[@]}" -C "$REPO" add -A
  "${GIT[@]}" -C "$REPO" commit -q --allow-empty -m "$1"
}

# Cria <caminho> no head.
change() { # <caminho...>
  local p
  for p in "$@"; do
    mkdir -p "$REPO/$(dirname -- "$p")"
    printf 'conteudo %s\n' "$p" >> "$REPO/$p"
  done
  commit_all mudanca
}

# Repositório com um PR de funcionalidade.
new_feature() {
  new_repo
  change internal/provider/redis/redis.go
}

body() { # <linha...>
  printf '%s\n' "$@" > "$BODY"
}

pair() { # <id> <ambiente/caso>
  printf 'Consumidor: %s\nProva: %s\n' "$1" "$2" >> "$BODY"
}

run_args() { # <argumento...>
  STATUS=0
  OUT="$(cd "$WORK" && bash "$REPO/scripts/check-consumer.sh" "$@" 2> "$WORK/err")" || STATUS=$?
  ERR="$(<"$WORK/err")"
}

run_check() {
  run_args --body "$BODY" --cases "$CASES" --base "$BASE"
}

# Confere o código e que cada trecho aparece na saída (stdout e stderr).
expect() { # <código> <trecho...>
  local code=$1 part
  shift
  [[ "$STATUS" -eq "$code" ]] || { printf '  código %s, quero %s: %q %q\n' "$STATUS" "$code" "$OUT" "$ERR"; return 1; }
  for part in "$@"; do
    [[ "$OUT"$'\n'"$ERR" == *"$part"* ]] || { printf '  sem %q em: %q %q\n' "$part" "$OUT" "$ERR"; return 1; }
  done
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

finish() {
  [[ "$FAILED" -eq 0 ]] || exit 1
  exit 0
}
