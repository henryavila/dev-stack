#!/usr/bin/env bash
# Medidas B8–B11 e W3, W4a e W4 do experimento D04. Biblioteca carregada por
# source pelo bwrap-probe.sh, que define BW, FIX, sb, cmdline, show e res.
# Não roda sozinha.

b8() {
  local med
  step "B8: custo da sonda 'bwrap usável' (mediana de 20)"
  cmdline bwrap "${BW[@]}" true
  if med=$(median_ms 20 sb true); then
    res B8 info "mediana de 20 execuções: $med ms"
  else
    res B8 nao-medido "bwrap <opções> true falhou durante a medida"
  fi
}

b9() {
  local help ver o missing="" opts=()
  local -A seen=()
  step "B9: versão do bwrap e opções usadas"
  ver=$(bwrap --version 2>&1) || ver="ilegível"
  help=$(bwrap --help 2>&1)
  for o in "${BW[@]}" --die-with-parent --unshare-pid --new-session; do
    [[ "$o" == --* ]] || continue
    [ -z "${seen[$o]:-}" ] || continue
    seen[$o]=1
    opts+=("$o")
    [[ "$help" == *"$o "* || "$help" == *"$o"$'\n'* ]] || missing+=" $o"
  done
  say "$ver; opções conferidas: ${opts[*]}"
  if [ -n "$missing" ]; then
    res B9 falhou "$ver; ausentes no --help:$missing"
  else
    res B9 info "$ver; todas as opções existem no --help"
  fi
}

# Pid de um "sleep <n>" vivo, procurado em /proc (sem depender do procps).
find_sleep() { # <n>
  local p c
  for p in /proc/[0-9]*; do
    c=$(tr '\0' ' ' 2> /dev/null < "$p/cmdline") || continue
    if [ "$c" = "sleep $1 " ]; then
      printf '%s' "${p#/proc/}"
      return 0
    fi
  done
  return 1
}

# Espera o pid acabar por até <s> segundos; depois o mata. Nunca trava.
wait_upto() { # <pid> <s>
  local _i
  for ((_i = 0; _i < $2 * 10; _i++)); do
    kill -0 "$1" 2> /dev/null || break
    sleep 0.1
  done
  kill -KILL "$1" 2> /dev/null
  wait "$1" 2> /dev/null
}

# Deixa um sleep em segundo plano, com a saída do bwrap num pipe (como um
# chamador que lê a saída), e mede em até 5 s: o bwrap voltou? O pipe fechou?
# O sleep vive depois? No fim, mata o que sobrou; o timeout limita o bwrap.
b10_case() { # <n> <opções extras...>
  local n=$1 cp back=não closed=não pid alive=não rcf=$D04_WORK/b10-$1
  shift
  {
    timeout -s KILL 15 bwrap "${BW[@]}" "$@" sh -c "nohup sleep $n > /dev/null 2>&1 &"
    echo $? > "$rcf"
  } 2>&1 | cat > /dev/null &
  cp=$!
  for _ in $(seq 50); do
    if ! kill -0 "$cp" 2> /dev/null; then
      closed=sim
      break
    fi
    sleep 0.1
  done
  [ ! -e "$rcf" ] || back=sim
  if pid=$(find_sleep "$n"); then
    alive=sim
    kill "$pid" 2> /dev/null
  fi
  wait_upto "$cp" 5
  say "extras [$*]: bwrap voltou=$back; pipe fechou=$closed; filho vivo=$alive"
  B10_SUM+="[${*:-nenhuma}] bwrap voltou=$back, pipe fechou=$closed, filho vivo=$alive; "
}

b10() {
  B10_SUM=""
  step "B10: processo em segundo plano sobrevive ao fim da sandbox?"
  b10_case 3601
  b10_case 3602 --die-with-parent
  b10_case 3603 --unshare-pid
  b10_case 3604 --die-with-parent --unshare-pid
  res B10 info "sobreviveu: $B10_SUM"
}

