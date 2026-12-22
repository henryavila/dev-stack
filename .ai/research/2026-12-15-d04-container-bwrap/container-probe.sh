#!/usr/bin/env bash
# Experimento D04: o container do e2e Linux (ADR 0012) e o bwrap dentro dele.
# Roda SÓ no runner do GitHub (H1, H1b), nunca no computador do operador.
#
#   1. baixa ubuntu:26.04 e fixa o digest lido na hora;
#   2. constrói a imagem com systemd, dbus, polkitd, bubblewrap, python3
#      (servidores de socket de fixture) e sudo (para o C5 ter o que negar);
#   3. escada de opções: começa sem nada além de cgroupns próprio e tmpfs e
#      acrescenta uma opção por vez; em cada degrau mede o C1 (systemd chega a
#      running ou degraded) e o B0 (bwrap como dstest). Para no primeiro
#      degrau em que os dois passam;
#   4. com as opções desse degrau, mede C1–C8 e B0–B11 como dstest;
#   5. com --c9, constrói a imagem de novo, sem cache, e compara (C9).
#
# Docker: os degraus S9 e S10 são só diagnóstico (run 2: S1–S8 não sobem o
# systemd). S9 abre tudo menos o --privileged, com a árvore de cgroup do host
# (C3 falha por construção); S10 é o --privileged (C2 falha por construção).
# Servem para dizer o que o Docker precisa, não são candidatos.
#
# Uso: container-probe.sh <docker|podman> [--c9]
# D04_SETS: lista de degraus a tentar (por exemplo "S1,S2"); padrão: todos.
# Código: 0 sem falha; 1 com falha; 2 com uso errado ou runtime ausente.
# pull, build e exec têm timeout; o workflow também limita cada passo.
set -uo pipefail
unset CDPATH
export LC_ALL=C.UTF-8

D04_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source-path=SCRIPTDIR source=lib.sh
source "$D04_DIR/lib.sh"
# shellcheck source-path=SCRIPTDIR source=container-checks.sh
source "$D04_DIR/container-checks.sh"

RT="" C9=0 CHOSEN="" BASE="" TAG=d04-exp:a NAME="" WORK="" UID_T="" C1_STATE="" C1_SECS=""
REF=docker.io/library/ubuntu:26.04
PKGS="systemd dbus polkitd bubblewrap python3 sudo"
UENV=()
declare -A SETS=()
ORDER=()

usage() {
  echo "uso: container-probe.sh <docker|podman> [--c9]" >&2
  exit 2
}

# Degraus da escada, do mínimo ao mais aberto. Toda opção além do S1/P1 é um
# achado para o operador.
define_sets() {
  local base cg=(-v /sys/fs/cgroup:/sys/fs/cgroup:rw)
  local sc=(--security-opt seccomp=unconfined) aa=(--security-opt apparmor=unconfined)
  if [ "$RT" = docker ]; then
    base="--cgroupns=private --tmpfs /run --tmpfs /run/lock --tmpfs /tmp"
    SETS[S1]="$base"
    SETS[S2]="$base ${sc[*]}"
    SETS[S3]="$base ${aa[*]}"
    SETS[S4]="$base ${sc[*]} ${aa[*]}"
    SETS[S5]="$base ${cg[*]}"
    SETS[S6]="$base ${cg[*]} ${sc[*]}"
    SETS[S7]="$base ${cg[*]} ${aa[*]}"
    SETS[S8]="$base ${cg[*]} ${sc[*]} ${aa[*]}"
    SETS[S9]="--cgroupns=host --tmpfs /run --tmpfs /run/lock --tmpfs /tmp ${cg[*]} ${sc[*]} ${aa[*]}"
    SETS[S10]="$base --privileged"
    ORDER=(S1 S2 S3 S4 S5 S6 S7 S8 S9 S10)
  else
    # Podman: com o systemd como comando, o modo systemd padrão já monta
    # tmpfs em /run e /tmp e o cgroup gravável; o degrau não os repete.
    base="--cgroupns=private"
    SETS[P1]="$base"
    SETS[P2]="$base ${sc[*]}"
    SETS[P3]="$base ${aa[*]}"
    SETS[P4]="$base ${sc[*]} ${aa[*]}"
    ORDER=(P1 P2 P3 P4)
  fi
}

# Chamada no fim do main e pelo trap EXIT.
cleanup() {
  if [ -n "$NAME" ]; then
    "$RT" rm -f "$NAME" > /dev/null 2>&1
  fi
  if [ -n "$WORK" ] && [ -d "$WORK" ]; then
    rm -rf "$WORK"
  fi
  return 0
}

