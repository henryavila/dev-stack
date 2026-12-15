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
    ORDER=(S1 S2 S3 S4 S5 S6 S7 S8)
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
 && apt-get clean && rm -rf /var/lib/apt/lists/*
STOPSIGNAL SIGRTMIN+3
CMD ["/usr/lib/systemd/systemd"]
EOF
  cmdline "$RT" build "$@" -t "$tag" '<Dockerfile acima>'
  timeout 1800 "$RT" build "$@" -t "$tag" "$WORK/ctx" > "$WORK/build.log" 2>&1 || {
    ev "$(tail -n 6 "$WORK/build.log")"
    return 1
  }
}

versions() { # <tag>
  "$RT" run --rm --entrypoint sh "$1" -c "grep ^PRETTY_NAME= /etc/os-release; dpkg-query -W $PKGS"
}

# Sobe o container com as opções do degrau e espera o systemd (C1).
start() { # <nome> <opções...>
  local t0
  NAME=$1
  shift
  "$RT" rm -f "$NAME" > /dev/null 2>&1
  cmdline "$RT" run -d -t --name "$NAME" "$@" "$TAG"
  cap "$RT" run -d -t --name "$NAME" "$@" "$TAG"
  if [ "$RC" -ne 0 ]; then
    C1_STATE="não subiu: ${OUT:0:120}"
    return 1
  fi
  t0=$(date +%s)
  cap "$RT" exec "$NAME" timeout 90 systemctl is-system-running --wait
  C1_STATE=${OUT//$'\r'/}
  C1_SECS=$(($(date +%s) - t0))
  if [ "$C1_STATE" != running ] && [ "$C1_STATE" != degraded ]; then
    ev "$("$RT" logs "$NAME" 2>&1 | tail -n 6)"
    return 1
  fi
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
      res ESCADA info "primeiro degrau com C1 e B0: $id"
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
  [ "$C9" -eq 0 ] || c9
  ladder
  full
  cleanup
  finish
}

main "$@"
