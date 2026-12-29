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
  local file="$REPO/.tools/e2e-windows.state" text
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
  for text in Ubuntu "x$NAME" "${NAME}0"; do
    printf '%s\n%064d\n0\n' "$text" 0 > "$file"
    run_windows "$RUNNER" "--windows --depois" "${HOSTED[@]}"
    [[ "$STATUS" -eq 2 && ! -s "$LOG" ]] || { echo "  aceitou a distro $text"; return 1; }
  done
}

# O que o run.sh entrega à preparação: o modo, o próprio prepare.sh e a pasta
# com tudo o que ela copia, legível por outra conta. A origem só o dono lê, como
# num checkout com umask 077.
case_preparo() {
  local scripts="$REPO/internal/platform/wsl/scripts" fixture="$REPO/e2e/suite/testdata/fixture" closed
  new_case preparo_entregue
  chmod -R go-rwx "$scripts" "$fixture"
  run_windows "$RUNNER" "--windows" "${HOSTED[@]}"
  chmod -R go+rX "$scripts" "$fixture"
  [[ "$STATUS" -eq 0 ]] || return 1
  log_has "-u root -- bash -s -- $NAME antes /" || return 1
  cmp "$STATE/prepare" "$REPO/e2e/windows/prepare.sh" || return 1
  [[ -x "$STATE/share/devstack" && -x "$STATE/share/suite.test" ]] || return 1
  cmp "$STATE/share/bootstrap.sh" "$ROOT/bootstrap.sh" || return 1
  diff -r "$STATE/share/scripts" "$scripts" || return 1
  diff -r "$STATE/share/fixture" "$fixture" || return 1
  closed="$(find "$STATE/share" \( -not -perm -o=r -o -type d -not -perm -o=x \) -print)" || return 1
  [[ -z "$closed" ]] || { echo "  outra conta não lê: $closed"; return 1; }
}

# Cada metade tem o prazo dela, e não os 900 s das outras chamadas.
case_prazos() {
  local text
  new_case prazos
  run_windows "$RUNNER" "--windows" "${HOSTED[@]}"
  run_windows "$RUNNER" "--windows --depois" "${HOSTED[@]}"
  text="$(<"$STATE/timeout")"
  [[ "$text" =~ timeout\ --kill-after=10\ 1380\ [^$'\n']*DEVSTACK_E2E_HALF=antes ]] || return 1
  [[ "$text" =~ timeout\ --kill-after=10\ 420\ [^$'\n']*DEVSTACK_E2E_HALF=depois ]]
}

# O job cortado mata o run.sh sem aviso: o que a suíte já escreveu está no log.
case_saida_cortada() {
  local ready="$WORK/cortada.ready" out="$WORK/cortada.out" err="$WORK/cortada.err" pid suite_pid="" i
  new_case cortada
  env PATH="$FAKEBIN:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STATE="$STATE" TMPDIR="$WORK" \
    FAKE_SUITE_BLOCK="$ready" "${HOSTED[@]}" unshare -rm "$WORK/box.sh" "$RUNNER" \
    bash "$REPO/e2e/windows/run.sh" --windows > "$out" 2> "$err" &
  pid=$!
  for ((i = 0; i < 100; i++)); do
    [[ ! -s "$ready" ]] || break
    sleep 0.05
  done
  sleep 1
  kill -KILL "$pid"
  wait "$pid" 2> /dev/null
  [[ ! -s "$ready" ]] || suite_pid="$(<"$ready")"
  [[ -z "$suite_pid" ]] || kill -KILL "$suite_pid"
  [[ $'\n'"$(<"$out")"$'\n' == *$'\ncaso windows/c consumidores=app-a-site\n'* ]] || return 1
  [[ "$(<"$err")" == *"erro antes do corte"* ]]
}

# O start.ps1 não roda aqui: a trava dele é conferida como texto. As linhas de
# código do começo são exatamente estas, e nada vem antes nem no meio.
read -r -d '' START_LOCK <<'EOF'
Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
if ($env:GITHUB_ACTIONS -cne 'true' -or $env:RUNNER_ENVIRONMENT -cne 'github-hosted' -or
[Environment]::UserName -cne 'runneradmin' -or -not [IO.Directory]::Exists('C:\hostedtoolcache\windows')) {
[Console]::Error.WriteLine('e2e/windows: este script muda o Windows e so roda no runner hospedado do GitHub; nada foi feito')
exit 2
}
EOF

