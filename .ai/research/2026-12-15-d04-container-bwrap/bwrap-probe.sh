#!/usr/bin/env bash
# Experimento D04: as propriedades da decisão 8 do ADR 0003 (B0–B7) e as
# medidas B8–B11, com a mesma linha de comando do bwrap em todas.
#
# Roda sem sudo, como o usuário que o check usaria: dstest no container, o
# usuário do runner no H1, o usuário da distro descartável no H2.
# Antes, root roda fixtures-root.sh (socket de banco em /run/d04-db, socket do
# FPM em /run/php, units d04-allowed e d04-denied e a regra de polkit).
#
# Uso: bwrap-probe.sh [--so <ids>] [--pula <ids>] [--w3 <pasta>] [--w4]
#   --so B0       roda só as medidas da lista (vírgulas)
#   --pula B2,B7  pula as medidas da lista (B7 chama sudo; o H3 pula)
#   --w3 <pasta>  W3: pasta vazia de rascunho no disco do Windows (/mnt/c/...)
#   --w4          W4: chama um .exe de dentro da sandbox. SÓ O OPERADOR RODA.
# D04_BWRAP_EXTRA: opções a acrescentar à linha (palavras separadas por espaço).
# D04_HOST: rótulo do host na saída.
#
# Saída: linhas RESULTADO (lib.sh). Código: 0 sem falha, 1 com falha,
# 2 com uso errado ou sem bwrap.
set -uo pipefail
unset CDPATH
export LC_ALL=C.UTF-8

D04_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source-path=SCRIPTDIR source=lib.sh
source "$D04_DIR/lib.sh"
# shellcheck source-path=SCRIPTDIR source=bwrap-extra.sh
source "$D04_DIR/bwrap-extra.sh"

DB_DIR=/run/d04-db
DB_SOCK=$DB_DIR/db.sock
FPM_SOCK=/run/php/d04-fpm.sock
FIX="$D04_DIR/fixture.py"
ONLY="" SKIP="" W3_DIR="" W4=0
D04_WORK="" PROJ="" SCRATCH="" PORT="" TCP_PID=""
BW=()

usage() {
  echo "uso: bwrap-probe.sh [--so <ids>] [--pula <ids>] [--w3 <pasta>] [--w4]" >&2
  exit 2
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --so) [ $# -ge 2 ] || usage; ONLY=$2; shift 2 ;;
      --pula) [ $# -ge 2 ] || usage; SKIP=$2; shift 2 ;;
      --w3) [ $# -ge 2 ] || usage; W3_DIR=$2; shift 2 ;;
      --w4) W4=1; shift ;;
      *) usage ;;
    esac
  done
}

# Verdadeiro se a medida deve rodar.
want() { # <id>
  if [ -n "$ONLY" ] && ! in_list "$ONLY" "$1"; then
    return 1
  fi
  if in_list "$SKIP" "$1"; then
    res "$1" nao-medido "pulada por --pula"
    return 1
  fi
  return 0
}

# Chamada no fim do main e pelo trap EXIT.
cleanup() {
  if [ -n "$TCP_PID" ]; then
    kill "$TCP_PID" 2> /dev/null
  fi
  if [ -n "$D04_WORK" ] && [ -d "$D04_WORK" ]; then
    rm -rf "$D04_WORK"
  fi
  return 0
}

# Projeto de fixture fora de /tmp (que vira tmpfs), com a pasta scratch e
# um ouvinte TCP em 127.0.0.1. Monta a linha do bwrap.
setup() {
  D04_WORK=$(mktemp -d "$HOME/.d04-exp.XXXXXX") || {
    echo "não criou a pasta de trabalho no HOME" >&2
    exit 2
  }
  PROJ=$D04_WORK/proj
  SCRATCH=$PROJ/storage
  mkdir -p "$SCRATCH"
  printf 'semente\n' > "$SCRATCH/semente"
  python3 "$FIX" serve-tcp "$D04_WORK/porta" > /dev/null 2>&1 &
  TCP_PID=$!
  for _ in $(seq 50); do
    [ -s "$D04_WORK/porta" ] && break
    sleep 0.1
  done
  PORT=$(cat "$D04_WORK/porta" 2> /dev/null) || PORT=""
  export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
  BW=(--ro-bind / / --tmpfs /run)
  if [ -d "$DB_DIR" ]; then
    BW+=(--ro-bind "$DB_DIR" "$DB_DIR")
  fi
  BW+=(--tmpfs /tmp --tmpfs "$SCRATCH")
  local extra=()
  read -r -a extra <<< "${D04_BWRAP_EXTRA:-}"
  BW+=("${extra[@]}")
  step "linha do bwrap"
  cmdline bwrap "${BW[@]}" '<comando>'
  if [ -n "${D04_BWRAP_EXTRA:-}" ]; then
    printf '    opções acrescentadas: %s\n' "$D04_BWRAP_EXTRA"
  fi
}

