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
  log_has "-u devstack --exec" || return 1
  log_has "DEVSTACK_E2E_ENV=wsl" || return 1
  log_has "DEVSTACK_E2E_DISK_FULL=/mnt/e2e-disk-full" || return 1
  log_has "WSL_INTEROP=/run/WSL/1_interop"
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

case_criacao_falha() {
  new_case criacao_falha
  run_run FAKE_INSTALL_RC=1
  [[ "$STATUS" -eq 2 ]] || return 1
  log_has "--install Ubuntu-26.04 --name $NAME --no-launch" || return 1
  ! log_has "--unregister" || return 1
  ! log_has "-u root -- bash -s" || return 1
}

case_preparacao_falha() {
  new_case preparacao_falha
  run_run FAKE_PREP_RC=1
  [[ "$STATUS" -eq 2 ]] || return 1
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
case_interrupcao
report "interrupção TERM: destrói a distro e sai 2" $?
case_criacao_falha
report "criação falha: sai 2 sem desregistrar" $?
case_preparacao_falha
report "preparação falha (apt-get 1): sai 2 e destrói" $?
case_marcador_outro
report "marcador com outro nome: não destrói e sai 2" $?
case_sem_wsl
report "sem wsl.exe: sai 2 sem criar nada" $?
case_sem_proibidos
report "registro do falso sem comando proibido" $?

finish