pull_digest() {
  local d
  step "C0: imagem base"
  show timeout 900 "$RT" pull "$REF"
  d=$("$RT" image inspect --format '{{index .RepoDigests 0}}' "$REF" 2> /dev/null) || d=""
  if [[ "$d" != *@sha256:* ]]; then
    res C0 falhou "digest de ubuntu:26.04 ilegível: $d"
    return 1
  fi
  BASE="docker.io/library/ubuntu@${d#*@}"
  res C0 info "ubuntu:26.04 fixada em ${d#*@}; runtime $("$RT" --version 2>&1)"
}

build() { # <tag> [--no-cache]
  local tag=$1
  shift
  mkdir -p "$WORK/ctx"
  cat > "$WORK/ctx/Dockerfile" << EOF
FROM $BASE
ENV container=docker DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends $PKGS \\
 && apt-get clean && rm -rf /var/lib/apt/lists/* \\
 && (getent passwd polkitd | cut -d: -f3) > /etc/d04-polkitd-apt \\
 && (systemd-sysusers > /etc/d04-sysusers.log 2>&1 || true)
STOPSIGNAL SIGRTMIN+3
CMD ["/usr/lib/systemd/systemd"]
EOF
  cmdline "$RT" build "$@" -t "$tag" '<Dockerfile acima>'
  timeout 1800 "$RT" build "$@" -t "$tag" "$WORK/ctx" > "$WORK/build.log" 2>&1 || {
    ev "$(tail -n 6 "$WORK/build.log")"
    return 1
  }
}

# C0.3: o polkit.service sai com 217/USER no run 2. A imagem grava o uid do
# polkitd logo depois do apt, antes do systemd-sysusers, para separar
# "usuário ausente na imagem" de "o runtime não deixa trocar de usuário".
polkit_user() {
  local apt now
  apt=$("$RT" run --rm --entrypoint cat "$TAG" /etc/d04-polkitd-apt 2>&1)
  now=$("$RT" run --rm --entrypoint sh "$TAG" -c 'getent passwd polkitd | cut -d: -f3' 2>&1)
  res C0.3 info "uid do polkitd depois do apt: ${apt:-ausente}; depois do systemd-sysusers: ${now:-ausente}"
}

versions() { # <tag>
  "$RT" run --rm --entrypoint sh "$1" -c "grep ^PRETTY_NAME= /etc/os-release; dpkg-query -W $PKGS"
}

# Sobe o container com as opções do degrau e espera o systemd (C1): até
# 90 s, de 2 em 2 s. O systemctl falha com "Failed to connect to system scope
# bus" enquanto o systemd não criou o socket dele; isso não é estado final.
# Se o container para, o C1 diz o código de saída e mostra o fim do log.
start() { # <nome> <opções...>
  local t0
  NAME=$1
  shift
  C1_STATE="" C1_SECS=""
  "$RT" rm -f "$NAME" > /dev/null 2>&1
  cmdline "$RT" run -d -t --name "$NAME" "$@" "$TAG"
  cap "$RT" run -d -t --name "$NAME" "$@" "$TAG"
  if [ "$RC" -ne 0 ]; then
    C1_STATE="não subiu: ${OUT:0:120}"
    return 1
  fi
  t0=$(date +%s)
  wait_systemd "$t0"
  C1_SECS=$(($(date +%s) - t0))
  if [ "$C1_STATE" != running ] && [ "$C1_STATE" != degraded ]; then
    # Sem as cores e sem a linha OSC 3008 do systemd (ids de boot e máquina).
    ev "$("$RT" logs "$NAME" 2>&1 | tr -d '\r' |
      sed -e 's/\x1b\[[0-9;]*m//g' -e '/\x1b\]3008;/d' | tail -n 6)"
    return 1
  fi
}

wait_systemd() { # <início>
  local up
  C1_STATE="sem estado"
  while [ $(($(date +%s) - $1)) -lt 90 ]; do
    up=$("$RT" inspect --format '{{.State.Running}}' "$NAME" 2>&1)
    if [ "$up" != true ]; then
      C1_STATE="o container parou: $("$RT" inspect --format \
        'código {{.State.ExitCode}}, OOMKilled={{.State.OOMKilled}}, erro: {{.State.Error}}' "$NAME" 2>&1)"
      return 0
    fi
    cap "$RT" exec "$NAME" systemctl is-system-running
    OUT=${OUT//$'\r'/}
    case "$OUT" in
      running | degraded | maintenance | stopping)
        C1_STATE=$OUT
        return 0
        ;;
      *) C1_STATE="em 90 s, o último estado foi: ${OUT:0:120}" ;;
    esac
    sleep 2
  done
}

# Copia a pasta do experimento e prepara as fixtures como root.
prep() {
  "$RT" exec "$NAME" mkdir -p /opt/d04 &&
    "$RT" cp "$D04_DIR/." "$NAME:/opt/d04" &&
    "$RT" exec "$NAME" chmod -R a+rX /opt/d04 || return 1
  "$RT" exec -e D04_HOST="$D04_HOST-container" "$NAME" bash /opt/d04/fixtures-root.sh
  UID_T=$("$RT" exec "$NAME" id -u dstest 2> /dev/null) || UID_T=""
  UENV=(-e HOME=/home/dstest -e "XDG_RUNTIME_DIR=/run/user/$UID_T"
    -e "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$UID_T/bus")
}

# Um degrau: C1 e B0. Devolve 0 se os dois passaram.
rung() { # <id>
  local id=$1 b0="não medido" ok=1
  local opts=()
  read -r -a opts <<< "${SETS[$id]}"
  step "escada $id: ${SETS[$id]}"
  if start "d04-$id" "${opts[@]}"; then
    prep > /dev/null 2>&1
    cap timeout 300 "$RT" exec -u dstest -w /home/dstest "${UENV[@]}" -e D04_HOST="$D04_HOST-$id" \
      "$NAME" bash /opt/d04/bwrap-probe.sh --so B0
    b0="código $RC"
    ev "$(printf '%s\n' "$OUT" | grep -E '^RESULTADO|código|^    \|')"
    [ "$RC" -eq 0 ] && ok=0
  fi
  res "ESCADA-$id" info "opções: ${SETS[$id]}; C1: $C1_STATE (${C1_SECS:-?} s); B0: $b0"
  "$RT" rm -f "$NAME" > /dev/null 2>&1
  NAME=""
  return "$ok"
}

ladder() {
  local id
  for id in "${ORDER[@]}"; do
    if [ -n "${D04_SETS:-}" ] && ! in_list "$D04_SETS" "$id"; then
      continue
    fi
    if rung "$id"; then
      CHOSEN=$id
      case "$id" in
        S9 | S10) res ESCADA info "primeiro degrau com C1 e B0: $id (só diagnóstico: fere o C2 ou o C3 por construção)" ;;
        *) res ESCADA info "primeiro degrau com C1 e B0: $id" ;;
      esac
      return 0
    fi
  done
  CHOSEN=${ORDER[0]}
  res ESCADA falhou "nenhum degrau passou C1 e B0; medidas completas com $CHOSEN"
}

full() {
  local opts=()
  read -r -a opts <<< "${SETS[$CHOSEN]}"
  step "medidas completas com $CHOSEN: ${SETS[$CHOSEN]}"
  start "d04-full" "${opts[@]}"
  c1
  if [ "$("$RT" inspect --format '{{.State.Running}}' "$NAME" 2>&1)" != true ]; then
    c2
    res C0.2 nao-medido "o container parou; C3–C8 e B0–B11 não medidos neste runtime"
    return 0
  fi
  if ! prep; then
    res C0.1 falhou "não copiou o experimento para o container"
    return 0
  fi
  c2
  c3
  c4
  c5
  c6
  c7
  c8
  step "bwrap no container como dstest"
  timeout 1200 "$RT" exec -t -u dstest -w /home/dstest "${UENV[@]}" -e D04_HOST="$D04_HOST-$CHOSEN" \
    "$NAME" bash /opt/d04/bwrap-probe.sh | tr -d '\r'
}

main() {
  [ $# -ge 1 ] || usage
  RT=$1
  [ "$RT" = docker ] || [ "$RT" = podman ] || usage
  [ "${2:-}" != --c9 ] || C9=1
  guard_wsl
  command -v "$RT" > /dev/null 2>&1 || {
    res C0 nao-medido "$RT ausente neste runner"
    exit 2
  }
  WORK=$(mktemp -d)
  trap cleanup EXIT
  mask_stderr
  define_sets
  pull_digest || exit 1
  step "imagem"
  build "$TAG" || {
    res C0 falhou "a construção da imagem falhou"
    exit 1
  }
  ev "$(versions "$TAG")"
  polkit_user
  [ "$C9" -eq 0 ] || c9
  ladder
  full
  cleanup
  finish
}

main "$@"
