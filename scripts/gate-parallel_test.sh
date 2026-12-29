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
SCRATCH=""

# Só o gate que este arquivo abriu; ele encerra os testes dele.
stop_gate() {
  [[ -z "$GATE_PID" ]] || kill -TERM "$GATE_PID" 2> /dev/null
  cleanup
}
trap stop_gate EXIT

# Teste falso rastreado; o corpo vem do stdin e usa $marks, $name e wait_for
# (até 10 s).
fake_test() { # <nome>
  {
    printf '#!/usr/bin/env bash\nexport marks=%q name=%q\n' "$MARKS" "$1"
    printf '%s\n' 'wait_for() {' '  local i' '  for ((i = 0; i < 200; i++)); do' \
      "    [[ ! -e \"\$marks/\$1\" ]] || return 0" '    sleep 0.05' '  done' '  return 1' '}'
    cat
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
  fake_test a <<'EOF'
: > "$marks/a"; echo "$TMPDIR" > "$marks/tmp-a"; [[ -d "$TMPDIR" ]] && wait_for b
EOF
  fake_test b <<'EOF'
: > "$marks/b"; echo "$TMPDIR" > "$marks/tmp-b"; [[ -d "$TMPDIR" ]] && wait_for a
EOF
  run_gate
  [[ "$STATUS" -eq 0 ]] && step_is "teste scripts/a_test.sh" 0 &&
    step_is "teste scripts/b_test.sh" 0 &&
    [[ "$(< "$MARKS/tmp-a")" != "$(< "$MARKS/tmp-b")" ]] || show
}

# <n> testes anotam quantos rodam (OUT_MAX é o maior). Nenhum sai antes de
# <esperado> rodarem juntos, ou de 10 s; a folga só dá tempo de um a mais chegar.
count_running() { # <n> <esperado>
  local i seen
  mkdir "$MARKS/run" && echo "$2" > "$MARKS/want"
  for ((i = 1; i <= $1; i++)); do
    fake_test "t$i" <<'EOF'
: > "$marks/run/$name"; read -r want < "$marks/want"; set -- "$marks"/run/*
[[ $# -lt $want ]] || : > "$marks/cheio"; wait_for cheio || : > "$marks/cheio"; sleep 0.6
set -- "$marks"/run/*; echo $# >> "$marks/seen"; rm "$marks/run/$name"
EOF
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
  # Cada teste demora a subir, como na máquina carregada: o mkdir da pasta dele.
  printf '#!/bin/bash\n[[ "$*" != */tmp ]] || sleep 0.2\nexec /usr/bin/mkdir "$@"\n' > "$FAKEBIN/mkdir" && chmod +x "$FAKEBIN/mkdir"
  GATE_ENV+=(OMP_NUM_THREADS=5 OMP_THREAD_LIMIT=5)
  count_running "$1" "$2" || return 1
  [[ "$OUT_MAX" -eq "$2" ]] || { echo "  máximo $OUT_MAX, quero $2"; return 1; }
}

case_teto() {
  limit_is 5 2 "echo \"\${OMP_NUM_THREADS:-\${OMP_THREAD_LIMIT:-2}}\"" && limit_is 9 6 'echo 64'
}

case_nproc_falha() {
  limit_is 3 1 'echo 4; exit 1' && limit_is 3 1 'echo muitos' && limit_is 3 1 'echo 0'
}

# O primeiro acaba por último: só acaba quando o terceiro, que entra na vaga
# do segundo, começou. Saída e resumo seguem a ordem dos nomes, com o
# stdout e o stderr de cada um inteiros e no passo certo.
case_ordem_e_saida() {
  local want
  new_repo
  fake_bin nproc 'echo 2'
  fake_test a <<< 'echo a1; echo ea1 >&2; wait_for c || exit 1; echo a2; echo ea2 >&2'
  fake_test b <<< 'echo b1; echo eb1 >&2; echo b2; echo eb2 >&2'
  fake_test c <<'EOF'
: > "$marks/c"
EOF
  run_gate
  want=$'== teste scripts/a_test.sh\na1\na2\n-- teste scripts/a_test.sh: código 0\n'
  want+=$'== teste scripts/b_test.sh\nb1\nb2\n-- teste scripts/b_test.sh: código 0\n'
  [[ "$STATUS" -eq 0 && "$OUT" == *"$want"* ]] &&
    [[ $'\n'"$ERR"$'\n' == *$'\nea1\nea2\neb1\neb2\n'* ]] &&
    [[ "$OUT" == *$'\nresumo: teste scripts/a_test.sh: 0\nresumo: teste scripts/b_test.sh: 0\n'* ]] || show
}

