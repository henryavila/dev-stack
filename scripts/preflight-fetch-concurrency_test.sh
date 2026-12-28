#!/usr/bin/env bash
# Testes do preflight/fetch.sh (ADR 0030, item 4; A9) com processo morto no meio
# do download, sinal, sobra de temporário e execuções ao mesmo tempo. A origem é
# um FIFO: o curl real fica parado nele até o teste escrever.
set -uo pipefail
# shellcheck source=/dev/null # caminho montado em tempo de execução
source "$(dirname -- "${BASH_SOURCE[0]}")/preflight-fetch_testlib.sh"

PID="" ASSET=""

# Troca o arquivo da origem por um FIFO, começa a baixar em segundo plano e
# escreve um pedaço (maior que o buffer do curl, menor que o do FIFO): volta com o fetch.sh no meio do download, com o FIFO
# aberto no descritor 9. HUP, INT, QUIT e TERM voltam ao padrão: o & sem job
# control ignora o INT e o QUIT, o nohup ignora o HUP, e o bash não põe trap em
# sinal que já nasce ignorado.
start_stuck() {
  ASSET="$ORIGIN/$VERSION/devstack-$PLATFORM"
  mv "$ASSET" "$WORK/inteiro"
  mkfifo "$ASSET"
  env --default-signal=HUP,INT,QUIT,TERM -i PATH="$BIN:$PATH" "${ENVS[@]}" "$FETCH" \
    --project "$PROJECT" --base-url "file://$ORIGIN" > "$WORK/out" 2> "$WORK/err" &
  PID=$!
  exec 9<> "$ASSET"
  printf '%020000d' 0 >&9
  wait_for partial
}

# Há um temporário com o pedaço?
partial() {
  local f
  for f in "$CACHE"/.devstack.tmp.*; do
    [[ -s "$f" ]] && return 0
  done
  return 1
}

# Fecha o FIFO: o curl que ficou órfão lê o fim e sai sozinho.
release_origin() {
  exec 9>&-
  mv -f "$WORK/inteiro" "$ASSET"
}

collect() {
  STATUS=0
  wait "$PID" 2> /dev/null || STATUS=$?
  load_output
}

case_sigkill() {
  local left
  new_case
  publish v0.1.0 binario
  start_stuck || return 1
  kill -KILL "$PID"
  collect
  release_origin
  [[ "$STATUS" -eq 137 && ! -s "$WORK/out" && ! -e "$CACHE/devstack" ]] || return 1
  partial || return 1
  run_fetch
  served || return 1
  # A sobra recente pode ser de outra execução: fica. A velha sai no uso
  # seguinte, mesmo com o cache válido e sem a origem.
  left=("$CACHE"/.devstack.tmp.*)
  [[ -e "${left[0]}" ]] || return 1
  touch -d '2 hours ago' "${left[@]}"
  rm -r "$ORIGIN"
  run_fetch
  served && [[ "$(listing)" == devstack ]]
}

# Relógio que voltou: a sobra com data no futuro também sai. Link com nome de
# temporário sai sem tocar no alvo; pasta fica e não derruba.
case_odd_leftovers() {
  new_case
  publish v0.1.0 binario
  run_fetch
  : > "$CACHE/.devstack.tmp.futuro"
  touch -d '+2 days' "$CACHE/.devstack.tmp.futuro"
  : > "$WORK/alvo"
  ln -s "$WORK/alvo" "$CACHE/.devstack.tmp.link"
  touch -h -d '2 hours ago' "$CACHE/.devstack.tmp.link"
  mkdir "$CACHE/.devstack.tmp.pasta"
  touch -d '2 hours ago' "$CACHE/.devstack.tmp.pasta"
  run_fetch
  served && [[ -e "$WORK/alvo" && "$(listing)" == "devstack .devstack.tmp.pasta" ]]
}

ended() {
  ! kill -0 "$PID" 2> /dev/null
}

# Sinal no meio: sai na hora, com o código do sinal, sem temporário, sem o curl
# e sem o cache adulterado que já estava lá. O próprio teste ignora HUP, INT e
# QUIT, o pior que quem roda o gate pode entregar (nohup, &).
case_signals() {
  local pair child
  trap '' HUP INT QUIT
  for pair in TERM:143 INT:130 HUP:129 QUIT:131; do
    new_case
    publish v0.1.0 binario
    mkdir -p "$CACHE"
    printf 'adulterado\n' > "$CACHE/devstack"
    start_stuck || return 1
    child="$(ps -o pid= --ppid "$PID")"
    child="${child//[[:space:]]/}"
    [[ -n "$child" ]] || return 1
    kill -"${pair%%:*}" "$PID"
    if ! wait_for ended; then
      echo "  o fetch.sh não saiu em 10 s depois do ${pair%%:*}"
      kill -KILL "$PID"
      collect
      release_origin
      return 1
    fi
    collect
    [[ "$STATUS" -eq "${pair#*:}" && ! -s "$WORK/out" && -z "$(listing)" ]] || return 1
    ! kill -0 "$child" 2> /dev/null || return 1
    release_origin
  done
  trap - HUP INT QUIT
}

