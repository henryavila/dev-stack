#!/usr/bin/env bash
# Testes do bootstrap.sh (ADR 0030, item 2): git e gh pelo apt-get, com sudo,
# apt-get e id falsos. O resto está em bootstrap_test.sh.
set -uo pipefail

# shellcheck source=/dev/null # biblioteca dos testes, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/bootstrap_testlib.sh"

# Só o que falta é pedido, depois do update.
case_instala_o_que_falta() {
  new_machine
  run_piped "$COPY"
  [[ "$STATUS" -eq 0 && "$LOG" != *apt-get* && "$LOG" != *sudo* ]] || return 1
  rm -- "$W/bin/gh"
  run_piped "$COPY"
  [[ "$STATUS" -eq 0 && -x "$W/bin/gh" && -x "$DEST" ]] || return 1
  [[ "$LOG" == *"sudo apt-get update"*"sudo apt-get install -y gh"* && "$LOG" != *git* ]] || return 1
  rm -- "$W/bin/gh" "$W/bin/git"
  run_piped "$COPY"
  [[ "$STATUS" -eq 0 && -x "$W/bin/gh" && -x "$W/bin/git" ]]
}

# Sem senha guardada e sem terminal, ou sem sudo: 1 com o comando pronto.
case_sem_sudo_valido() {
  local cmd="sudo apt-get update && sudo apt-get install -y git gh"
  new_machine
  rm -- "$W/bin/gh" "$W/bin/git"
  run_piped "$COPY" FAKE_SUDO=senha
  [[ "$STATUS" -eq 1 && "$ERR" == *"$cmd"* && "$LOG" != *apt-get* && ! -e "$DEST" ]] || return 1
  rm -- "$W/bin/sudo"
  run_piped "$COPY"
  [[ "$STATUS" -eq 1 && "$ERR" == *"não tem o sudo"*"apt-get install -y git gh"* && "$LOG" != *apt-get* && ! -e "$DEST" ]]
}

# Com terminal, o sudo sem senha guardada é chamado e pede a senha nele, mesmo
# com o script vindo pela entrada padrão. O terminal vem do script(1).
case_com_terminal() {
  local cmd
  new_machine
  rm -- "$W/bin/gh"
  set_envs FAKE_SUDO=senha
  printf -v cmd '%q ' "${ENVS[@]}" "$BASH"
  printf -v cmd '%s < %q 2> %q' "$cmd" "$COPY" "$W/err"
  STATUS=0
  SHELL="$BASH" script -qec "$cmd" /dev/null < /dev/null > "$W/out" || STATUS=$?
  collect
  [[ "$STATUS" -eq 0 && "$LOG" == *"sudo apt-get install"* && -x "$DEST" ]]
}

# root não precisa de sudo (contêiner limpo não o tem).
case_root() {
  new_machine
  rm -- "$W/bin/gh" "$W/bin/sudo"
  run_piped "$COPY" FAKE_UID=0
  [[ "$STATUS" -eq 0 && -x "$W/bin/gh" && -x "$DEST" ]]
}

# Para quem já é root, todo comando mostrado vem sem sudo: o apt-get que falha,
# o que não instala e o curl que falta.
case_root_mensagens() {
  local n
  new_machine
  rm -- "$W/bin/gh" "$W/bin/sudo"
  for n in falha vazio curl; do
    [[ "$n" != curl ]] || rm -- "$W/bin/curl"
    run_piped "$COPY" FAKE_UID=0 "FAKE_APT=$n"
    [[ "$STATUS" -eq 1 && "$ERR" == *": apt-get update && apt-get install -y "* &&
      "$OUT$ERR" != *sudo* ]] || return 1
  done
}

# Função exportada com o nome do programa não é programa instalado.
case_funcao_exportada() {
  new_machine
  rm -- "$W/bin/git"
  run_piped "$COPY" 'BASH_FUNC_git%%=() { :; }'
  [[ "$STATUS" -eq 0 && "$LOG" == *"apt-get install -y git"* && -x "$W/bin/git" ]] || return 1
  rm -- "$W/bin/curl"
  run_piped "$COPY" 'BASH_FUNC_curl%%=() { :; }'
  [[ "$STATUS" -eq 1 && "$ERR" == *"falta o curl"* ]]
}

# apt-get que falha, que não instala ou que não existe: 1, sem o binário.
case_apt_falha() {
  new_machine
  rm -- "$W/bin/gh"
  run_piped "$COPY" FAKE_APT=falha
  [[ "$STATUS" -eq 1 && "$ERR" == *"o apt-get falhou"* && "$LOG" != *install* && ! -e "$DEST" ]] || return 1
  run_piped "$COPY" FAKE_APT=vazio
  [[ "$STATUS" -eq 1 && "$ERR" == *"ainda falta"*gh* && ! -e "$DEST" ]] || return 1
  rm -- "$W/bin/apt-get"
  run_piped "$COPY"
  [[ "$STATUS" -eq 1 && "$ERR" == *"apt-get"* && "$LOG" != *sudo* && ! -e "$DEST" ]]
}

# Sem curl e com download pela frente: 1 antes de chamar o apt-get.
case_sem_curl() {
  new_machine
  rm -- "$W/bin/gh" "$W/bin/curl"
  run_piped "$COPY"
  [[ "$STATUS" -eq 1 && "$ERR" == *"apt-get install -y curl"* && "$LOG" != *apt-get* ]]
}

# No `curl | bash` a entrada padrão é o script: o apt-get não pode lê-la.
case_entrada_padrao() {
  new_machine
  rm -- "$W/bin/gh"
  printf '# sobra do script\n' >> "$COPY"
  run_piped "$COPY"
  [[ "$STATUS" -eq 0 && "$LOG" == *"apt-get install"* && ! -s "$W/log.stdin" ]]
}

case_instala_o_que_falta; report "instala só o que falta, depois do update" $?
case_sem_sudo_valido; report "sem sudo válido e sem terminal: 1 com o comando" $?
case_com_terminal; report "com terminal, o sudo pede a senha" $?
case_root; report "root roda o apt-get sem sudo" $?
case_root_mensagens; report "root vê os comandos sem sudo" $?
case_funcao_exportada; report "função exportada não conta como programa" $?
case_apt_falha; report "apt-get que falha: 1 sem instalar o binário" $?
case_sem_curl; report "sem curl: 1 com o comando" $?
case_entrada_padrao; report "nenhum programa lê a entrada padrão" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