case_codigos() {
  new_repo
  fake_test a <<< 'exit 1'
  fake_test b <<< 'exit 0'
  run_gate
  [[ "$STATUS" -eq 1 ]] && step_is "teste scripts/a_test.sh" 1 || return 1
  fake_test c <<< 'exit 2'
  fake_test d <<< 'exit 3'
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "teste scripts/a_test.sh" 1 &&
    step_is "teste scripts/b_test.sh" 0 && step_is "teste scripts/c_test.sh" 2 &&
    step_is "teste scripts/d_test.sh" 3
}

# Morto por sinal dá 137. Sem código gravado (o teste mata quem o gravaria)
# e código que não é número dão 2.
case_sem_codigo() {
  new_repo
  fake_test a <<'EOF'
kill -9 $$
EOF
  fake_test b <<'EOF'
kill -9 "$PPID"
EOF
  fake_test c <<'EOF'
echo zero > "${TMPDIR%/*}/code"; kill -9 "$PPID"
EOF
  fake_test d <<< 'exit 0'
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "teste scripts/a_test.sh" 137 &&
    step_is "teste scripts/b_test.sh" 2 && step_is "teste scripts/c_test.sh" 2 &&
    step_is "teste scripts/d_test.sh" 0 &&
    [[ "$ERR" == *"scripts/b_test.sh acabou sem gravar o código"* ]] || show
}

# O que sobra no TMPDIR do teste é achado, com até 5 nomes e sem o conteúdo;
# código diferente de 0 não muda, e TMPDIR que não dá para ver é 2.
case_sobra() {
  new_repo
  fake_test a <<'EOF'
echo conteudo-sentinela > "$TMPDIR/.oculto"; : > "$TMPDIR/"$'z\nw'
EOF
  fake_test b <<'EOF'
for i in 1 2 3 4 5 6 7; do : > "$TMPDIR/f$i"; done; exit 2
EOF
  fake_test c <<'EOF'
mkdir "$TMPDIR/d"; exit 3
EOF
  fake_test d <<'EOF'
f="$(mktemp)"; rm "$f"
EOF
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "teste scripts/a_test.sh" 1 && step_is "teste scripts/b_test.sh" 2 &&
    step_is "teste scripts/c_test.sh" 3 && step_is "teste scripts/d_test.sh" 0 &&
    [[ "$ERR" == *"scripts/a_test.sh deixou no TMPDIR: .oculto \$'z\nw'"$'\n'* && "$OUT$ERR" != *conteudo-sentinela* ]] &&
    [[ "$ERR" == *"scripts/b_test.sh deixou no TMPDIR: f1 f2 f3 f4 f5 (e mais 2)"$'\n'* ]] &&
    [[ "$ERR" != *"d_test.sh deixou"* ]] || show
}

case_sobra_ilegivel() {
  new_repo
  fake_test a <<'EOF'
chmod 000 "$TMPDIR"
EOF
  # Para root o modo não vale.
  [[ "$(id -u)" -ne 0 ]] || return 0
  run_gate
  { [[ "$STATUS" -eq 2 ]] && step_is "teste scripts/a_test.sh" 2; } || show
}

# mktemp -d que falha só na hora dos testes (o último verificador o arma).
case_mktemp_falha() {
  new_repo
  fake_bin mktemp "[[ \"\$*\" != *-d* || ! -e '$MARKS/chamados-todos' ]] || exit 1
exec /usr/bin/mktemp \"\$@\""
  printf '#!/usr/bin/env bash\n: > %q\n' "$MARKS/chamados-todos" > "$REPO/scripts/check-shell-lints.sh"
  fake_test a <<'EOF'
: > "$marks/rodou"
EOF
  run_gate
  [[ "$STATUS" -eq 2 && ! -e "$MARKS/rodou" ]] && step_is "teste scripts/a_test.sh" 2 &&
    [[ "$ERR" == *"mktemp falhou"* ]] || show
}

