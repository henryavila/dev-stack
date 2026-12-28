#!/usr/bin/env bash
# Testes do preflight/fetch.sh (ADR 0030, item 4; A9) quando uma ferramenta
# falha, com o stderr que não aceita escrita, com POSIXLY_CORRECT e as
# permissões do que ele cria.
set -uo pipefail
# shellcheck source=/dev/null # caminho montado em tempo de execução
source "$(dirname -- "${BASH_SOURCE[0]}")/preflight-fetch_testlib.sh"

fake() { # <programa> <código sh>
  printf '#!/bin/sh\n%s\n' "$2" > "$BIN/$1"
  chmod 755 "$BIN/$1"
}

# Não conferir não é adulterado: 1, sem baixar e sem apagar nada. Vale também
# para o sha256sum que sai 0 sem dizer o hash.
case_cannot_check() {
  local how
  for how in 'exit 1' 'exit 0' 'echo lixo'; do
    new_case
    publish v0.1.0 binario
    run_fetch
    fake sha256sum "$how"
    fake curl ": > '$WORK/chamado'; exit 7"
    run_fetch
    refused 1 "não deu para conferir" && [[ "$ERR" != *adulterado* &&
      ! -e "$WORK/chamado" && "$(<"$CACHE/devstack")" == binario &&
      "$(listing)" == devstack ]] || return 1
  done
}

# O sha256sum que para de funcionar na limpeza: o arquivo volta para o lugar.
case_cannot_check_cleanup() {
  new_case
  publish v0.1.0 binario
  mkdir -p "$CACHE"
  printf 'adulterado\n' > "$CACHE/devstack"
  rm -r "$ORIGIN"
  fake_sha256sum "[ \"\$n\" -ne 2 ] || exit 1"
  run_fetch
  refused 1 download && [[ "$(listing)" == devstack && "$(<"$CACHE/devstack")" == adulterado ]]
}

# Depois do download, cada ferramenta que falha: 1, sem caminho e sem sobra.
case_after_download() {
  local tool
  for tool in sha256sum chmod mv; do
    new_case
    publish v0.1.0 binario
    fake "$tool" 'exit 1'
    run_fetch
    refused 1 "não deu para" && [[ -z "$(listing)" ]] || return 1
  done
}

case_permissions() {
  local before path
  new_case
  publish v0.1.0 binario
  before="$(umask)"
  umask 022
  run_fetch
  umask "$before"
  served || return 1
  for path in "$CACHE_HOME/.cache/devstack" "${CACHE%/*}" "$CACHE" "$CACHE/devstack"; do
    [[ "$(stat -c %a "$path")" == 700 ]] || return 1
  done
}

# Com POSIXLY_CORRECT, o GNU lê como nome o "--" que vem depois do primeiro
# operando. O chmod do host pode não ser o do GNU: o falso recusa a forma.
case_posixly_correct() {
  new_case
  publish v0.1.0 binario
  ENVS+=(POSIXLY_CORRECT=1)
  fake chmod "case \"\$1\" in -*) ;; *) [ \"\$2\" != -- ] || exit 1 ;; esac
exec '$(type -P gnuchmod || type -P chmod)' \"\$@\""
  run_fetch
  served || return 1
  chmod 600 "$CACHE/devstack"
  run_fetch
  served || return 1
  printf 'mais\n' >> "$CACHE/devstack"
  run_fetch
  served || return 1
  printf 'mais\n' >> "$CACHE/devstack"
  rm -r "$ORIGIN"
  run_fetch
  refused 1 download && [[ -z "$(listing)" ]]
}

# Roda com o stderr <modo>: disco cheio, fechado ou pipe sem leitor.
run_stderr() { # <modo>
  STATUS=0
  : > "$WORK/err"
  local args=(--project "$PROJECT" --base-url "file://$ORIGIN")
  local command=(env -i PATH="$BIN:$PATH" "${ENVS[@]}" "$FETCH" "${args[@]}")
  case "$1" in
    cheio) "${command[@]}" > "$WORK/out" 2> /dev/full || STATUS=$? ;;
    fechado)
      # Fecha no último passo: o env do uutils, e o do shebang, reabririam o 2.
      env -i PATH="$BIN:$PATH" "${ENVS[@]}" "$BASH" -c 'exec "$@" 2>&-' sh \
        "$BASH" "$FETCH" "${args[@]}" > "$WORK/out" || STATUS=$?
      ;;
    pipe)
      rm -f "$WORK/fifo"
      mkfifo "$WORK/fifo"
      exec 7<> "$WORK/fifo"
      exec 8> "$WORK/fifo"
      exec 7<&-
      "${command[@]}" > "$WORK/out" 2>&8 || STATUS=$?
      exec 8>&-
      ;;
  esac
  load_output
}

# O stderr que não aceita escrita não muda o código nem o conserto do cache.
case_stderr() {
  local mode
  for mode in cheio fechado pipe; do
    new_case
    publish v0.1.0 binario
    mkdir -p "$CACHE"
    printf 'adulterado\n' > "$CACHE/devstack"
    run_stderr "$mode"
    served && [[ "$(listing)" == devstack ]] || return 1
    printf 'adulterado\n' > "$CACHE/devstack"
    mv "$ORIGIN" "$WORK/fora"
    run_stderr "$mode"
    [[ "$STATUS" -eq 1 && ! -s "$WORK/out" && -z "$(listing)" ]] || return 1
    printf 'schema = 2\n' > "$LOCK"
    run_stderr "$mode"
    [[ "$STATUS" -eq 2 && ! -s "$WORK/out" ]] || return 1
  done
}

# O stdout que não aceita o caminho não sai 0.
case_stdout_full() {
  new_case
  publish v0.1.0 binario
  STATUS=0
  env -i PATH="$PATH" "${ENVS[@]}" "$FETCH" --project "$PROJECT" \
    --base-url "file://$ORIGIN" > /dev/full 2> "$WORK/err" || STATUS=$?
  [[ "$STATUS" -eq 1 ]]
}

case_cannot_check; report "sha256sum que falha no cache: 1, sem apagar nem baixar" $?
case_cannot_check_cleanup; report "sha256sum que falha na limpeza: o arquivo volta" $?
case_after_download; report "sha256sum, chmod e mv que falham depois do download" $?
case_permissions; report "pastas e binário só do dono, com umask 022" $?
case_posixly_correct; report "POSIXLY_CORRECT" $?
case_stderr; report "stderr cheio, fechado ou sem leitor" $?
case_stdout_full; report "stdout que não aceita o caminho: 1" $?
finish
