#!/usr/bin/env bash
# Testes de comportamento de e2e/linux/run.sh com o podman falso no PATH:
# as três rodadas, o código final, o ambiente de cada usuário e a cópia da
# fixture. Nenhum container real é criado.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd -P)"
WORK="$(mktemp -d)" || exit 2
trap 'rm -rf -- "$WORK"' EXIT
REPO="$WORK/repo"
FAKEBIN="$WORK/bin"
LOG="$WORK/podman.log"
STATUS=0
FAILED=0
SUITE='/opt/e2e/suite.test -test.v'

# O podman de mentira: guarda cada chamada e o modo do que foi copiado.
make_fake_podman() {
  cat > "$FAKEBIN/podman" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$FAKE_LOG"
sub=$1
shift
case "$sub" in
  inspect) echo true ;;
  cp)
    [[ -e "$1" ]] || exit 1
    # Como o podman, o cp leva o modo da origem.
    [[ "$2" != *:/opt/e2e/* ]] || cp -p -- "$1" "$FAKE_LOG.fs/${2##*/}"
    [[ -z "${FAKE_FIXTURE_FAIL:-}" || "$2" != *:/home/dono/fixture ]] || exit 1 ;;
  run)
    count=0
    [[ ! -f "$FAKE_LOG.runs" ]] || count=$(< "$FAKE_LOG.runs")
    echo $((count + 1)) > "$FAKE_LOG.runs"
    [[ $((count + 1)) != "${FAKE_RUN_FAIL:-}" ]] || exit 1
    rm -rf -- "$FAKE_LOG.fs" "$FAKE_LOG.ran"
    mkdir -p "$FAKE_LOG.fs" ;;
  exec)
    user=root round=""
    while [[ "$1" == -* ]]; do
      [[ "$1" != -u ]] || user=$2
      [[ "$2" != DEVSTACK_E2E_ROUND=* ]] || round=${2#*=}
      case "$1" in -u | -w | --env) shift 2 ;; *) shift ;; esac
    done
    shift
    case "$*" in
      "id -u devstack") echo 1000 ;;
      "id -u dono") echo 1001 ;;
      "loginctl enable-linger "*) [[ "${*: -1}" != "${FAKE_LINGER_FAIL:-}" ]] || exit 1 ;;
      "systemctl is-active "*) echo active ;;
      *is-system-running) echo running ;;
      "chmod 0755 "*)
        shift 2
        for f in "$@"; do chmod 0755 "$FAKE_LOG.fs/${f##*/}" || exit 1; done ;;
      "curl "*)
        [[ "$(< "$FAKE_LOG.runs")" != "${FAKE_NET_DOWN:-}" ]] || exit 6
        [[ -z "${FAKE_NET_DROP:-}" || ! -e "$FAKE_LOG.ran" ]] || exit 6 ;;
      "/opt/e2e/suite.test -test.v")
        # A suíte roda com outra conta: os três têm de estar abertos a ela.
        for f in devstack suite.test bootstrap.sh; do
          [[ "$(stat -c %a "$FAKE_LOG.fs/$f")" == 755 ]] || exit 126
        done
        [[ "$user" != dono ]] || : > "$FAKE_LOG.ran"
        case "$user/$round" in
          dono/casos) exit "${FAKE_RC_DONO:-0}" ;;
          dono/bootstrap) exit "${FAKE_RC_BOOTSTRAP:-0}" ;;
          devstack/) ;;
          *) exit 2 ;;
        esac
        exit "${FAKE_RC_DEVSTACK:-0}" ;;
    esac ;;
esac
exit 0
EOF
}

