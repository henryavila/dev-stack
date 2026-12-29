#!/usr/bin/env bash
# Testes de comportamento de e2e/windows/run.sh com o wsl.exe falso no PATH
# (e2e-wsl_testlib.sh). Nenhuma distro real é criada.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source-path=SCRIPTDIR source=e2e-wsl_testlib.sh
source "$SCRIPT_DIR/e2e-wsl_testlib.sh"

case_existente() {
  new_case existente
  run_run FAKE_WSL_LIST="$NAME"
  [[ "$STATUS" -eq 2 ]] || return 1
  log_has "--list --quiet" || return 1
  ! log_has "--install" || return 1
  ! log_has "--unregister" || return 1
}

case_suite_falha() {
  new_case suite_falha
  run_run FAKE_SUITE_RC=1
  [[ "$STATUS" -eq 1 ]] || return 1
  log_has "--unregister $NAME" || return 1
  log_has "bash -s -- $NAME wsl " || return 1
  log_has "-u devstack --exec" || return 1
  log_has "DEVSTACK_E2E_ENV=wsl" || return 1
  log_has "DEVSTACK_E2E_DISK_FULL=/mnt/e2e-disk-full" || return 1
  log_has "WSL_INTEROP=/run/WSL/1_interop"
}

# O job consumidor lê o stdout do run.sh (ADR 0027): a linha do caso chega
# inteira, sem CR, e o que a suíte manda ao stderr não se mistura a ela.
case_saida_da_suite() {
  local line='caso wsl/c consumidores=app-a-redis' forged='caso wsl/x consumidores=app-a-redis'
  new_case saida_da_suite
  run_run FAKE_SUITE_OUT="$line"$'\r\n' FAKE_SUITE_ERR="$forged"$'\r\n'
  [[ "$STATUS" -eq 0 ]] || return 1
  [[ $'\n'"$OUT"$'\n' == *$'\n'"$line"$'\n'* && "$OUT" != *"$forged"* ]] || return 1
  [[ "$ERR" == *"$forged"* ]]
}

case_interrupcao() {
  local ready="$WORK/interrupcao.ready" pid status=0 i
  new_case interrupcao
  env PATH="$FAKEBIN:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STATE="$STATE" \
    FAKE_SUITE_BLOCK="$ready" bash "$REPO/e2e/windows/run.sh" \
    > "$WORK/int.out" 2> "$WORK/int.err" &
  pid=$!
  for ((i = 0; i < 100; i++)); do
    [[ -e "$ready" ]] && break
    sleep 0.05
  done
  if [[ ! -e "$ready" ]]; then
    kill -KILL "$pid" 2> /dev/null || true
    wait "$pid" 2> /dev/null || true
    return 1
  fi
  kill -TERM "$pid"
  wait "$pid" || status=$?
  [[ "$status" -eq 2 ]] || return 1
  log_has "--unregister $NAME"
}

# O motivo no stderr do run.sh, sem NUL nem CR, e o stdout, que o job
# consumidor lê, sem ele.
reason_shown() { # <linha...>
  local line
  for line in "$@"; do
    [[ $'\n'"$ERR"$'\n' == *$'\n'"$line"$'\n'* && "$OUT" != *"$line"* ]] || return 1
  done
}

# O wsl.exe escreve o erro no stdout; o stderr continua valendo.
case_criacao_falha() {
  local from out err
  for from in out err ambos; do
    new_case "criacao_falha_$from"
    out="" err=""
    [[ "$from" == err ]] || out="motivo do stdout"
    [[ "$from" == out ]] || err="motivo do stderr"
    run_run FAKE_INSTALL_RC=255 FAKE_INSTALL_OUT="$out" FAKE_INSTALL_ERR="$err"
    [[ "$STATUS" -eq 2 ]] || return 1
    reason_shown ${out:+"$out"} ${err:+"$err"} \
      "e2e/windows: wsl.exe --install falhou (código 255)" || return 1
    log_has "--install Ubuntu-26.04 --name $NAME --no-launch" || return 1
    ! log_has "--unregister" || return 1
    ! log_has "-u root -- bash -s" || return 1
    [[ ! -e "$STATE/name" ]] || return 1
  done
}

case_fim_da_saida() {
  new_case fim_da_saida
  run_run FAKE_INSTALL_RC=1 FAKE_INSTALL_OUT="$(seq -f 'o%g.' 31)" FAKE_INSTALL_ERR="$(seq -f 'e%g.' 31)"
  reason_shown o2. o31. e2. e31. || return 1
  [[ "$ERR" != *o1.* && "$ERR" != *e1.* ]]
}

case_destruicao_falha() {
  new_case destruicao_falha
  run_run FAKE_UNREGISTER_RC=7 FAKE_UNREGISTER_OUT="motivo do unregister"
  [[ "$STATUS" -eq 2 ]] || return 1
  reason_shown "motivo do unregister" "e2e/windows: falha ao destruir $NAME (código 7)"
}

case_preparacao_falha() {
  new_case preparacao_falha
  run_run FAKE_PREP_RC=100 FAKE_PREP_OUT="motivo do preparo"
  [[ "$STATUS" -eq 2 ]] || return 1
  reason_shown "motivo do preparo" "e2e/windows: a preparação da distro falhou (código 100)" || return 1
  log_has "-d $NAME -u root -- bash -s" || return 1
  log_has "--unregister $NAME" || return 1
  ! log_has "-u devstack" || return 1
}

