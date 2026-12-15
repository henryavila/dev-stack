#!/usr/bin/env bash
# Testes de scripts/ci-userns.sh (ADR 0014; D05-82 no ADR 0019). O passo que
# o chama no ci.yml é conferido em ci-userns-step_test.sh.
#
# O script roda com sudo, sysctl e unshare falsos na frente do PATH: nada grava
# sysctl no host. Um caso usa o unshare real, com a chave ausente, para provar
# que as sondas são comandos que funcionam onde há user namespace livre.
set -uo pipefail
unset CDPATH

ROOT="$(cd "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)" || exit 2
SCRIPT="$ROOT/scripts/ci-userns.sh"
KEY=kernel.apparmor_restrict_unprivileged_userns

TMP="$(mktemp -d)" || exit 2
trap 'rm -rf "$TMP"' EXIT
FAILED=0
STATUS=0 OUT="" ERR="" LOG=""

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    printf '  status=%s\n  stdout: %s\n  stderr: %s\n  log: %s\n' \
      "$STATUS" "$OUT" "$ERR" "$LOG"
    FAILED=$((FAILED + 1))
  fi
}

# Falsos em $TMP/bin (os três), $TMP/bin-sem-unshare (sudo e sysctl) e
# $TMP/bin-sem-sysctl (sudo e unshare). Cada chamada vai para $FAKE_LOG.
#   FAKE_SYSCTL_VALUE: valor inicial da chave; vazio = chave ausente (sai 255).
#     O "sysctl -w" grava em $FAKE_STATE, que o "-n" relê.
#   FAKE_SYSCTL_W_NOOP=1: o "-w" sai 0 sem gravar.
#   FAKE_SUDO_FAIL=1: o sudo sai 1 sem rodar nada.
#   FAKE_UNSHARE_FAIL: padrão de case; o unshare cujos argumentos casam sai 1.
make_fakes() {
  mkdir -p "$TMP/bin" "$TMP/bin-sem-unshare" "$TMP/bin-sem-sysctl"
  cat > "$TMP/bin/sysctl" << 'EOF'
#!/bin/sh
printf 'sysctl %s\n' "$*" >> "$FAKE_LOG"
case "$1" in
  -n)
    if [ -f "$FAKE_STATE" ]; then
      cat "$FAKE_STATE"
    elif [ -n "${FAKE_SYSCTL_VALUE:-}" ]; then
      printf '%s\n' "$FAKE_SYSCTL_VALUE"
    else
      echo "sysctl: cannot stat /proc/sys/$2: No such file or directory" >&2
      exit 255
    fi ;;
  -w)
    [ "${FAKE_SYSCTL_W_NOOP:-}" = 1 ] || printf '%s\n' "${2#*=}" > "$FAKE_STATE"
    printf '%s\n' "$2" ;;
  *) exit 2 ;;
esac
EOF
  cat > "$TMP/bin/sudo" << 'EOF'
#!/bin/sh
printf 'sudo %s\n' "$*" >> "$FAKE_LOG"
if [ "${FAKE_SUDO_FAIL:-}" = 1 ]; then
  echo "sudo: a password is required" >&2
  exit 1
fi
[ "$1" = -n ] || exit 3
shift
exec "$@"
EOF
  cat > "$TMP/bin/unshare" << 'EOF'
#!/bin/sh
printf 'unshare %s\n' "$*" >> "$FAKE_LOG"
case "$*" in
  ${FAKE_UNSHARE_FAIL:-//nunca//})
    echo "unshare: write failed /proc/self/uid_map: Operation not permitted" >&2
    exit 1 ;;
esac
exit 0
EOF
  chmod 755 "$TMP/bin/sysctl" "$TMP/bin/sudo" "$TMP/bin/unshare"
  cp "$TMP/bin/sysctl" "$TMP/bin/sudo" "$TMP/bin-sem-unshare/"
  cp "$TMP/bin/sudo" "$TMP/bin/unshare" "$TMP/bin-sem-sysctl/"
}