# O stdin do gate (no pre-push, a lista de refs) não chega aos testes.
case_stdin() {
  new_repo
  fake_test a <<'EOF'
if read -r linha; then echo "leu: $linha"; exit 1; fi
EOF
  run_gate <<< 'texto do stdin do gate'
  step_is "teste scripts/a_test.sh" 0 || show
}

# Teste falso que fica rodando, com um filho e uma pasta sem escrita; <começo>
# vem antes do resto do corpo.
blocked_test() { # <nome> <começo>
  {
    printf '%s\n' "$2"
    cat <<'EOF'
sleep 60 & printf '%s\n' "$$" "$!" > "$marks/pids-$name"
mkdir "$TMPDIR/x"; : > "$TMPDIR/x/f"; chmod 500 "$TMPDIR/x"; : > "$marks/pronto-$name"; wait; sleep 60
EOF
  } | fake_test "$1"
}

# Sobe o gate em segundo plano, com o TMPDIR em SCRATCH e o stdout em <saída>.
# HUP, INT e TERM voltam ao padrão: ignorado por quem rodou este teste (com &
# sem job control, nohup), o sinal continuaria ignorado no gate, porque o bash
# não põe trap em sinal que já nasce ignorado.
start_gate() { # <saída>
  new_dir SCRATCH
  (cd "$REPO" && exec env --default-signal=HUP,INT,TERM "${GATE_ENV[@]}" TMPDIR="$SCRATCH" \
    bash scripts/gate.sh) > "$1" 2> "$MARKS/err" &
  GATE_PID=$!
}

# 0 se o processo está encerrado e ainda não foi recolhido pelo pai (estado Z
# no /proc). O que não dá para ler não é zumbi.
zombie() { # <pid>
  local stat=""
  { read -r stat < "/proc/$1/stat"; } 2> /dev/null
  [[ "${stat##*) }" == Z* ]]
}

# O gate acaba em até 15 s com o <código> e não deixa pasta nem processo dos
# testes falsos; o que sobrar é encerrado aqui, e o caso falha.
ends_clean() { # <rótulo> <código>
  local i pid bad=""
  for ((i = 0; i < 300; i++)); do
    kill -0 "$GATE_PID" 2> /dev/null || break
    sleep 0.05
  done
  if kill -0 "$GATE_PID" 2> /dev/null; then
    bad+=" gate ainda roda;"
    kill -KILL "$GATE_PID"
  fi
  STATUS=0
  wait "$GATE_PID" 2> /dev/null || STATUS=$?
  GATE_PID=""
  [[ "$STATUS" -eq "$2" ]] || bad+=" código $STATUS;"
  [[ -z "$(ls -A -- "$SCRATCH")" ]] || bad+=" sobrou pasta;"
  while read -r pid; do
    ! zombie "$pid" || continue
    kill -KILL "$pid" 2> /dev/null || continue
    bad+=" sobrou o processo $pid;"
  done < <(cat "$MARKS"/pids-*)
  chmod -R u+rwX -- "$SCRATCH"
  [[ -z "$bad" ]] || { echo "  $1:$bad"; return 1; }
}

# Os testes falsos não começaram: encerra o gate antes de falhar.
not_ready() { # <rótulo>
  kill -TERM "$GATE_PID" 2> /dev/null
  ends_clean "$1 (os testes não começaram)" 143
}

# <sinal> <código> <começo do corpo>: o gate interrompido com dois testes
# rodando sai com o código e não deixa nada.
interrupted() {
  new_repo
  fake_bin nproc 'echo 2'
  blocked_test a "$3"
  blocked_test b "$3"
  start_gate "$MARKS/out"
  if ! { wait_mark pronto-a && wait_mark pronto-b; }; then
    not_ready "$1"
    return 1
  fi
  kill "-$1" "$GATE_PID"
  ends_clean "$1" "$2"
}

# No TERM, a limpeza do próprio teste também roda.
case_interrompido() {
  interrupted TERM 143 "trap ': > \"\$marks/limpou-\$name\"' EXIT" || return 1
  [[ -e "$MARKS/limpou-a" && -e "$MARKS/limpou-b" ]] || { echo "  o teste não limpou"; return 1; }
  interrupted INT 130 '' && interrupted HUP 129 ''
}

