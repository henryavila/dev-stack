#!/usr/bin/env bash
# Testes dos scripts/*_test.sh rodando ao mesmo tempo no scripts/gate.sh
# (scripts/gate/tests.sh, ADR 0014). Cada caso monta um repositório
# temporário (gate_testlib.sh) com testes falsos, que se esperam por arquivo
# em $MARKS, com limite de tempo.
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do gate, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/gate_testlib.sh"

GATE_PID=""
FAKEBIN=""

# Só o gate que este arquivo abriu; ele encerra os testes dele.
stop_gate() {
  [[ -z "$GATE_PID" ]] || kill -TERM "$GATE_PID" 2> /dev/null
  cleanup
}
trap stop_gate EXIT

# Teste falso rastreado; o corpo usa $marks e wait_for (até 10 s).
fake_test() { # <nome> <corpo>
  {
    printf '#!/usr/bin/env bash\nexport marks=%q name=%q\n' "$MARKS" "$1"
    printf '%s\n' 'wait_for() {' '  local i' '  for ((i = 0; i < 200; i++)); do' \
      "    [[ ! -e \"\$marks/\$1\" ]] || return 0" '    sleep 0.05' '  done' '  return 1' '}'
    printf '%s\n' "$2"
  } > "$REPO/scripts/$1_test.sh"
  git -C "$REPO" add -- "scripts/$1_test.sh"
}

# Espera <arquivo> aparecer em $MARKS, até 20 s.
wait_mark() { # <arquivo>
  local i
  for ((i = 0; i < 400; i++)); do
    [[ ! -e "$MARKS/$1" ]] || return 0
    sleep 0.05
  done
  return 1
}

# Comando falso na frente do PATH do gate; o corpo é bash.
fake_bin() { # <nome> <corpo>
  new_dir FAKEBIN
  printf '#!/bin/bash\n%s\n' "$2" > "$FAKEBIN/$1"
  chmod +x "$FAKEBIN/$1"
  gate_env PATH="$FAKEBIN:$PATH"
}

show() {
  printf '  código %s\n%s\n%s\n' "$STATUS" "$OUT" "$ERR"
  return 1
}

# Cada um só termina se o outro começou; o TMPDIR de cada um é só dele.
case_juntos() {
  new_repo
  fake_bin nproc 'echo 2'
  # shellcheck disable=SC2016 # o corpo é expandido pelo teste falso
  {
    fake_test a ': > "$marks/a"; echo "$TMPDIR" > "$marks/tmp-a"; [[ -d "$TMPDIR" ]] && wait_for b'
    fake_test b ': > "$marks/b"; echo "$TMPDIR" > "$marks/tmp-b"; [[ -d "$TMPDIR" ]] && wait_for a'
  }
  run_gate
  [[ "$STATUS" -eq 0 ]] && step_is "teste scripts/a_test.sh" 0 &&
    step_is "teste scripts/b_test.sh" 0 &&
    [[ "$(< "$MARKS/tmp-a")" != "$(< "$MARKS/tmp-b")" ]] || show
}