# 0 se o script começa pela trava. O comentário em bloco é recusado: esconderia
# a trava do PowerShell, e não daqui.
start_locked() { # <start.ps1>
  local line code=""
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" != *"<#"* && "$line" != *"#>"* ]] || return 1
    line="${line#"${line%%[![:space:]]*}"}"
    [[ -n "$line" && "$line" != "#"* ]] || continue
    code+="$line"$'\n'
  done < "$1"
  [[ "$code" == "$START_LOCK"$'\n'* ]]
}

# Recusado depois da mutação, que tem de mudar o arquivo.
start_refused() { # <programa do sed>
  local real="$ROOT/e2e/windows/start.ps1" copy="$WORK/start.ps1"
  sed "$1" "$real" > "$copy" || return 1
  ! cmp -s "$real" "$copy" || { echo "  a mutação não mudou nada: $1"; return 1; }
  ! start_locked "$copy" || { echo "  passou: $1"; return 1; }
}

case_trava_do_start() {
  local write='Set-ItemProperty -Path HKLM:\\X -Name Y -Value Z'
  start_locked "$ROOT/e2e/windows/start.ps1" || { echo "  o start.ps1 não começa pela trava"; return 1; }
  start_refused "s/^if (\$env:GITHUB_ACTIONS -cne 'true' -or /if (/" &&
    start_refused "s/ -or \$env:RUNNER_ENVIRONMENT -cne 'github-hosted'//" &&
    start_refused "s/\[Environment\]::UserName -cne 'runneradmin' -or //" &&
    start_refused "s/ -or -not \[IO\.Directory\]::Exists('C:[^)]*')//" &&
    start_refused "s/'true' -or/'true' -and/" &&
    start_refused "s/'github-hosted' -or/'github-hosted' -and/" &&
    start_refused "s/'runneradmin' -or/'runneradmin' -and/" &&
    start_refused "s/-cne 'github-hosted'/-cne 'self-hosted'/" &&
    start_refused "s/^    exit 2$/    exit 0/" &&
    start_refused "s/^if (\$env:GITHUB_ACTIONS/$write\n&/" &&
    start_refused "s/^Set-StrictMode/$write\n&/" &&
    start_refused "s/^if (\$env:GITHUB_ACTIONS/<#\n&/"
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
  suite 2 /etc/devstack-e2e "$all-prefixo" "${HOSTED[@]}" "$half" || bad=1
  suite 2 /etc/devstack-e2e "$all-sufixo" "${HOSTED[@]}" "$half" || bad=1
  suite 2 DEVSTACK_E2E_HALF "$all" "${HOSTED[@]}" || bad=1
  suite 2 DEVSTACK_E2E_HALF "$all" "${HOSTED[@]}" DEVSTACK_E2E_HALF=outra || bad=1
  return "$bad"
}

# Os testes da própria suíte que não tocam em máquina nenhuma, no mesmo
# namespace: o que conta como negado, de quem é a culpa do registro preso, e a
# saída de um caso, que aparece enquanto ele roda.
case_regras_da_suite() {
  local status=0 out name
  local -a names=(TestDeniedTry TestHiveBlame TestCaseStreams TestCaseLines)
  out="$(env -i DEVSTACK_BINARY="$WORK/devstack" DEVSTACK_SHA256="$SUM" DEVSTACK_E2E_ENV=windows \
    DEVSTACK_E2E_HALF=antes "${HOSTED[@]}" PATH="$SYS_PATH" TMPDIR="$WORK" \
    unshare -rm "$WORK/box.sh" "$RUNNER-marcador" "$WORK/suite.test" -test.v \
    -test.run '^(TestDeniedTry|TestHiveBlame|TestCaseStreams|TestCaseLines)$' 2>&1)" || status=$?
  [[ "$status" -eq 0 ]] || { echo "$out"; return 1; }
  for name in "${names[@]}"; do
    [[ $'\n'"$out" == *$'\n'"--- PASS: $name "* ]] || { echo "  não rodou: $name"; return 1; }
  done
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
case_preparo
report "a preparação recebe o modo, o script e a pasta com tudo, legível" $?
case_prazos
report "cada metade roda com o prazo dela" $?
case_saida_cortada
report "run.sh cortado no meio: a saída da suíte já está no log" $?
case_trava_do_start
report "start.ps1: começa pela trava, e cada mutação dela é recusada" $?
case_sem_proibidos
report "o run.sh nunca chama --shutdown, --terminate nem --import" $?
case_trava_da_suite
report "trava da suíte chamada direto: sem cada prova sai 2" $?
case_regras_da_suite
report "regras da suíte: acesso negado, registro preso e saída em curso" $?

finish