case_marcador_outro() {
  new_case marcador_outro
  run_run FAKE_MARKER=outro-nome
  [[ "$STATUS" -eq 2 ]] || return 1
  [[ "$ERR" == *"marcador /etc/devstack-e2e"* ]] || return 1
  log_has "cat /etc/devstack-e2e" || return 1
  ! log_has "--unregister" || return 1
  log_has "-u devstack --exec"
}

case_argumento_extra() {
  new_case argumento_extra
  run_args --help
  [[ "$STATUS" -eq 2 ]] || return 1
  [[ "$ERR" == *"uso: bash e2e/windows/run.sh"* ]] || return 1
  [[ ! -s "$LOG" ]]
}

case_install_interrompido() {
  local ready="$WORK/install.ready" pid status=0 i
  new_case install_interrompido
  env PATH="$FAKEBIN:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STATE="$STATE" \
    FAKE_INSTALL_BLOCK="$ready" bash "$REPO/e2e/windows/run.sh" \
    > "$WORK/inst.out" 2> "$WORK/inst.err" &
  pid=$!
  for ((i = 0; i < 100; i++)); do
    [[ -e "$ready" ]] && break
    sleep 0.05
  done
  if [[ ! -e "$ready" ]]; then
    kill -KILL "$pid" 2> /dev/null || true
    wait "$pid" 2> /dev/null || true
    return 1
  fi
  kill -TERM "$pid"
  wait "$pid" || status=$?
  [[ "$status" -eq 2 ]] || return 1
  log_has "--install Ubuntu-26.04 --name $NAME --no-launch" || return 1
  log_has "--unregister $NAME"
}

case_criacao_registrada_falha() {
  new_case criacao_registrada_falha
  run_run FAKE_INSTALL_RC=1 FAKE_INSTALL_REGISTER=1
  [[ "$STATUS" -eq 2 ]] || return 1
  log_has "--install Ubuntu-26.04 --name $NAME --no-launch" || return 1
  ! log_has "-u root -- bash -s" || return 1
  log_has "--unregister $NAME" || return 1
  [[ ! -e "$STATE/name" ]]
}

case_lista_falha_limpeza() {
  local p log="$WORK/lista_falha.mktemp"
  new_case lista_falha_limpeza
  run_run FAKE_LIST_FAIL_AFTER_INSTALL=1 FAKE_MKTEMP_LOG="$log"
  [[ "$STATUS" -eq 2 ]] || return 1
  [[ "$ERR" == *"$NAME"* ]] || return 1
  ! log_has "--unregister" || return 1
  [[ -s "$log" ]] || return 1
  while IFS= read -r p; do
    [[ ! -e "$p" ]] || return 1
  done < "$log"
}

case_sem_wsl() {
  local empty="$WORK/vazio" status=0
  mkdir -p "$empty"
  STATUS=0
  OUT="$(unshare -rm "$WORK/no-mnt-c.sh" "$empty" "$SYS_PATH" \
    "$REPO/e2e/windows/run.sh" 2>&1)" || STATUS=$?
  ERR="$OUT"
  [[ "$STATUS" -eq 2 ]] || return 1
  [[ "$OUT" == *"wsl.exe ausente"* ]]
}

case_sem_proibidos() {
  local log text
  for log in "$WORK"/*.log; do
    [[ -f "$log" ]] || continue
    text="$(<"$log")"
    if [[ "$text" == *"--shutdown"* || "$text" == *"--set-default"* ||
      "$text" == *"--terminate"* || "$text" == *"/mnt/c"* ]]; then
      return 1
    fi
  done
  return 0
}

setup_e2e
trap cleanup EXIT

case_existente
report "existente: sai 2 sem instalar nem desregistrar" $?
case_suite_falha
report "suíte falha: sai 1 e destrói a distro" $?
case_saida_da_suite
report "saída da suíte: stdout inteiro no stdout, stderr só no stderr" $?
case_interrupcao
report "interrupção TERM: destrói a distro e sai 2" $?
case_criacao_falha
report "criação falha: sai 2, diz o código e o motivo do stdout e do stderr, e nada fica registrado" $?
case_fim_da_saida
report "criação falha: mostra as últimas 30 linhas de cada saída" $?
case_destruicao_falha
report "destruição falha: sai 2 com o código e o motivo" $?
case_preparacao_falha
report "preparação falha (apt-get 100): sai 2 com o código e o motivo, e destrói" $?
case_marcador_outro
report "marcador com outro nome: não destrói e sai 2" $?
case_argumento_extra
report "argumento extra: sai 2 com uso e sem chamar wsl.exe" $?
case_install_interrompido
report "TERM durante --install: sai 2 e desregistra a distro" $?
case_criacao_registrada_falha
report "criação falha com distro registrada: sai 2 e desregistra" $?
case_lista_falha_limpeza
report "lista falha na limpeza: sai 2, avisa o nome, não desregistra e apaga temporários" $?
case_sem_wsl
report "sem wsl.exe: sai 2 sem criar nada" $?
case_sem_proibidos
report "registro do falso sem comando proibido" $?

finish
