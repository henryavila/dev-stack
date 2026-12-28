#!/usr/bin/env bash
# Testes do e2e/windows/run.sh --windows (ADR 0025, item 9): a trava, que só
# deixa os casos que mudam o Windows rodarem no runner hospedado, e as duas
# metades em volta do wsl --shutdown. O wsl.exe é falso, e o /mnt do teste é um
# tmpfs: o Windows desta máquina não é alcançável daqui.
#
# A suíte de verdade é compilada para provar a trava dela, sempre com
# -test.list, que não roda teste nenhum, também se a trava quebrar.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source-path=SCRIPTDIR source=e2e-wsl_testlib.sh
source "$SCRIPT_DIR/e2e-wsl_testlib.sh"

RUNNER=usuario-ferramentas
HOSTED=(GITHUB_ACTIONS=true RUNNER_ENVIRONMENT=github-hosted)
SUM=""

# Recusada: código 2, com o motivo, sem chamar o wsl.exe e sem criar pasta.
locked() { # <motivo> <máquina> <argumentos> <atribuições...>
  local why="$1"
  shift
  : > "$LOG"
  rm -f -- "$STATE/mktemp"
  run_windows "$@"
  if [[ "$STATUS" -ne 2 || "$ERR" != *"$why"* || -s "$LOG" || -e "$STATE/mktemp" ]]; then
    echo "  $*: código $STATUS, quero 2 e '$why'; veio '$ERR'; wsl.exe: $(<"$LOG")"
    return 1
  fi
}

case_trava_do_run() {
  local args bad=0
  new_case trava
  for args in "--windows" "--windows --depois"; do
    locked GITHUB_ACTIONS "$RUNNER" "$args" || bad=1
    locked GITHUB_ACTIONS "$RUNNER" "$args" RUNNER_ENVIRONMENT=github-hosted || bad=1
    locked GITHUB_ACTIONS "$RUNNER" "$args" GITHUB_ACTIONS=1 RUNNER_ENVIRONMENT=github-hosted || bad=1
    locked RUNNER_ENVIRONMENT "$RUNNER" "$args" GITHUB_ACTIONS=true || bad=1
    locked RUNNER_ENVIRONMENT "$RUNNER" "$args" GITHUB_ACTIONS=true RUNNER_ENVIRONMENT=self-hosted || bad=1
    locked runneradmin ferramentas "$args" "${HOSTED[@]}" || bad=1
    locked hostedtoolcache usuario "$args" "${HOSTED[@]}" || bad=1
  done
  return "$bad"
}

case_uso() {
  local args bad=0
  new_case uso
  for args in "--depois" "--windows --windows" "--windows --depois --x" "--Windows"; do
    locked "uso: bash e2e/windows/run.sh" "$RUNNER" "$args" "${HOSTED[@]}" || bad=1
  done
  return "$bad"
}

# A primeira metade deixa a distro de pé; a segunda a acha, roda e destrói.
case_duas_metades() {
  new_case metades
  run_windows "$RUNNER" "--windows" "${HOSTED[@]}"
  [[ "$STATUS" -eq 0 && "$OUT" == *"caso windows/c consumidores=app-a-site"* ]] || return 1
  log_has "-d $NAME -u dono --exec" || return 1
  log_has "DEVSTACK_E2E_HALF=antes" || return 1
  log_has "GITHUB_ACTIONS=true RUNNER_ENVIRONMENT=github-hosted" || return 1
  log_has "HOME=/home/dono" || return 1
  log_has "DEVSTACK_BINARY=/opt/e2e/devstack" || return 1
  ! log_has "--unregister" || return 1
  : > "$LOG"
  run_windows "$RUNNER" "--windows --depois" "${HOSTED[@]}"
  [[ "$STATUS" -eq 0 ]] || return 1
  log_has "DEVSTACK_E2E_HALF=depois" || return 1
  log_has "--unregister $NAME" || return 1
  ! log_has "--install" || return 1
  # Sem a primeira metade, a segunda não tem distro.
  : > "$LOG"
  run_windows "$RUNNER" "--windows --depois" "${HOSTED[@]}"
  [[ "$STATUS" -eq 2 && ! -s "$LOG" ]]
}

# O código final é o pior das duas. A falha de um caso na primeira não impede a
# segunda; o ambiente que não subiu destrói a distro na hora.
case_codigos() {
  local first second want
  for first in 0 1; do
    for second in 0 1 2; do
      want=$((first > second ? first : second))
      new_case "codigos-$first-$second"
      run_windows "$RUNNER" "--windows" "${HOSTED[@]}" FAKE_RC_ANTES="$first"
      [[ "$STATUS" -eq "$first" ]] || { echo "  antes=$first: código $STATUS"; return 1; }
      run_windows "$RUNNER" "--windows --depois" "${HOSTED[@]}" FAKE_RC_DEPOIS="$second"
      [[ "$STATUS" -eq "$want" ]] || { echo "  antes=$first depois=$second: código $STATUS"; return 1; }
      log_has "--unregister $NAME" || return 1
    done
  done
  new_case antes_dois
  run_windows "$RUNNER" "--windows" "${HOSTED[@]}" FAKE_RC_ANTES=2
  [[ "$STATUS" -eq 2 ]] || return 1
  log_has "--unregister $NAME" || return 1
  new_case preparo
  run_windows "$RUNNER" "--windows" "${HOSTED[@]}" FAKE_PREP_RC=1
  [[ "$STATUS" -eq 2 ]] || return 1
  log_has "--unregister $NAME" || return 1
  ! log_has "-u dono"
}