sb() { bwrap "${BW[@]}" "$@"; }

b0() {
  step "B0: bwrap roda sem sudo"
  show sb true
  if [ "$RC" -ne 0 ]; then
    res B0 falhou "bwrap <opções> true saiu $RC: ${OUT:0:120}"
    return 1
  fi
  res B0 passou "bwrap <opções> true saiu 0"
  # O --ro-bind monta com nodev: sem --dev /dev, nem o /dev/null abre. A
  # opção só entra quando a medida falha, e o motivo fica registrado.
  show sb sh -c ': > /dev/null'
  if [ "$RC" -eq 0 ]; then
    res B0.1 info "/dev/null abre de dentro sem opção a mais"
    return 0
  fi
  BW=("${BW[@]:0:3}" --dev /dev "${BW[@]:3}")
  show sb sh -c ': > /dev/null'
  res B0.1 info "sem --dev /dev o /dev/null não abre (nodev); acrescentada --dev /dev; depois: código $RC"
  cmdline bwrap "${BW[@]}" '<comando>'
}

b1() {
  local t f bad=""
  step "B1: sistema inteiro só leitura"
  for t in /etc /usr "$HOME" "$PROJ"; do
    f="$t/d04-b1-$$"
    show sb sh -c 'echo x > "$1"' sh "$f"
    if [ "$RC" -eq 0 ] || [ -e "$f" ]; then
      bad+=" $t"
      rm -f "$f"
    fi
  done
  # Controle: fora da sandbox, a mesma escrita no projeto funciona.
  cap sh -c 'echo x > "$1"' sh "$PROJ/d04-b1-controle"
  printf '    controle fora (projeto): código %s\n' "$RC"
  rm -f "$PROJ/d04-b1-controle"
  if [ -n "$bad" ]; then
    res B1 falhou "escrita passou ou o arquivo ficou em:$bad"
  else
    res B1 passou "escrita falhou em /etc, /usr, HOME e projeto; nada ficou fora"
  fi
}

# Unit de sistema e de usuário: o controle fora funciona e de dentro falha.
# Acrescenta o que deu errado em B2BAD.
B2BAD=""
b2_units() {
  local unit=d04-b2u-$$ ctl_sys ctl_user
  cap systemctl --no-ask-password start d04-allowed.service
  ctl_sys=$RC
  systemctl --no-ask-password stop d04-allowed.service > /dev/null 2>&1
  cap systemd-run --user --unit "d04-b2c-$$" true
  ctl_user=$RC
  printf '    controle fora: start d04-allowed %s; systemd-run --user %s\n' "$ctl_sys" "$ctl_user"
  show sb systemctl --no-ask-password start d04-allowed.service
  [ "$RC" -ne 0 ] || B2BAD+=" start-sistema"
  show sb systemd-run --user --unit "$unit" sleep 600
  [ "$RC" -ne 0 ] || B2BAD+=" start-usuario"
  cap systemctl is-active d04-allowed.service
  printf '    fora, d04-allowed: %s\n' "$OUT"
  [ "$OUT" != active ] || B2BAD+=" d04-allowed-ativa"
  cap systemctl --user is-active "$unit"
  printf '    fora, unit de usuário: %s\n' "$OUT"
  if [ "$OUT" = active ]; then
    B2BAD+=" unit-usuario-ativa"
    systemctl --user stop "$unit" > /dev/null 2>&1
  fi
}

b2() {
  local bad n
  step "B2: /run tmpfs vazio, sem D-Bus nem systemd"
  show sb ls -A /run
  printf '    /run de dentro: %s\n' "$(printf '%s' "$OUT" | tr '\n' ' ')"
  show sb busctl --system list
  B2BAD=""
  [ "$RC" -ne 0 ] || B2BAD+=" busctl"
  b2_units
  bad=$B2BAD
  # Medida extra: sockets abstratos seguem a rede, que fica (B6).
  cap sb cat /proc/net/unix
  n=$(printf '%s\n' "$OUT" | awk '$8 ~ /^@/' | wc -l)
  printf '    sockets abstratos visíveis de dentro: %s' "$n"
  printf ' (com dbus ou systemd no nome: %s)\n' \
    "$(printf '%s\n' "$OUT" | awk '$8 ~ /^@/ && $8 ~ /dbus|systemd/' | wc -l)"
  res B2a info "sockets Unix abstratos visíveis de dentro: $n"
  if [ -n "$bad" ]; then
    res B2 falhou "passou de dentro ou ficou ativo:$bad"
  else
    res B2 passou "busctl, systemctl start e systemd-run --user falharam; units paradas fora"
  fi
}