setup() {
  mkdir -p "$REPO/e2e/linux" "$REPO/e2e/suite/testdata" "$REPO/.tools/bin" "$FAKEBIN"
  cp "$ROOT/bootstrap.sh" "$REPO/bootstrap.sh"
  cp "$ROOT/e2e/lib.sh" "$REPO/e2e/lib.sh"
  cp "$ROOT/e2e/linux/run.sh" "$ROOT/e2e/linux/Containerfile" "$REPO/e2e/linux/"
  cp -R "$ROOT/e2e/suite/testdata/fixture" "$REPO/e2e/suite/testdata/fixture"
  cat > "$REPO/.tools/bin/go" <<'EOF'
#!/bin/sh
while [ "$#" -gt 0 ]; do
  if [ "$1" = "-o" ]; then
    printf 'fake-bin\n' > "$2"
    exit 0
  fi
  shift
done
exit 1
EOF
  make_fake_podman
  chmod +x "$REPO/.tools/bin/go" "$FAKEBIN/podman"
}

run_run() { # <atribuições de ambiente do env...>
  : > "$LOG"
  rm -f -- "$LOG.runs"
  STATUS=0
  env PATH="$FAKEBIN:/usr/bin:/bin" FAKE_LOG="$LOG" "$@" \
    bash "$REPO/e2e/linux/run.sh" > "$WORK/out" 2> "$WORK/err" || STATUS=$?
}

log_has() {
  local text
  text="$(<"$LOG")"
  [[ "$text" == *"$1"* ]]
}