# O órfão do SIGKILL não segura o stdout: quem lê "$(fetch.sh)" não trava.
case_stdout_released() {
  new_case
  publish v0.1.0 binario
  mkfifo "$WORK/saida"
  ASSET="$ORIGIN/$VERSION/devstack-$PLATFORM"
  mv "$ASSET" "$WORK/inteiro"
  mkfifo "$ASSET"
  env -i PATH="$PATH" "${ENVS[@]}" "$FETCH" --project "$PROJECT" \
    --base-url "file://$ORIGIN" > "$WORK/saida" 2> /dev/null &
  PID=$!
  exec 8< "$WORK/saida" 9<> "$ASSET"
  printf '%020000d' 0 >&9
  wait_for partial || return 1
  kill -KILL "$PID"
  wait "$PID" 2> /dev/null
  # 1 é fim de arquivo; acima de 128, o tempo esgotou com o stdout aberto.
  STATUS=0
  IFS= read -r -t 5 OUT <&8 || STATUS=$?
  exec 8<&-
  release_origin
  [[ "$STATUS" -eq 1 && -z "$OUT" ]]
}

# Várias ao mesmo tempo, com o cache vazio e com ele adulterado: todas entregam
# o caminho, e o binário certo está lá quando cada uma termina.
case_parallel() {
  local round i pids bad=0
  new_case
  publish v0.1.0 binario
  for round in vazio adulterado vazio adulterado; do
    rm -f "$CACHE/devstack"
    [[ "$round" == vazio ]] || printf 'adulterado\n' > "$CACHE/devstack"
    pids=()
    for i in 1 2 3 4 5 6; do
      one_of_many "$i" &
      pids+=("$!")
    done
    for i in "${pids[@]}"; do
      wait "$i" || bad=1
    done
    [[ "$(listing)" == devstack ]] || bad=1
  done
  [[ "$bad" -eq 0 ]]
}

one_of_many() { # <número>
  local path
  path="$(env -i PATH="$PATH" "${ENVS[@]}" "$FETCH" --project "$PROJECT" \
    --base-url "file://$ORIGIN" 2> "$WORK/err$1")" || return 1
  [[ "$path" == "$CACHE/devstack" && "$(<"$path")" == binario ]]
}

# Outra execução conserta o cache enquanto esta falha no download: o binário bom
# da outra não é apagado.
case_keeps_repaired() {
  new_case
  publish v0.1.0 binario
  mkdir -p "$CACHE"
  printf 'adulterado\n' > "$CACHE/devstack"
  printf '#!/bin/sh\ncp "%s" "%s"\nexit 7\n' "$ORIGIN/v0.1.0/devstack-$PLATFORM" "$CACHE/devstack" > "$BIN/curl"
  chmod 755 "$BIN/curl"
  run_fetch
  refused 1 download && [[ "$(listing)" == devstack && "$(<"$CACHE/devstack")" == binario ]]
}

# Outra execução põe o binário certo logo depois de esta conferir o adulterado,
# na limpeza: o que se apaga é o que foi conferido, não o que está no nome.
case_repaired_after_check() {
  new_case
  publish v0.1.0 binario
  mkdir -p "$CACHE"
  printf 'adulterado\n' > "$CACHE/devstack"
  fake_sha256sum "[ \"\$n\" -ne 2 ] || cp '$ORIGIN/v0.1.0/devstack-$PLATFORM' '$CACHE/devstack'"
  printf '#!/bin/sh\nexit 7\n' > "$BIN/curl"
  chmod 755 "$BIN/curl"
  run_fetch
  refused 1 download && [[ "$(listing)" == devstack && "$(<"$CACHE/devstack")" == binario ]]
}

# Outra execução tira o binário do lugar enquanto esta o confere: vale como
# cache vazio.
case_vanished() {
  new_case
  publish v0.1.0 binario
  run_fetch
  fake_sha256sum "[ \"\$n\" -ne 1 ] || { rm '$CACHE/devstack'; exit 1; }"
  run_fetch
  served
}

case_sigkill; report "SIGKILL no meio: a próxima baixa, e a sobra velha some" $?
case_odd_leftovers; report "sobra com data no futuro, link e pasta" $?
case_signals; report "TERM, INT, HUP e QUIT limpam tudo e param o curl" $?
case_stdout_released; report "o curl órfão não segura o stdout" $?
case_parallel; report "seis ao mesmo tempo, com cache vazio e adulterado" $?
case_keeps_repaired; report "não apaga o binário que outra execução consertou" $?
case_repaired_after_check; report "nem o que ela consertou depois da conferência" $?
case_vanished; report "binário que some na conferência vale como cache vazio" $?
finish