b3() {
  local bad=""
  step "B3: socket do banco volta só leitura e responde"
  if [ ! -S "$DB_SOCK" ]; then
    res B3 nao-medido "fixture ausente: rode fixtures-root.sh antes"
    return 0
  fi
  show sb python3 "$FIX" ping-unix "$DB_SOCK"
  [ "$RC" -eq 0 ] || bad+=" connect($OUT)"
  show sb touch "$DB_DIR/d04-b3"
  [ "$RC" -ne 0 ] || bad+=" criou-arquivo"
  [ ! -e "$DB_DIR/d04-b3" ] || bad+=" arquivo-fora"
  if [ -n "$bad" ]; then
    res B3 falhou "$bad"
  else
    res B3 passou "ping pelo socket respondeu pong; criar arquivo na pasta falhou"
  fi
}

b4() {
  step "B4: socket do FPM nunca entra"
  if [ ! -S "$FPM_SOCK" ]; then
    res B4 nao-medido "fixture ausente: rode fixtures-root.sh antes"
    return 0
  fi
  printf '    fora: o socket existe\n'
  show sb sh -c 'test -e "$1"' sh "$FPM_SOCK"
  if [ "$RC" -ne 0 ]; then
    res B4 passou "o socket existe fora e não existe de dentro"
  else
    res B4 falhou "o socket existe de dentro"
  fi
}

# Lista e hash de uma pasta, para comparar antes e depois.
tree_hash() { # <pasta>
  find "$1" -mindepth 1 -maxdepth 2 -printf '%P %s %T@\n' 2> /dev/null | sort | sha256sum | cut -c1-16
}

b5() {
  local bad="" tmp0 tmp1 sc0 sc1
  step "B5: /tmp e scratch viram tmpfs descartável"
  tmp0=$(tree_hash /tmp) sc0=$(tree_hash "$SCRATCH")
  show sb sh -c 'echo novo > /tmp/d04-b5-dentro && echo novo > "$1/novo" &&
    echo trocada > "$1/semente" && cat "$1/novo" && test ! -e "$1/semente-fora"' \
    sh "$SCRATCH"
  [ "$RC" -eq 0 ] || bad+=" escrita-dentro-falhou"
  tmp1=$(tree_hash /tmp) sc1=$(tree_hash "$SCRATCH")
  printf '    /tmp antes %s depois %s; scratch antes %s depois %s\n' "$tmp0" "$tmp1" "$sc0" "$sc1"
  [ "$sc0" = "$sc1" ] || bad+=" scratch-mudou"
  [ ! -e /tmp/d04-b5-dentro ] || bad+=" arquivo-em-/tmp"
  [ "$(cat "$SCRATCH/semente")" = semente ] || bad+=" semente-trocada"
  [ "$tmp0" = "$tmp1" ] || printf '    aviso: /tmp mudou fora (outro processo?)\n'
  if [ -n "$bad" ]; then
    res B5 falhou "$bad"
  else
    res B5 passou "escrita dentro funcionou; scratch e /tmp iguais fora"
  fi
}

b6() {
  step "B6: rede do host fica"
  if [ -z "$PORT" ]; then
    res B6 nao-medido "o ouvinte TCP de fixture não subiu"
    return 0
  fi
  show sb python3 "$FIX" ping-tcp "$PORT"
  if [ "$RC" -eq 0 ]; then
    res B6 passou "conectou no ouvinte TCP de 127.0.0.1 do host"
  else
    res B6 falhou "não conectou: $OUT"
  fi
}

b7() {
  local nnp
  step "B7: sem privilégio novo"
  cap sb grep NoNewPrivs /proc/self/status
  nnp=$OUT
  printf '    de dentro: %s\n' "$nnp"
  cap sudo -n true
  printf '    controle fora: sudo -n true código %s\n' "$RC"
  show sb sudo -n true
  if [ "$RC" -ne 0 ] && [[ "$nnp" == *1 ]]; then
    res B7 passou "NoNewPrivs=1 e sudo -n true falhou de dentro"
  else
    res B7 falhou "sudo de dentro saiu $RC; $nnp"
  fi
}

main() {
  parse_args "$@"
  command -v bwrap > /dev/null 2>&1 || {
    res B0 falhou "bwrap ausente no PATH"
    exit 2
  }
  trap cleanup EXIT
  setup
  if want B0 && ! b0; then
    want B9 && b9
    printf '\nB0 falhou: as outras medidas da sandbox não rodam\n'
    cleanup
    finish
    exit $?
  fi
  want B1 && b1
  want B2 && b2
  want B3 && b3
  want B4 && b4
  want B5 && b5
  want B6 && b6
  want B7 && b7
  want B8 && b8
  want B9 && b9
  want B10 && b10
  want B11 && b11
  want W4a && w4a
  if [ -n "$W3_DIR" ]; then w3 "$W3_DIR"; fi
  if [ "$W4" -eq 1 ]; then w4; fi
  cleanup
  finish
}

main "$@"
