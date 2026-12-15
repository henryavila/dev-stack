#!/usr/bin/env bash
# Testes de scripts/ci-userns.sh e do passo que o chama no job gate do
# .github/workflows/ci.yml (ADR 0014).
#
# O script roda com sudo, sysctl e unshare falsos na frente do PATH: nada grava
# sysctl no host. Um caso usa o unshare real, com a chave ausente, para provar
# que as três sondas são comandos que funcionam onde há user namespace livre.
#
# Leitura do ci.yml: textual, sem parser YAML (o gate não tem um). Reconhece
# job como chave de dois espaços sob "jobs:" e passo como linha "run: <cmd>"
# de uma linha só ("- run:" ou "run:" dentro do passo). Passo em fluxo
# ("- {run: x}") ou "run: |" de várias linhas não é reconhecido, e o caso
# falha fechado: o passo some da leitura e o teste dá FAIL.
set -uo pipefail
unset CDPATH

ROOT="$(cd "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)" || exit 2
SCRIPT="$ROOT/scripts/ci-userns.sh"
CI_YML="$ROOT/.github/workflows/ci.yml"
KEY=kernel.apparmor_restrict_unprivileged_userns
USERNS_STEP="bash scripts/ci-userns.sh"
GATE_STEP="bash scripts/gate.sh --ci"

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

# Falsos em $TMP/bin (os três) e $TMP/bin-sem-unshare (sudo e sysctl).
# Cada chamada vai para $FAKE_LOG.
#   FAKE_SYSCTL_VALUE: valor da chave; vazio = chave ausente (sai 255).
#   FAKE_SUDO_FAIL=1: o sudo sai 1 sem rodar nada.
#   FAKE_UNSHARE_FAIL: padrão de case; o unshare cujos argumentos casam sai 1.
make_fakes() {
  mkdir -p "$TMP/bin" "$TMP/bin-sem-unshare"
  cat > "$TMP/bin/sysctl" << 'EOF'
#!/bin/sh
printf 'sysctl %s\n' "$*" >> "$FAKE_LOG"
case "$1" in
  -n)
    if [ -z "${FAKE_SYSCTL_VALUE:-}" ]; then
      echo "sysctl: cannot stat /proc/sys/$2: No such file or directory" >&2
      exit 255
    fi
    printf '%s\n' "$FAKE_SYSCTL_VALUE" ;;
  -w) printf '%s\n' "$2" ;;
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
}

