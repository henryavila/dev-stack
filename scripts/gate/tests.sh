#!/usr/bin/env bash
# Os scripts/*_test.sh do scripts/gate.sh ao mesmo tempo, com teto (ADR
# 0014). Biblioteca carregada pelo gate.sh por `source`; só define funções e
# variáveis. Do gate usa err.
#
# Uso: tests_start <arquivo...>; tests_result <índice> para cada arquivo, na
# ordem dada, a partir de 0; tests_cleanup no fim e no EXIT. Cada teste roda
# num grupo de processos próprio e grava em <pasta>/<índice>/: out, err, code
# e tmp/, o TMPDIR dele. O TMPDIR é próprio porque o golangci-lint trava
# $TMPDIR/golangci-lint.lock e sai 3 se outro a segura por 5 s: com um só, os
# testes que o rodam falhariam por rodarem juntos.
#
# Falha fechada: sem pasta, sem código gravado ou com código que não é número
# de 0 a 255, o resultado é 2. O que o teste deixa no TMPDIR dele é achado: o
# teste que saiu 0 passa a dar 1 (2 se o TMPDIR não dá para ver).

TESTS_MAX=6
# Décimos de segundo entre o TERM e o KILL dos testes que ainda rodam.
TESTS_GRACE=30
tests_dir=""
tests_limit=1
tests_next=0
tests_files=()
tests_pids=()

