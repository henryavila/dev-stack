#!/usr/bin/env bash
# Biblioteca do experimento D04, carregada por source pelos scripts da pasta.
# Não roda sozinha.
#
# Formato da saída, que o relatório cita:
#   RESULTADO|<id>|<host>|<passou|falhou|nao-medido|info>|<detalhe>
#   $ <comando>         linha de comando medida, com rótulos no lugar de
#                       caminhos e nomes da máquina
#   | <trecho>          até 6 linhas da saída, mascaradas
# O host vem de D04_HOST (rótulo neutro, por exemplo H1-26.04 ou H2).
#
# Os logs do Actions de um repositório público são públicos: nada aqui
# imprime nome de máquina, nome de usuário nem caminho do HOME.

D04_HOST="${D04_HOST:-sem-rotulo}"
OUT=""
RC=0
FAILS=0

# Troca HOME, usuário, nome da máquina e a pasta do experimento por rótulos.
mask() { # <texto>
  local s=$1 u h
  if [ -n "${D04_WORK:-}" ]; then
    s=${s//"$D04_WORK"/<trabalho>}
  fi
  if [ -n "${D04_DIR:-}" ]; then
    s=${s//"$D04_DIR"/<exp>}
  fi
  if [ -n "${HOME:-}" ] && [ "$HOME" != / ]; then
    s=${s//"$HOME"/<home>}
  fi
  u=$(id -un 2> /dev/null) || u=""
  if [ -n "$u" ] && [ "$u" != root ] && [ "$u" != dstest ]; then
    s=${s//"$u"/<usuario>}
  fi
  # Sob sudo, o usuário de quem chamou vem em SUDO_USER.
  u=${SUDO_USER:-}
  if [ -n "$u" ] && [ "$u" != root ] && [ "$u" != dstest ]; then
    s=${s//"$u"/<usuario>}
  fi
  h=$(uname -n 2> /dev/null) || h=""
  if [ -n "$h" ]; then
    s=${s//"$h"/<maquina>}
  fi
  printf '%s' "$s"
}

# Linha de texto livre, mascarada.
say() { printf '    %s\n' "$(mask "$*")"; }

# Passa o stderr do script pela máscara (sudo, useradd, systemctl...).
mask_stderr() {
  exec 2> >(while IFS= read -r l; do printf '%s\n' "$(mask "$l")"; done >&2)
}

# Trava da distro descartável: no WSL, sem o marcador /etc/d04-descartavel,
# sai 2 antes de mexer em qualquer coisa. O marcador existe porque o sudo
# apaga o WSL_DISTRO_NAME. Fora do WSL (container, runner) não age.
guard_wsl() {
  local r
  r=$(cat /proc/sys/kernel/osrelease 2> /dev/null) || r=""
  if [[ "${r,,}" == *microsoft* ]] && [ ! -e /etc/d04-descartavel ]; then
    echo "WSL sem /etc/d04-descartavel: este script só roda na distro descartável do D04" >&2
    exit 2
  fi
}

step() { printf '\n== %s [%s]\n' "$*" "$D04_HOST"; }

# Registra o resultado de uma medida. "falhou" conta para o código de saída.
res() { # <id> <passou|falhou|nao-medido|info> <detalhe>
  printf 'RESULTADO|%s|%s|%s|%s\n' "$1" "$D04_HOST" "$2" "$(mask "$3")"
  if [ "$2" = falhou ]; then
    FAILS=$((FAILS + 1))
  fi
}

# Mostra a linha de comando medida. "sb" é o bwrap com a linha medida.
cmdline() { # <palavras...>
  local s="$*"
  if [[ "$s" == "sb "* ]]; then
    s="bwrap <opções> ${s#sb }"
  fi
  printf '    $ %s\n' "$(mask "$s")"
}

# Trecho curto de evidência: até 6 linhas de até 160 colunas.
ev() { # <texto>
  local line n=0
  [ -n "$1" ] || return 0
  while IFS= read -r line; do
    n=$((n + 1))
    if [ "$n" -gt 6 ]; then
      printf '    | (...)\n'
      break
    fi
    printf '    | %s\n' "$(mask "${line:0:160}")"
  done <<< "$1"
}

# Roda o comando, guarda stdout e stderr juntos em OUT e o código em RC.
cap() { # <comando...>
  OUT=$("$@" 2>&1)
  RC=$?
}

# Roda, mostra a linha, o código e o trecho.
show() { # <comando...>
  cmdline "$@"
  cap "$@"
  printf '    código: %s\n' "$RC"
  ev "$OUT"
}

# Verdadeiro se a lista separada por vírgula contém o id.
in_list() { # <lista> <id>
  case ",$1," in
    *",$2,"*) return 0 ;;
  esac
  return 1
}

# Mediana em ms de N execuções do comando (o comando não pode falhar).
median_ms() { # <n> <comando...>
  local n=$1 i t0 t1
  local -a ms=()
  shift
  for ((i = 0; i < n; i++)); do
    t0=$(date +%s%N)
    "$@" > /dev/null 2>&1 || return 1
    t1=$(date +%s%N)
    ms+=($(((t1 - t0) / 1000)))
  done
  mapfile -t ms < <(printf '%s\n' "${ms[@]}" | sort -n)
  printf '%d.%03d' $((ms[n / 2] / 1000)) $((ms[n / 2] % 1000))
}

# Código final: 0 sem falha, 1 com alguma falha.
finish() {
  printf '\nfalhas: %d [%s]\n' "$FAILS" "$D04_HOST"
  [ "$FAILS" -eq 0 ]
}
