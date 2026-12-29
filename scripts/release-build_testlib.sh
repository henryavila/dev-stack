#!/usr/bin/env bash
# Biblioteca dos testes da release (ADR 0030, itens 1 e 5). Nada é publicado: as
# tags moram em clones temporários, o endereço da release é uma pasta em
# file:// e git, gh, sudo e apt-get do PATH do bootstrap.sh são falsos.
unset CDPATH

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
OUT="" ERR="" STATUS=0 FAILED=0
WORK="$(mktemp -d)" || exit 2
RELEASES="$WORK/releases"
FAKES="$WORK/falsos"

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  rm -rf -- "$WORK"
}
trap cleanup EXIT

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=teste GIT_AUTHOR_EMAIL=teste@example.invalid
export GIT_COMMITTER_NAME=teste GIT_COMMITTER_EMAIL=teste@example.invalid

mkdir -p "$RELEASES" "$FAKES"
printf '#!/bin/sh\nexit 0\n' > "$FAKES/git"
cp -- "$FAKES/git" "$FAKES/gh"
printf '#!/bin/sh\necho "chamada inesperada ao apt" >&2\nexit 97\n' > "$FAKES/sudo"
cp -- "$FAKES/sudo" "$FAKES/apt-get"
chmod 755 "$FAKES"/*

capture() { # <comando...>
  STATUS=0
  "$@" > "$WORK/out" 2> "$WORK/err" < /dev/null || STATUS=$?
  OUT="$(< "$WORK/out")" ERR="$(< "$WORK/err")"
}

report() { # <nome> <código>
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    printf 'FAIL %s\n  status=%s\n  stdout: %s\n  stderr: %s\n' "$1" "$STATUS" "$OUT" "$ERR"
    FAILED=$((FAILED + 1))
  fi
}

finish() {
  [[ "$FAILED" -eq 0 ]] || exit 1
  exit 0
}

sha_of() { # <arquivo>
  local s
  s="$(sha256sum < "$1")"
  printf '%s' "${s%% *}"
}

# Edita <arquivo> com um programa sed; se nada mudou, o teste não vale: sai 2.
edit() { # <arquivo> <programa sed>
  sed -E "$2" "$1" > "$WORK/editado" || exit 2
  if cmp -s "$WORK/editado" "$1"; then
    echo "a edição não mudou $1: $2" >&2
    exit 2
  fi
  cat "$WORK/editado" > "$1"
}

# Aponta a base do download do bootstrap.sh <arquivo> para $RELEASES.
local_base() { # <arquivo>
  edit "$1" "s|^base_url=.*|base_url=\"file://$RELEASES\"|"
}

prova() { # <versão>
  capture env "PATH=$FAKES:$PATH" bash "$ROOT/scripts/release-prova.sh" "file://$RELEASES" "$1"
}