# run_script <PATH> [VAR=valor...] [-- <argumentos do script>]
run_script() {
  local path=$1 envs=() args=()
  shift
  while [[ $# -gt 0 && "$1" != -- ]]; do
    envs+=("$1")
    shift
  done
  [[ $# -gt 0 ]] && shift
  args=("$@")
  : > "$TMP/log"
  rm -f "$TMP/state"
  STATUS=0
  OUT="$(env -u FAKE_SYSCTL_VALUE -u FAKE_SYSCTL_W_NOOP -u FAKE_SUDO_FAIL \
    -u FAKE_UNSHARE_FAIL PATH="$path" FAKE_LOG="$TMP/log" \
    FAKE_STATE="$TMP/state" "${envs[@]}" \
    "$BASH" "$SCRIPT" "${args[@]}" 2> "$TMP/err")" || STATUS=$?
  ERR="$(<"$TMP/err")"
  LOG="$(<"$TMP/log")"
}

# As três sondas: as duas do userns_ok de agent-distro_testlib.sh e o
# unshare -rm do caso do reexec.
probes_called() {
  [[ "$LOG" == *"unshare -rm true"* &&
    "$LOG" == *"unshare -rmn sh -c mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc"* &&
    "$LOG" == *"unshare --map-user=4242 --map-group=0 true"* ]]
}

# Chave em 1: grava 0 com sudo -n antes das sondas, relê e mostra o valor.
case_grava_zero() {
  local write="sudo -n sysctl -w $KEY=0"
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=1
  [[ "$STATUS" -eq 0 && "$OUT" == *"$KEY: 1 -> 0 (relido)"* ]] &&
    probes_called || return 1
  # Relê depois de gravar.
  [[ "$LOG" == *"$write"* && "${LOG#*"$write"}" == *"sysctl -n $KEY"* ]] || return 1
  # A gravação vem antes da primeira sonda.
  [[ "${LOG%%unshare*}" == *"$write"* ]]
}

# Gravação que sai 0 sem efeito: a releitura denuncia; as sondas decidem.
case_gravacao_sem_efeito() {
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=1 FAKE_SYSCTL_W_NOOP=1
  [[ "$STATUS" -eq 0 && "$ERR" == *"releitura dá 1"* && "$OUT" != *"-> "* ]] &&
    probes_called || return 1
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=1 FAKE_SYSCTL_W_NOOP=1 'FAKE_UNSHARE_FAIL=*'
  [[ "$STATUS" -eq 1 && "$ERR" == *"releitura dá 1"* ]]
}

case_ja_zero() {
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=0
  [[ "$STATUS" -eq 0 && "$LOG" != *sudo* ]] && probes_called
}

# Chave ausente no kernel não é falha: as sondas decidem.
case_chave_ausente() {
  run_script "$TMP/bin:$PATH"
  [[ "$STATUS" -eq 0 && "$LOG" != *sudo* && "$ERR" == *"$KEY ausente"* ]] &&
    probes_called
}

# Sem sysctl no PATH: a mensagem diz isso, não "chave ausente".
case_sysctl_ausente() {
  run_script "$TMP/bin-sem-sysctl"
  [[ "$STATUS" -eq 0 && "$ERR" == *"sysctl ausente"* && "$ERR" != *"$KEY ausente"* &&
    "$LOG" != *sudo* ]] && probes_called
}

case_ausente_e_sonda_falha() {
  run_script "$TMP/bin:$PATH" 'FAKE_UNSHARE_FAIL=*'
  [[ "$STATUS" -eq 1 && "$ERR" == *"user namespace sem privilégio"* ]]
}

# Gravação recusada só avisa; com as sondas passando, sai 0.
case_gravacao_falha_sonda_passa() {
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=1 FAKE_SUDO_FAIL=1
  [[ "$STATUS" -eq 0 && "$ERR" == *"não gravou"* ]] && probes_called
}

case_gravacao_falha_sonda_falha() {
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=1 FAKE_SUDO_FAIL=1 'FAKE_UNSHARE_FAIL=*'
  [[ "$STATUS" -eq 1 && "$ERR" == *"não gravou"* &&
    "$ERR" == *"user namespace sem privilégio"* ]]
}

# Cada sonda sozinha derruba o passo, com o nome dela e o erro do unshare.
case_sonda_rm_falha() {
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=0 'FAKE_UNSHARE_FAIL=-rm true'
  [[ "$STATUS" -eq 1 && "$ERR" == *"unshare -rm true"* &&
    "$ERR" == *"Operation not permitted"* ]] && probes_called
}

case_sonda_binfmt_falha() {
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=0 'FAKE_UNSHARE_FAIL=-rmn sh -c *'
  [[ "$STATUS" -eq 1 && "$ERR" == *binfmt_misc* ]] && probes_called
}

case_sonda_map_user_falha() {
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=0 'FAKE_UNSHARE_FAIL=--map-user=4242 *'
  [[ "$STATUS" -eq 1 && "$ERR" == *"--map-user=4242"* ]] && probes_called
}

case_argumento() {
  run_script "$TMP/bin:$PATH" FAKE_SYSCTL_VALUE=1 -- --qualquer
  [[ "$STATUS" -eq 2 && -z "$LOG" ]]
}

# unshare real, sudo e sysctl falsos com a chave ausente: as sondas são
# comandos válidos e passam num host com user namespace livre (o mesmo que a
# suíte agent-distro_verify_env_test.sh já exige).
case_unshare_real() {
  run_script "$TMP/bin-sem-unshare:$PATH"
  [[ "$STATUS" -eq 0 && "$LOG" != *unshare* ]]
}

make_fakes
case_grava_zero; report "chave em 1: grava 0 com sudo -n antes das sondas e relê" $?
case_gravacao_sem_efeito; report "gravação sem efeito: a releitura avisa, as sondas decidem" $?
case_ja_zero; report "chave já em 0: não chama sudo" $?
case_chave_ausente; report "chave ausente: avisa, não falha, sondas decidem" $?
case_sysctl_ausente; report "sysctl ausente: diz que falta o sysctl, sondas decidem" $?
case_ausente_e_sonda_falha; report "chave ausente e sonda que falha: sai 1" $?
case_gravacao_falha_sonda_passa; report "gravação recusada e sondas ok: avisa e sai 0" $?
case_gravacao_falha_sonda_falha; report "gravação recusada e sonda que falha: sai 1" $?
case_sonda_rm_falha; report "unshare -rm que falha: sai 1 com o erro" $?
case_sonda_binfmt_falha; report "binfmt_misc no namespace que falha: sai 1" $?
case_sonda_map_user_falha; report "--map-user que falha: sai 1" $?
case_argumento; report "argumento: sai 2 sem chamar nada" $?
case_unshare_real; report "sondas com o unshare real passam" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