# O gate sai por erro (set -e) no meio dos testes: quem lê o stdout dele fecha
# na linha do primeiro teste e, com o SIGPIPE ignorado, a escrita seguinte
# falha. O segundo teste ainda roda; só o EXIT o encerra.
case_erro_no_meio() {
  new_repo
  fake_bin nproc 'echo 2'
  GATE_ENV=(--ignore-signal=PIPE "${GATE_ENV[@]}")
  fake_test a <<< 'wait_for fechou && wait_for pronto-b'
  blocked_test b ''
  mkfifo "$MARKS/saida"
  {
    while read -r linha; do
      [[ "$linha" != "== teste scripts/a_test.sh" ]] || break
    done
    exec < /dev/null
    : > "$MARKS/fechou"
  } < "$MARKS/saida" &
  start_gate "$MARKS/saida"
  if ! { wait_mark fechou && wait_mark pronto-b; }; then
    not_ready "erro no meio"
    return 1
  fi
  ends_clean "erro no meio" 1
}

case_ignora_term() { interrupted TERM 143 "trap '' TERM"; }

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

# Processo encerrado que o pai ainda não recolheu (estado Z) não sobrou; um
# processo vivo sobrou. O pai do zumbi é um sleep, que nunca o recolhe.
case_zumbi() {
  local i parent live dead="" failed=""
  new_repo
  new_dir SCRATCH
  bash -c 'sleep 0.3 & echo $! > "$1"; exec sleep 30' _ "$MARKS/pids-z" &
  parent=$!
  sleep 30 &
  live=$!
  disown "$live"
  for ((i = 0; i < 100; i++)); do
    [[ ! -s "$MARKS/pids-z" ]] || dead="$(< "$MARKS/pids-z")"
    [[ -z "$dead" ]] || ! zombie "$dead" || break
    sleep 0.05
  done
  zombie "$dead" || failed+=" não há zumbi;"
  true &
  GATE_PID=$!
  ends_clean zumbi 0 > "$MARKS/saida" || failed+=" zumbi contou: $(< "$MARKS/saida")"
  echo "$live" > "$MARKS/pids-l"
  true &
  GATE_PID=$!
  ! ends_clean vivo 0 > "$MARKS/saida" || failed+=" vivo não contou;"
  [[ "$(< "$MARKS/saida")" == "  vivo: sobrou o processo $live;" ]] || failed+=" saída: $(< "$MARKS/saida")"
  kill "$parent" "$live" 2> /dev/null
  wait "$parent" 2> /dev/null
  [[ -z "$failed" ]] || { echo " $failed"; return 1; }
}

case_juntos; report "dois testes rodam ao mesmo tempo, cada um com o seu TMPDIR" $?
case_teto; report "nunca mais que o menor entre 6 e o nproc, sem as OMP_*" $?
case_nproc_falha; report "nproc que falha ou não devolve número roda um por vez" $?
case_ordem_e_saida; report "vaga aberta sobe o próximo; saída e resumo na ordem dos nomes, sem misturar" $?
case_codigos; report "códigos 1, 2 e 3 ficam em cada passo e no final" $?
case_sobra; report "sobra no TMPDIR dá 1 ao teste que saiu 0 e diz o nome" $?
case_sobra_ilegivel; report "TMPDIR que não dá para ver dá 2" $?
case_sem_codigo; report "teste morto por sinal ou sem código não vira 0" $?
case_mktemp_falha; report "mktemp que falha dá 2 sem rodar teste" $?
case_stdin; report "o stdin do gate não chega aos testes" $?
case_interrompido; report "TERM, INT e HUP encerram os testes e os filhos e apagam a pasta" $?
case_ignora_term; report "teste que ignora o TERM é encerrado" $?
case_erro_no_meio; report "gate que sai por erro no meio encerra os testes e apaga a pasta" $?
case_sem_biblioteca; report "sem scripts/gate/tests.sh dá 2" $?
case_sem_teste; report "nenhum teste rastreado dá 0" $?
case_zumbi; report "zumbi não é processo que sobrou; processo vivo é" $?
finish