# run_script <pasta dos falsos> [VAR=valor...] [-- <argumentos do script>]
run_script() {
  local bin=$1 envs=() args=()
  shift
  while [[ $# -gt 0 && "$1" != -- ]]; do
    envs+=("$1")
    shift
  done
  [[ $# -gt 0 ]] && shift
  args=("$@")
  : > "$TMP/log"
  STATUS=0
  OUT="$(env -u FAKE_SYSCTL_VALUE -u FAKE_SUDO_FAIL -u FAKE_UNSHARE_FAIL \
    PATH="$bin:$PATH" FAKE_LOG="$TMP/log" "${envs[@]}" \
    bash "$SCRIPT" "${args[@]}" 2> "$TMP/err")" || STATUS=$?
  ERR="$(<"$TMP/err")"
  LOG="$(<"$TMP/log")"
}

# As três sondas, a mesma condição do userns_ok de agent-distro_testlib.sh.
probes_called() {
  [[ "$LOG" == *"unshare -rm true"* &&
    "$LOG" == *"unshare -rmn sh -c mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc"* &&
    "$LOG" == *"unshare --map-user=4242 --map-group=0 true"* ]]
}

# Chave em 1: grava 0 com sudo -n, antes das sondas, e sai 0.
case_grava_zero() {
  local write="sudo -n sysctl -w $KEY=0"
  run_script "$TMP/bin" FAKE_SYSCTL_VALUE=1
  [[ "$STATUS" -eq 0 ]] && probes_called || return 1
  [[ "$LOG" == *"$write"* ]] || return 1
  # A gravação vem antes da primeira sonda.
  [[ "${LOG%%unshare*}" == *"$write"* ]]
}

case_ja_zero() {
  run_script "$TMP/bin" FAKE_SYSCTL_VALUE=0
  [[ "$STATUS" -eq 0 && "$LOG" != *sudo* ]] && probes_called
}

# Chave ausente no kernel não é falha: as sondas decidem.
case_chave_ausente() {
  run_script "$TMP/bin"
  [[ "$STATUS" -eq 0 && "$LOG" != *sudo* && "$OUT$ERR" == *"$KEY"*ausente* ]] &&
    probes_called
}

case_ausente_e_sonda_falha() {
  run_script "$TMP/bin" 'FAKE_UNSHARE_FAIL=*'
  [[ "$STATUS" -eq 1 && "$ERR" == *"user namespace sem privilégio"* ]]
}

# Gravação que falha só avisa; com as sondas passando, sai 0.
case_gravacao_falha_sonda_passa() {
  run_script "$TMP/bin" FAKE_SYSCTL_VALUE=1 FAKE_SUDO_FAIL=1
  [[ "$STATUS" -eq 0 && "$ERR" == *"não gravou"* ]] && probes_called
}

case_gravacao_falha_sonda_falha() {
  run_script "$TMP/bin" FAKE_SYSCTL_VALUE=1 FAKE_SUDO_FAIL=1 'FAKE_UNSHARE_FAIL=*'
  [[ "$STATUS" -eq 1 && "$ERR" == *"não gravou"* &&
    "$ERR" == *"user namespace sem privilégio"* ]]
}

# Cada sonda sozinha derruba o passo, com o nome dela e o erro do unshare.
case_sonda_rm_falha() {
  run_script "$TMP/bin" FAKE_SYSCTL_VALUE=0 'FAKE_UNSHARE_FAIL=-rm true'
  [[ "$STATUS" -eq 1 && "$ERR" == *"unshare -rm true"* &&
    "$ERR" == *"Operation not permitted"* ]] && probes_called
}

case_sonda_binfmt_falha() {
  run_script "$TMP/bin" FAKE_SYSCTL_VALUE=0 'FAKE_UNSHARE_FAIL=-rmn sh -c *'
  [[ "$STATUS" -eq 1 && "$ERR" == *binfmt_misc* ]] && probes_called
}

case_sonda_map_user_falha() {
  run_script "$TMP/bin" FAKE_SYSCTL_VALUE=0 'FAKE_UNSHARE_FAIL=--map-user=4242 *'
  [[ "$STATUS" -eq 1 && "$ERR" == *"--map-user=4242"* ]] && probes_called
}

case_argumento() {
  run_script "$TMP/bin" FAKE_SYSCTL_VALUE=1 -- --qualquer
  [[ "$STATUS" -eq 2 && -z "$LOG" ]]
}

# unshare real, sudo e sysctl falsos com a chave ausente: as sondas são
# comandos válidos e passam num host com user namespace livre (o mesmo que a
# suíte agent-distro_verify_env_test.sh já exige).
case_unshare_real() {
  run_script "$TMP/bin-sem-unshare"
  [[ "$STATUS" -eq 0 && "$LOG" != *unshare* ]]
}

# Passos do ci.yml, um por linha: "<job><TAB><comando do run>", na ordem.
ci_steps() { # <ci.yml>
  awk '
    /^jobs:[ \t]*$/ { injobs = 1; job = ""; next }
    /^[^ \t#]/ { injobs = 0 }
    !injobs { next }
    /^  [A-Za-z0-9_-]+:[ \t]*$/ { job = $1; sub(/:$/, "", job); next }
    job != "" && /^[ ]+(-[ ]+)?run:[ ]+[^ ]/ {
      r = $0
      sub(/^[ ]+(-[ ]+)?run:[ ]+/, "", r)
      sub(/[ \t\r]+$/, "", r)
      print job "\t" r
    }
  ' "$1"
}

# 0 se o job gate tem o passo do ci-userns.sh antes do passo do gate.sh --ci.
ci_userns_before_gate() { # <ci.yml>
  local steps line i=0 userns=-1 gate=-1
  steps="$(ci_steps "$1")" || return 2
  while IFS= read -r line; do
    [[ "${line%%$'\t'*}" == gate ]] || continue
    i=$((i + 1))
    case "${line#*$'\t'}" in
      "$USERNS_STEP") [[ "$userns" -lt 0 ]] && userns=$i ;;
      "$GATE_STEP") [[ "$gate" -lt 0 ]] && gate=$i ;;
    esac
  done <<< "$steps"
  [[ "$userns" -gt 0 && "$gate" -gt 0 && "$userns" -lt "$gate" ]]
}

case_ci_yml_real() {
  ci_userns_before_gate "$CI_YML"
}

# Mutações do ci.yml real: cada uma tem que ser recusada.
mutant() { # <nome>
  local m="$TMP/ci-$1.yml"
  sed '/scripts\/ci-userns\.sh/d' "$CI_YML" > "$m" || return 2
  printf '%s' "$m"
}

case_mutacao_sem_passo() {
  local m
  m="$(mutant sem)" || return 1
  ! ci_userns_before_gate "$m"
}

case_mutacao_depois_do_gate() {
  local m
  m="$(mutant depois)" || return 1
  awk -v s="$USERNS_STEP" -v g="$GATE_STEP" '
    { print }
    index($0, "- run: " g) { print "      - run: " s }
  ' "$m" > "$m.2" || return 1
  [[ "$(ci_steps "$m.2")" == *"$USERNS_STEP"* ]] || return 1
  ! ci_userns_before_gate "$m.2"
}

case_mutacao_outro_job() {
  local m
  m="$(mutant outro)" || return 1
  printf '  outro:\n    runs-on: ubuntu-latest\n    steps:\n      - run: %s\n' \
    "$USERNS_STEP" >> "$m"
  [[ "$(ci_steps "$m")" == *"outro"$'\t'"$USERNS_STEP"* ]] || return 1
  ! ci_userns_before_gate "$m"
}

# "run: |" de várias linhas não é lido: falha fechado.
case_mutacao_run_bloco() {
  local m
  m="$(mutant bloco)" || return 1
  awk -v s="$USERNS_STEP" -v g="$GATE_STEP" '
    index($0, "- run: " g) { print "      - run: |"; print "          " s }
    { print }
  ' "$m" > "$m.2" || return 1
  ! ci_userns_before_gate "$m.2"
}

make_fakes
case_grava_zero; report "chave em 1: grava 0 com sudo -n antes das sondas" $?
case_ja_zero; report "chave já em 0: não chama sudo" $?
case_chave_ausente; report "chave ausente: avisa, não falha, sondas decidem" $?
case_ausente_e_sonda_falha; report "chave ausente e sonda que falha: sai 1" $?
case_gravacao_falha_sonda_passa; report "gravação que falha e sondas ok: avisa e sai 0" $?
case_gravacao_falha_sonda_falha; report "gravação que falha e sonda que falha: sai 1" $?
case_sonda_rm_falha; report "unshare -rm que falha: sai 1 com o erro" $?
case_sonda_binfmt_falha; report "binfmt_misc no namespace que falha: sai 1" $?
case_sonda_map_user_falha; report "--map-user que falha: sai 1" $?
case_argumento; report "argumento: sai 2 sem chamar nada" $?
case_unshare_real; report "sondas com o unshare real passam" $?
case_ci_yml_real; report "ci.yml: passo no job gate, antes do gate.sh --ci" $?
case_mutacao_sem_passo; report "mutação: passo removido é recusado" $?
case_mutacao_depois_do_gate; report "mutação: passo depois do gate é recusado" $?
case_mutacao_outro_job; report "mutação: passo em outro job é recusado" $?
case_mutacao_run_bloco; report "mutação: run em bloco não é lido (falha fechado)" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