# Os usuários das rodadas da suíte, na ordem.
rounds() {
  local line users=""
  while IFS= read -r line; do
    [[ "$line" == *"$SUITE" ]] || continue
    line=${line#exec -u }
    users+="${line%% *} "
  done < "$LOG"
  printf '%s' "${users% }"
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

case_codigos() {
  local first second third want bad=0
  for first in 0 1 2; do
    for second in 0 1 2; do
      for third in 0 1 2; do
        want=$((first > second ? first : second))
        want=$((third > want ? third : want))
        run_run FAKE_RC_DEVSTACK="$first" FAKE_RC_DONO="$second" FAKE_RC_BOOTSTRAP="$third"
        if [[ "$STATUS" -ne "$want" || "$(rounds)" != "devstack dono dono" ]]; then
          echo "  devstack=$first dono=$second bootstrap=$third: código $STATUS, rodadas '$(rounds)'"
          bad=1
        fi
      done
    done
  done
  return "$bad"
}

# Confere a linha da suíte de um usuário: <usuário> <uid> <ambiente>.
round_env() {
  local line want
  while IFS= read -r line; do
    [[ "$line" == "exec -u $1 "*"$SUITE" ]] || continue
    for want in "-w /home/$1 " "HOME=/home/$1 " "XDG_RUNTIME_DIR=/run/user/$2 " \
      "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$2/bus " "DEVSTACK_E2E_ENV=$3 " \
      "DEVSTACK_BINARY=/opt/e2e/devstack " "DEVSTACK_E2E_DISK_FULL=/mnt/e2e-disk-full "; do
      [[ "$line" == *"$want"* ]] || return 1
    done
    return 0
  done < "$LOG"
  return 1
}

case_ambientes() {
  run_run
  [[ "$STATUS" -eq 0 ]] || return 1
  round_env devstack 1000 container || return 1
  round_env dono 1001 container-dono
}

# A rodada do bootstrap é a última e a única do container dela, que nasce depois
# de o outro ser destruído e recebe o script do repositório.
case_container_do_bootstrap() {
  local text second
  run_run
  [[ "$STATUS" -eq 0 && "$(<"$LOG.runs")" -eq 2 ]] || return 1
  text="$(<"$LOG")"
  second="${text##*$'\n'run -d }"
  [[ "${text%$'\n'run -d *}" == *"DEVSTACK_E2E_ROUND=casos "*"$SUITE"*$'\n'"rm -f devstack-e2e-"* ]] || return 1
  [[ "$second" == *"/bootstrap.sh devstack-e2e-"*":/opt/e2e/bootstrap.sh"*":/home/dono/fixture"*"$SUITE"* ]] || return 1
  [[ "$second" == *"DEVSTACK_E2E_ROUND=bootstrap "*"$SUITE"* ]] || return 1
  [[ "$second" != *"ROUND=casos"* && "$second" != *"exec -u devstack -w"* ]] || return 1
  # Sem o segundo container, o caminho do bootstrap não rodou: nunca é verde.
  run_run FAKE_RUN_FAIL=2
  [[ "$STATUS" -eq 2 && "$(rounds)" == "devstack dono" ]]
}

# Num checkout com umask 077, o que se copia só o dono do arquivo lê: o run.sh
# abre os três para a conta da suíte, nos dois containers.
case_umask_fechada() {
  local before
  before="$(umask)"
  chmod 0600 "$REPO/bootstrap.sh"
  umask 077
  run_run
  umask "$before"
  chmod 0755 "$REPO/bootstrap.sh"
  [[ "$STATUS" -eq 0 && "$(rounds)" == "devstack dono dono" ]]
}

# Sem rede, a rodada do dono não começa e vale 2, em cada container; a outra roda.
# A rede que cai no meio troca o 1 do caso por 2.
case_sem_rede() {
  run_run FAKE_NET_DOWN=1
  [[ "$STATUS" -eq 2 && "$(rounds)" == "devstack dono" ]] || return 1
  log_has "ROUND=bootstrap" && ! log_has "ROUND=casos" || return 1
  run_run FAKE_NET_DOWN=2
  [[ "$STATUS" -eq 2 && "$(rounds)" == "devstack dono" ]] || return 1
  log_has "ROUND=casos" && ! log_has "ROUND=bootstrap" || return 1
  run_run FAKE_NET_DROP=1 FAKE_RC_DONO=1
  [[ "$STATUS" -eq 2 ]] || return 1
  run_run FAKE_NET_DROP=1 FAKE_RC_BOOTSTRAP=1
  [[ "$STATUS" -eq 2 ]]
}

case_gestores() {
  local user uid
  run_run
  while read -r user uid; do
    log_has "loginctl enable-linger $user" || return 1
    log_has "systemctl is-active user@$uid.service" || return 1
    log_has "exec -u $user --env XDG_RUNTIME_DIR=/run/user/$uid " || return 1
  done <<< $'devstack 1000\ndono 1001'
}

case_fixture() {
  local text before
  run_run
  text="$(<"$LOG")"
  before="${text%%"exec -u dono -w "*}"
  [[ "$before" == *"/suite/testdata/fixture devstack-e2e-"*":/home/dono/fixture"* ]] || return 1
  [[ "$before" == *"chown -R dono:dono /home/dono/fixture"* ]] || return 1
  [[ "$before" == *"chmod -R u+rwX,go+rX /home/dono/fixture"* ]]
}

case_fixture_falha() {
  run_run FAKE_FIXTURE_FAIL=1
  [[ "$STATUS" -eq 2 && -z "$(rounds)" ]]
}

# A rodada cujo usuário não fica pronto vale 2, e a outra roda mesmo assim.
case_usuario_nao_pronto() {
  run_run FAKE_LINGER_FAIL=devstack FAKE_RC_DONO=1
  [[ "$STATUS" -eq 2 && "$(rounds)" == "dono dono" ]] || return 1
  run_run FAKE_LINGER_FAIL=dono FAKE_RC_DEVSTACK=1
  [[ "$STATUS" -eq 2 && "$(rounds)" == devstack ]]
}

setup
case_codigos
report "três rodadas: o pior código é o final" $?
case_container_do_bootstrap
report "o bootstrap roda num container novo, só dele" $?
case_umask_fechada
report "umask 077: binário, suíte e bootstrap.sh abertos à outra conta" $?
case_sem_rede
report "sem rede, antes ou depois: 2, nas duas rodadas do dono" $?
case_ambientes
report "cada rodada com o usuário, o HOME e o ambiente dele" $?
case_gestores
report "cada usuário com o seu gestor" $?
case_fixture
report "fixture copiada para o dono antes da rodada dele" $?
case_fixture_falha
report "cópia da fixture falha: sai 2 sem rodar a suíte" $?
case_usuario_nao_pronto
report "usuário que não fica pronto: sai 2 e a outra rodada roda" $?

[[ "$FAILED" -eq 0 ]] || exit 1