# Nada foi tocado na distro: nem a suíte, nem a destruição.
untouched() {
  [[ "$STATUS" -eq 2 ]] || return 1
  ! log_has "--unregister" || return 1
  ! log_has "DEVSTACK_E2E_ENV=windows"
}

# A segunda metade só mexe na distro com o nome guardado e o marcador igual.
case_distro_alheia() {
  local file="$REPO/.tools/e2e-windows.state"
  new_case alheia
  run_windows "$RUNNER" "--windows" "${HOSTED[@]}"
  [[ "$STATUS" -eq 0 && -s "$file" ]] || return 1
  : > "$LOG"
  printf 'outro-nome' > "$STATE/marker"
  run_windows "$RUNNER" "--windows --depois" "${HOSTED[@]}"
  untouched || return 1
  rm -f -- "$STATE/marker"
  run_windows "$RUNNER" "--windows --depois" "${HOSTED[@]}"
  untouched || return 1
  : > "$LOG"
  printf 'Ubuntu\n%064d\n0\n' 0 > "$file"
  run_windows "$RUNNER" "--windows --depois" "${HOSTED[@]}"
  [[ "$STATUS" -eq 2 && ! -s "$LOG" ]]
}

# Nenhuma metade derruba as distros: quem chama o shutdown é o workflow.
case_sem_proibidos() {
  local log text
  for log in "$WORK"/*.log; do
    text="$(<"$log")"
    if [[ "$text" == *"--shutdown"* || "$text" == *"--terminate"* || "$text" == *"--import"* ]]; then
      return 1
    fi
  done
}

build_suite() {
  (cd "$ROOT" && env CGO_ENABLED=0 GOTOOLCHAIN=local GOENV=off GOWORK=off GOFLAGS= \
    "$ROOT/.tools/bin/go" test -c -tags e2e -o "$WORK/suite.test" ./e2e/suite) || return 1
  printf 'x' > "$WORK/devstack"
  SUM="$(sha256sum "$WORK/devstack")" || return 1
  SUM="${SUM%% *}"
}

# O binário da suíte, chamado direto: -test.list não roda teste nenhum.
suite() { # <código> <motivo> <máquina> <atribuições...>
  local want="$1" why="$2" machine="$3" status=0 out
  shift 3
  out="$(env -i DEVSTACK_BINARY="$WORK/devstack" DEVSTACK_SHA256="$SUM" DEVSTACK_E2E_ENV=windows \
    DEVSTACK_E2E_CASE=a1_m1 "$@" PATH="$SYS_PATH" \
    unshare -rm "$WORK/box.sh" "$machine" "$WORK/suite.test" -test.list '^NADA$' 2>&1)" || status=$?
  if [[ "$status" -ne "$want" || "$out" != *"$why"* ]]; then
    echo "  suíte em $machine com $*: código $status, quero $want e '$why'; veio '$out'"
    return 1
  fi
}

case_trava_da_suite() {
  local bad=0 all="$RUNNER-marcador" half=DEVSTACK_E2E_HALF=antes
  build_suite || return 1
  suite 0 "" "$all" "${HOSTED[@]}" "$half" || bad=1
  suite 2 GITHUB_ACTIONS "$all" "$half" || bad=1
  suite 2 GITHUB_ACTIONS "$all" "$half" RUNNER_ENVIRONMENT=github-hosted || bad=1
  suite 2 RUNNER_ENVIRONMENT "$all" "$half" GITHUB_ACTIONS=true || bad=1
  suite 2 RUNNER_ENVIRONMENT "$all" "$half" GITHUB_ACTIONS=true RUNNER_ENVIRONMENT=self-hosted || bad=1
  suite 2 runneradmin ferramentas-marcador "${HOSTED[@]}" "$half" || bad=1
  suite 2 hostedtoolcache usuario-marcador "${HOSTED[@]}" "$half" || bad=1
  suite 2 /etc/devstack-e2e "$RUNNER" "${HOSTED[@]}" "$half" || bad=1
  suite 2 /etc/devstack-e2e "$RUNNER-alheio" "${HOSTED[@]}" "$half" || bad=1
  suite 2 DEVSTACK_E2E_HALF "$all" "${HOSTED[@]}" || bad=1
  suite 2 DEVSTACK_E2E_HALF "$all" "${HOSTED[@]}" DEVSTACK_E2E_HALF=outra || bad=1
  return "$bad"
}

setup_e2e
trap cleanup EXIT

case_trava_do_run
report "trava do run.sh: sem cada prova sai 2, sem wsl.exe e sem criar nada" $?
case_uso
report "argumento fora do uso: sai 2 sem chamar wsl.exe" $?
case_duas_metades
report "duas metades: a primeira guarda a distro, a segunda a usa e destrói" $?
case_codigos
report "o código final é o pior das duas metades" $?
case_distro_alheia
report "a segunda metade recusa distro com outro nome ou outro marcador" $?
case_sem_proibidos
report "o run.sh nunca chama --shutdown, --terminate nem --import" $?
case_trava_da_suite
report "trava da suíte chamada direto: sem cada prova sai 2" $?

finish