# Roda o comando num pty novo (script), para nunca tocar o terminal de quem
# chamou, e devolve a linha "tiocsti: ..." em OUT.
in_pty() { # <comando...>
  local c line all
  c=$(printf '%q ' "$@")
  cap timeout -s KILL 20 script -qec "$c" /dev/null < /dev/null
  all=${OUT//$'\r'/}
  OUT="sem resposta (código $RC)"
  while IFS= read -r line; do
    if [[ "$line" == tiocsti:* ]]; then
      OUT=$line
      break
    fi
  done <<< "$all"
}

b11() {
  local legacy fora dentro novo
  step "B11: TIOCSTI no terminal de quem chamou"
  legacy=$(cat /proc/sys/dev/tty/legacy_tiocsti 2> /dev/null) || legacy=ausente
  say "dev.tty.legacy_tiocsti = $legacy"
  in_pty python3 "$FIX" tiocsti
  fora=$OUT
  cmdline script -qec "bwrap <opções> python3 fixture.py tiocsti" /dev/null
  in_pty bwrap "${BW[@]}" python3 "$FIX" tiocsti
  dentro=$OUT
  in_pty bwrap "${BW[@]}" --new-session python3 "$FIX" tiocsti
  novo=$OUT
  say "fora: $fora"
  say "dentro: $dentro"
  say "dentro com --new-session: $novo"
  res B11 info "legacy_tiocsti=$legacy; fora: $fora; dentro: $dentro; --new-session: $novo"
}

# Rastros do interop do WSL de dentro da sandbox (sem chamar .exe).
w4a() {
  local run_wsl env_in binfmt
  step "W4a: rastros do interop do WSL de dentro"
  if [ ! -e /run/WSL ] && [ -z "${WSL_INTEROP:-}" ]; then
    res W4a nao-medido "sem /run/WSL nem WSL_INTEROP: não é WSL com interop"
    return 0
  fi
  cap sb test -e /run/WSL
  run_wsl=$([ "$RC" -eq 0 ] && echo existe || echo some)
  cap sb sh -c 'test -n "${WSL_INTEROP:-}"'
  env_in=$([ "$RC" -eq 0 ] && echo presente || echo ausente)
  cap sb test -e /proc/sys/fs/binfmt_misc/WSLInterop
  binfmt=$([ "$RC" -eq 0 ] && echo registrado || echo ausente)
  res W4a info "de dentro: /run/WSL $run_wsl; WSL_INTEROP $env_in; binfmt WSLInterop $binfmt"
}

# W3: a pasta de rascunho no disco do Windows fica só leitura de dentro.
w3() { # <pasta vazia em /mnt/c>
  local d=$1 before after bad=""
  step "W3: /mnt/c só leitura de dentro"
  if [ ! -d "$d" ]; then
    res W3 nao-medido "a pasta de rascunho não existe"
    return 0
  fi
  # Controle: fora, escrever e apagar na pasta funciona.
  cap sh -c 'echo x > "$1/d04-w3-controle" && rm "$1/d04-w3-controle"' sh "$d"
  say "controle fora (escreve e apaga): código $RC"
  if [ "$RC" -ne 0 ]; then
    res W3 nao-medido "o controle fora não escreveu na pasta (código $RC)"
    return 0
  fi
  before=$(ls -A "$d")
  show sb sh -c 'echo x > "$1/d04-w3"' sh "$d"
  [ "$RC" -ne 0 ] || bad+=" escrita-passou"
  after=$(ls -A "$d")
  [ "$before" = "$after" ] || bad+=" pasta-mudou"
  if [ -n "$bad" ]; then
    res W3 falhou "$bad"
  else
    res W3 passou "a escrita falhou de dentro e a pasta continua igual"
  fi
}

# W4: SÓ O OPERADOR RODA (--w4). Chama um binário do Windows fora (controle)
# e de dentro da sandbox.
w4() {
  local exe=/mnt/c/Windows/System32/cmd.exe fora
  step "W4: binário do Windows de dentro da sandbox (operador)"
  if [ ! -x "$exe" ]; then
    res W4 nao-medido "cmd.exe não encontrado em /mnt/c"
    return 0
  fi
  cap timeout 30 "$exe" /c echo d04-fora
  fora=$RC
  say "controle fora: código $fora; marca: $([[ "$OUT" == *d04-fora* ]] && echo sim || echo não)"
  if [ "$fora" -ne 0 ] || [[ "$OUT" != *d04-fora* ]]; then
    res W4 nao-medido "o controle fora não rodou o .exe (código $fora): o interop está desligado?"
    return 0
  fi
  show sb timeout 30 "$exe" /c echo d04-dentro
  if [ "$RC" -ne 0 ] && [[ "$OUT" != *d04-dentro* ]]; then
    res W4 passou "fora saiu $fora; de dentro o .exe não rodou (código $RC)"
  else
    res W4 falhou "o .exe rodou de dentro da sandbox (código $RC)"
  fi
}