# Teto de testes ao mesmo tempo: o menor entre TESTS_MAX e o nproc; nproc que
# falha ou não devolve número dá 1. O nproc obedece às variáveis OMP_*, que
# deixariam o ambiente mudar o teto.
tests_set_limit() {
  local n
  tests_limit=1
  n="$(env -u OMP_NUM_THREADS -u OMP_THREAD_LIMIT nproc 2> /dev/null)" || return 0
  [[ "$n" =~ ^[1-9][0-9]*$ ]] || return 0
  if [[ ${#n} -gt 3 || "$n" -gt "$TESTS_MAX" ]]; then
    n=$TESTS_MAX
  fi
  tests_limit=$n
}

# Roda um teste e grava o código dele. Se este processo morre antes, o código
# fica sem gravar e o resultado é 2.
tests_run_one() { # <pasta do teste> <arquivo>
  local status=0
  TMPDIR="$1/tmp" bash "$2" || status=$?
  printf '%d\n' "$status" > "$1/code"
}

# Sobe os próximos testes até o teto. O set -m dá a cada um o próprio grupo
# de processos, para o tests_cleanup encerrar também os filhos dele.
tests_fill() {
  local running d
  running="$(jobs -rp)"
  local -a pids=()
  [[ -z "$running" ]] || mapfile -t pids <<< "$running"
  local n=${#pids[@]}
  while [[ "$n" -lt "$tests_limit" && "$tests_next" -lt ${#tests_files[@]} ]]; do
    d="$tests_dir/$tests_next"
    tests_pids[tests_next]=""
    if mkdir -p -- "$d/tmp"; then
      set -m
      tests_run_one "$d" "${tests_files[$tests_next]}" < /dev/null > "$d/out" 2> "$d/err" &
      tests_pids[tests_next]=$!
      set +m
      n=$((n + 1))
    fi
    tests_next=$((tests_next + 1))
  done
}

# Prepara a pasta e sobe os primeiros testes. Sem teste, não faz nada.
tests_start() { # <arquivo...>
  tests_files=("$@")
  tests_pids=()
  tests_next=0
  [[ $# -gt 0 ]] || return 0
  trap 'tests_interrupted 129' HUP
  trap 'tests_interrupted 130' INT
  trap 'tests_interrupted 143' TERM
  tests_dir="$(mktemp -d)" || tests_dir=""
  if [[ -z "$tests_dir" ]]; then
    err "mktemp falhou; nenhum teste de scripts/ rodou"
    return 0
  fi
  tests_set_limit
  tests_fill
}

# Espera o teste acabar; a cada um que acaba, sobe o próximo da fila.
tests_wait() { # <índice>
  local running
  while :; do
    tests_fill
    running="$(jobs -rp)"
    if [[ "$1" -lt "$tests_next" ]]; then
      [[ -n "${tests_pids[$1]}" ]] || return 0
      [[ $'\n'"$running"$'\n' == *$'\n'"${tests_pids[$1]}"$'\n'* ]] || return 0
    fi
    # O código do teste vem do arquivo, não daqui.
    wait -n || true
  done
}

# Confere o que o teste deixou no TMPDIR dele: diz o nome do teste e até 5
# nomes, sem o conteúdo. 0 sem sobra, 1 com sobra e 2 se não deu para ver.
# escolha do executor: TMPDIR que o teste deixou ilegível é 2, não 1.
tests_leftovers() { # <índice>
  local d="$tests_dir/$1/tmp" list more=""
  local -a names=()
  [[ -e "$d" || -L "$d" ]] || return 0
  if [[ ! -r "$d" || ! -x "$d" ]]; then
    err "${tests_files[$1]} deixou o TMPDIR dele ilegível"
    return 2
  fi
  list="$(
    shopt -s nullglob dotglob
    for p in "$d"/*; do printf '%q\n' "${p##*/}"; done
  )"
  [[ -n "$list" ]] || return 0
  mapfile -t names <<< "$list"
  [[ ${#names[@]} -le 5 ]] || more=" (e mais $((${#names[@]} - 5)))"
  err "${tests_files[$1]} deixou no TMPDIR: ${names[*]:0:5}$more"
  return 1
}

# Espera o teste, repete o stdout e o stderr dele e devolve o código dele.
# shellcheck disable=SC2329 # chamada por run_step, pelo nome
tests_result() { # <índice>
  local d="$tests_dir/$1" code="" left=0
  [[ -n "$tests_dir" ]] || return 2
  tests_wait "$1"
  if ! cat -- "$d/out" || ! cat -- "$d/err" >&2; then
    err "não foi possível repetir a saída de ${tests_files[$1]}"
    return 2
  fi
  if [[ -f "$d/code" ]]; then
    code="$(< "$d/code")" || code=""
  fi
  if [[ ! "$code" =~ ^(0|[1-9][0-9]{0,2})$ || "$code" -gt 255 ]]; then
    err "${tests_files[$1]} acabou sem gravar o código; nada garante que verificou"
    return 2
  fi
  tests_leftovers "$1" || left=$?
  [[ "$code" -ne 0 ]] || code=$left
  return "$code"
}

# Espera os grupos dados sumirem, até <décimos de segundo>.
tests_gone() { # <décimos> <grupo...>
  local i g alive
  local limit=$1
  shift
  for ((i = 0; i <= limit; i++)); do
    alive=0
    for g in "$@"; do
      ! kill -0 -- "-$g" 2> /dev/null || alive=1
    done
    [[ "$alive" -eq 1 ]] || return 0
    sleep 0.1
  done
  return 1
}

# Encerra os testes que ainda rodam, com os filhos deles, e apaga a pasta. Só
# sinaliza os grupos que a tabela de jobs deste shell diz que ainda rodam. Um
# segundo sinal não interrompe a limpeza. Pode ser chamada mais de uma vez.
tests_cleanup() {
  local running g
  local -a groups=()
  trap '' HUP INT TERM
  running="$(jobs -rp)"
  if [[ -n "$running" ]]; then
    mapfile -t groups <<< "$running"
    for g in "${groups[@]}"; do
      kill -TERM -- "-$g" 2> /dev/null || true
    done
    if ! tests_gone "$TESTS_GRACE" "${groups[@]}"; then
      for g in "${groups[@]}"; do
        kill -KILL -- "-$g" 2> /dev/null || true
      done
      tests_gone "$TESTS_GRACE" "${groups[@]}" || err "sobrou processo de teste depois do KILL"
    fi
  fi
  if [[ -n "$tests_dir" ]]; then
    # Teste morto no meio pode deixar pasta sem permissão de escrita.
    chmod -R u+rwX -- "$tests_dir" 2> /dev/null || true
    rm -rf -- "$tests_dir" || err "não foi possível apagar $tests_dir"
    tests_dir=""
  fi
  trap - HUP INT TERM
}

# shellcheck disable=SC2329 # chamada pelos traps do tests_start
tests_interrupted() { # <código>
  tests_cleanup
  err "interrompido; os testes de scripts/ foram encerrados"
  exit "$1"
}