# <n> testes que anotam quantos rodam; OUT_MAX é o maior número visto.
OUT_MAX=0
count_running() { # <n>
  local i seen
  mkdir "$MARKS/run"
  for ((i = 1; i <= $1; i++)); do
    # shellcheck disable=SC2016 # o corpo é expandido pelo teste falso
    fake_test "t$i" ': > "$marks/run/$name"; sleep 0.3
set -- "$marks"/run/*; echo $# >> "$marks/seen"; sleep 0.1; rm "$marks/run/$name"'
  done
  run_gate
  [[ "$STATUS" -eq 0 ]] || { show; return; }
  OUT_MAX=0
  while read -r seen; do
    [[ "$seen" -le "$OUT_MAX" ]] || OUT_MAX=$seen
  done < "$MARKS/seen"
}

# <n de testes> <máximo esperado> <corpo do nproc falso>. O nproc de verdade
# obedece às OMP_*; o gate as tira do ambiente dele.
limit_is() {
  new_repo
  fake_bin nproc "$3"
  GATE_ENV+=(OMP_NUM_THREADS=5 OMP_THREAD_LIMIT=5)
  count_running "$1" || return 1
  [[ "$OUT_MAX" -eq "$2" ]] || { echo "  máximo $OUT_MAX, quero $2"; return 1; }
}

case_teto() {
  limit_is 5 2 "echo \"\${OMP_NUM_THREADS:-\${OMP_THREAD_LIMIT:-2}}\"" && limit_is 9 6 'echo 64'
}

case_nproc_falha() {
  limit_is 3 1 'echo 4; exit 1' && limit_is 3 1 'echo muitos' && limit_is 3 1 'echo 0'
}

# O primeiro acaba por último: só acaba quando o terceiro, que entra na vaga
# do segundo, começou. Saída e resumo seguem a ordem dos
# nomes, com o stdout e o stderr de cada um inteiros e no passo certo.
case_ordem_e_saida() {
  local want
  new_repo
  fake_bin nproc 'echo 2'
  # shellcheck disable=SC2016 # o corpo é expandido pelo teste falso
  {
    fake_test a 'echo a1; echo ea1 >&2; wait_for c || exit 1; echo a2; echo ea2 >&2'
    fake_test b 'echo b1; echo eb1 >&2; echo b2; echo eb2 >&2'
    fake_test c ': > "$marks/c"'
  }
  run_gate
  want=$'== teste scripts/a_test.sh\na1\na2\n-- teste scripts/a_test.sh: código 0\n'
  want+=$'== teste scripts/b_test.sh\nb1\nb2\n-- teste scripts/b_test.sh: código 0\n'
  [[ "$STATUS" -eq 0 && "$OUT" == *"$want"* ]] &&
    [[ $'\n'"$ERR"$'\n' == *$'\nea1\nea2\neb1\neb2\n'* ]] &&
    [[ "$OUT" == *$'\nresumo: teste scripts/a_test.sh: 0\nresumo: teste scripts/b_test.sh: 0\n'* ]] || show
}

case_codigos() {
  new_repo
  fake_test a 'exit 1'
  fake_test b 'exit 0'
  run_gate
  [[ "$STATUS" -eq 1 ]] && step_is "teste scripts/a_test.sh" 1 || return 1
  fake_test c 'exit 2'
  fake_test d 'exit 3'
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "teste scripts/a_test.sh" 1 &&
    step_is "teste scripts/b_test.sh" 0 && step_is "teste scripts/c_test.sh" 2 &&
    step_is "teste scripts/d_test.sh" 3
}

# Morto por sinal dá 137. Sem código gravado (o teste mata quem o gravaria)
# e código que não é número dão 2.
case_sem_codigo() {
  new_repo
  # shellcheck disable=SC2016 # o corpo é expandido pelo teste falso
  {
    fake_test a 'kill -9 $$'
    fake_test b 'kill -9 "$PPID"'
    fake_test c 'echo zero > "${TMPDIR%/*}/code"; kill -9 "$PPID"'
  }
  fake_test d 'exit 0'
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "teste scripts/a_test.sh" 137 &&
    step_is "teste scripts/b_test.sh" 2 && step_is "teste scripts/c_test.sh" 2 &&
    step_is "teste scripts/d_test.sh" 0 &&
    [[ "$ERR" == *"scripts/b_test.sh acabou sem gravar o código"* ]] || show
}

# mktemp -d que falha só na hora dos testes (o último verificador o arma).
case_mktemp_falha() {
  new_repo
  fake_bin mktemp "[[ \"\$*\" != *-d* || ! -e '$MARKS/chamados-todos' ]] || exit 1
exec /usr/bin/mktemp \"\$@\""
  printf '#!/usr/bin/env bash\n: > %q\n' "$MARKS/chamados-todos" > "$REPO/scripts/check-shell-lints.sh"
  # shellcheck disable=SC2016 # o corpo é expandido pelo teste falso
  fake_test a ': > "$marks/rodou"'
  run_gate
  [[ "$STATUS" -eq 2 && ! -e "$MARKS/rodou" ]] && step_is "teste scripts/a_test.sh" 2 &&
    [[ "$ERR" == *"mktemp falhou"* ]] || show
}

# <sinal> <código> <começo do corpo>: o gate interrompido com dois testes
# rodando, cada um com um filho, sai com o código e não deixa nada.
interrupted() {
  local f pid scratch
  new_repo
  new_dir scratch
  fake_bin nproc 'echo 2'
  for f in a b; do
    # shellcheck disable=SC2016 # o corpo é expandido pelo teste falso
    fake_test "$f" "$3"'
sleep 60 & echo "$$ $!" > "$marks/pids-$name"
mkdir "$TMPDIR/x"; : > "$TMPDIR/x/f"; chmod 500 "$TMPDIR/x"; : > "$marks/pronto-$name"; wait; sleep 60'
  done
  # Com set -m o INT não nasce ignorado no processo em segundo plano.
  set -m
  (cd "$REPO" && exec env "${GATE_ENV[@]}" TMPDIR="$scratch" bash scripts/gate.sh) > "$MARKS/out" 2>&1 &
  GATE_PID=$!
  set +m
  wait_mark pronto-a && wait_mark pronto-b || return 1
  kill "-$1" "$GATE_PID"
  STATUS=0
  wait "$GATE_PID" || STATUS=$?
  GATE_PID=""
  [[ "$STATUS" -eq "$2" ]] || { echo "  $1: código $STATUS"; return 1; }
  [[ -z "$(ls -A -- "$scratch")" ]] || { echo "  $1: sobrou pasta"; return 1; }
  for pid in $(< "$MARKS/pids-a") $(< "$MARKS/pids-b"); do
    ! kill -0 "$pid" 2> /dev/null || { echo "  $1: sobrou o processo $pid"; return 1; }
  done
}

# No TERM, a limpeza do próprio teste também roda.
case_interrompido() {
  # shellcheck disable=SC2016 # o corpo é expandido pelo teste falso
  interrupted TERM 143 'trap ": > \"$marks/limpou-$name\"" EXIT' || return 1
  [[ -e "$MARKS/limpou-a" && -e "$MARKS/limpou-b" ]] || { echo "  o teste não limpou"; return 1; }
  interrupted INT 130 '' && interrupted HUP 129 ''
}

case_ignora_term() {
  interrupted TERM 143 "trap '' TERM"
}

case_sem_biblioteca() {
  new_repo
  rm "$REPO/scripts/gate/tests.sh"
  run_gate
  [[ "$STATUS" -eq 2 && "$OUT" != *"== "* && "$ERR" == *"scripts/gate/tests.sh"* ]]
}

case_sem_teste() {
  new_repo
  run_gate
  [[ "$STATUS" -eq 0 && "$OUT" != *"== teste scripts/"* ]] || show
}

case_juntos; report "dois testes rodam ao mesmo tempo, cada um com o seu TMPDIR" $?
case_teto; report "nunca mais que o menor entre 6 e o nproc, sem as OMP_*" $?
case_nproc_falha; report "nproc que falha ou não devolve número roda um por vez" $?
case_ordem_e_saida; report "vaga aberta sobe o próximo; saída e resumo na ordem dos nomes, sem misturar" $?
case_codigos; report "códigos 1, 2 e 3 ficam em cada passo e no final" $?
case_sem_codigo; report "teste morto por sinal ou sem código não vira 0" $?
case_mktemp_falha; report "mktemp que falha dá 2 sem rodar teste" $?
case_interrompido; report "TERM, INT e HUP encerram os testes e os filhos e apagam a pasta" $?
case_ignora_term; report "teste que ignora o TERM é encerrado" $?
case_sem_biblioteca; report "sem scripts/gate/tests.sh dá 2" $?
case_sem_teste; report "nenhum teste rastreado dá 0" $?
finish
