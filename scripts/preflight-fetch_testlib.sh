#!/usr/bin/env bash
# Biblioteca dos testes do preflight/fetch.sh (ADR 0030, item 4; A9): projeto,
# HOME e origem em pastas temporárias, com file:// e o curl real. Nada usa a
# rede nem o HOME de quem roda.
unset CDPATH

FETCH="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)/preflight/fetch.sh"
ZEROS=0000000000000000000000000000000000000000000000000000000000000000
VERSION=v0.1.0
WORK="" PROJECT="" CACHE_HOME="" ORIGIN="" BIN="" CACHE="" LOCK="" HASH=""
OUT="" ERR="" STATUS=0 FAILED=0
ENVS=()
TMPDIRS=()
case "$(uname -m)" in
  x86_64) PLATFORM=linux-amd64 ;;
  *) PLATFORM=linux-arm64 ;;
esac

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

# Pastas novas; o projeto e o HOME têm espaço no nome. $BIN vem na frente do
# PATH, para os falsos de cada caso.
new_case() {
  WORK="$(mktemp -d)" || exit 2
  TMPDIRS+=("$WORK")
  PROJECT="$WORK/meu projeto" ORIGIN="$WORK/origem" BIN="$WORK/bin"
  CACHE_HOME="$WORK/minha casa"
  LOCK="$PROJECT/.devstack/devstack.lock"
  mkdir -p "$PROJECT/.devstack" "$ORIGIN" "$BIN" "$CACHE_HOME"
  ENVS=("HOME=$CACHE_HOME")
  set_cache "$CACHE_HOME/.cache"
}

# Onde o binário da $VERSION fica no cache de base <pasta>.
set_cache() { # <pasta>
  CACHE="$1/devstack/$VERSION/$PLATFORM"
}

# Lock com o hash na plataforma da máquina e outro, errado, na outra: quem lê a
# linha trocada não passa na conferência.
write_lock() { # <versão> <hash> [plataforma]
  local amd64=$ZEROS arm64=$ZEROS
  if [[ "${3:-$PLATFORM}" == linux-amd64 ]]; then amd64=$2; else arm64=$2; fi
  printf 'schema = 1\n\n[devstack]\nversion = "%s"\n\n[devstack.sha256]\nlinux-amd64 = "%s"\nlinux-arm64 = "%s"\n' \
    "$1" "$amd64" "$arm64" > "$LOCK"
}

hash_of() { # <arquivo>
  local line
  line="$(sha256sum < "$1")"
  printf '%s' "${line%% *}"
}

# Publica <conteúdo> como a <versão> e aponta o lock para ela.
publish() { # <versão> <conteúdo> [plataforma]
  local platform="${3:-$PLATFORM}"
  VERSION=$1
  mkdir -p "$ORIGIN/$1"
  printf '%s\n' "$2" > "$ORIGIN/$1/devstack-$platform"
  HASH="$(hash_of "$ORIGIN/$1/devstack-$platform")"
  write_lock "$1" "$HASH" "$platform"
  set_cache "$CACHE_HOME/.cache"
}

# Roda <comando> e guarda o código e as duas saídas.
capture() { # <comando...>
  STATUS=0
  "$@" > "$WORK/out" 2> "$WORK/err" || STATUS=$?
  load_output
}

load_output() {
  OUT="$(<"$WORK/out")" ERR="$(<"$WORK/err")"
}

# Roda com os argumentos dados, num ambiente limpo.
run_args() { # <argumento...>
  capture env -i PATH="$BIN:$PATH" "${ENVS[@]}" "$FETCH" "$@"
}

run_fetch() {
  run_args --project "$PROJECT" --base-url "file://$ORIGIN"
}

# sha256sum que faz a conta certa e depois roda <código sh>, com o número da
# chamada em $n.
fake_sha256sum() { # <código sh>
  rm -f "$WORK/chamadas"
  cat > "$BIN/sha256sum" << EOF
#!/bin/sh
echo >> '$WORK/chamadas'
n=\$(wc -l < '$WORK/chamadas')
$(type -P sha256sum)
$1
EOF
  chmod 755 "$BIN/sha256sum"
}

# Os nomes na pasta do cache, com os ocultos, separados por espaço.
listing() {
  local f names=()
  for f in "$CACHE"/* "$CACHE"/.[!.]*; do
    [[ -e "$f" || -L "$f" ]] && names+=("${f##*/}")
  done
  printf '%s' "${names[*]}"
}

# Saiu 0, com o caminho e mais nada no stdout, e o binário é o do lock.
served() {
  [[ "$STATUS" -eq 0 ]] && cmp -s "$WORK/out" <(printf '%s\n' "$CACHE/devstack") &&
    [[ -x "$CACHE/devstack" && "$(hash_of "$CACHE/devstack")" == "$HASH" ]]
}

# Saiu com <código>, sem nada no stdout, e o stderr traz <trecho>.
refused() { # <código> <trecho>
  [[ "$STATUS" -eq "$1" && ! -s "$WORK/out" && "$ERR" == *"$2"* ]]
}

# Espera <comando> dar certo, até 10 s.
wait_for() { # <comando...>
  local _
  for _ in {1..200}; do
    "$@" && return 0
    sleep 0.05
  done
  return 1
}

report() { # <nome> <código>
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    printf 'FAIL %s\n  status=%s\n  stdout: %q\n  stderr: %s\n' "$1" "$STATUS" "$OUT" "$ERR"
    FAILED=$((FAILED + 1))
  fi
}

finish() {
  [[ "$FAILED" -eq 0 ]] || exit 1
  exit 0
}
