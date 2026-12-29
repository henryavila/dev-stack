#!/usr/bin/env bash
# Medidas C1–C9 do container do experimento D04. Biblioteca carregada por
# source pelo container-probe.sh, que define RT, NAME, TAG, UID_T, UENV,
# C1_STATE, C1_SECS, build e versions. Não roda sozinha.

# Roda no container como root.
cx() { "$RT" exec "$NAME" "$@"; }
# Roda no container como dstest, com o ambiente da sessão de usuário.
ux() { "$RT" exec -u dstest -w /home/dstest "${UENV[@]}" "$NAME" "$@"; }

c1() {
  local failed
  step "C1: systemd como PID 1"
  failed=$(cx systemctl --failed --no-legend --plain 2> /dev/null | awk '{print $1}' | tr '\n' ' ')
  say "estado: $C1_STATE em ${C1_SECS:-?} s; units falhas: ${failed:-nenhuma}"
  case "$C1_STATE" in
    running) res C1 passou "running em ${C1_SECS} s" ;;
    degraded) res C1 passou "degraded em ${C1_SECS} s; units falhas: $failed" ;;
    *) res C1 falhou "estado: $C1_STATE" ;;
  esac
}

c2() {
  local priv caps sec cgns mounts capeff
  step "C2: sem --privileged"
  priv=$("$RT" inspect --format '{{.HostConfig.Privileged}}' "$NAME" 2>&1)
  caps=$("$RT" inspect --format '{{json .HostConfig.CapAdd}}' "$NAME" 2>&1)
  sec=$("$RT" inspect --format '{{json .HostConfig.SecurityOpt}}' "$NAME" 2>&1)
  cgns=$("$RT" inspect --format '{{.HostConfig.CgroupnsMode}}' "$NAME" 2> /dev/null) || cgns="(campo ausente neste runtime)"
  mounts=$("$RT" inspect --format '{{range .Mounts}}{{.Destination}}:{{.RW}} {{end}}' "$NAME" 2>&1)
  capeff=$(cx grep CapEff /proc/1/status 2>&1)
  say "Privileged=$priv CapAdd=$caps SecurityOpt=$sec CgroupnsMode=$cgns"
  say "montagens: ${mounts:-nenhuma}; PID 1 $capeff"
  if [ "$priv" = false ] && { [ "$caps" = null ] || [ "$caps" = "[]" ]; }; then
    res C2 passou "Privileged=false; CapAdd=$caps; SecurityOpt=$sec; montagens: ${mounts:-nenhuma}"
  else
    res C2 falhou "Privileged=$priv; CapAdd=$caps (toda capacidade é achado)"
  fi
}

# O /sys/fs/cgroup é o do namespace próprio, não a árvore do host: nenhum
# bind de /sys/fs/cgroup no inspect e nenhum escopo de container do host
# (docker-*.scope, libpod-*.scope) visível de dentro.
c3_own() {
  local p1 binds scopes
  p1=$(cx cat /proc/1/cgroup 2>&1)
  binds=$("$RT" inspect --format '{{range .Mounts}}{{.Destination}} {{end}}' "$NAME" 2>&1)
  scopes=$(cx find /sys/fs/cgroup -maxdepth 6 \( -name 'docker-*.scope' -o -name 'libpod-*.scope' \) 2> /dev/null | wc -l)
  say "/proc/1/cgroup: $p1; escopos de container do host visíveis: $scopes"
  C3BAD=""
  # O systemd como PID 1 se põe em /init.scope do namespace próprio.
  [ "$p1" = "0::/" ] || [ "$p1" = "0::/init.scope" ] || C3BAD+=" /proc/1/cgroup=$p1"
  [[ " $binds " != *" /sys/fs/cgroup "* ]] || C3BAD+=" bind-de-/sys/fs/cgroup"
  [ "$scopes" -eq 0 ] || C3BAD+=" árvore-do-host($scopes escopos)"
}

c3() {
  local ctl mnt cg max uctl
  step "C3: cgroup próprio e v2 delegado"
  c3_own
  ctl=$(cx cat /sys/fs/cgroup/cgroup.controllers 2>&1)
  mnt=$(cx findmnt -n -o FSTYPE,OPTIONS /sys/fs/cgroup 2>&1)
  say "controllers: $ctl; montagem: $mnt"
  uctl=$(cx cat "/sys/fs/cgroup/user.slice/user-$UID_T.slice/user@$UID_T.service/cgroup.controllers" 2>&1)
  say "controllers no user@<uid>: $uctl"
  cmdline systemd-run --user --unit d04-mem -p MemoryMax=64M sleep 300
  ux systemd-run --user --unit d04-mem -p MemoryMax=64M sleep 300 > /dev/null 2>&1
  cg=$(ux systemctl --user show d04-mem -p ControlGroup --value 2>&1)
  max=$(cx cat "/sys/fs/cgroup$cg/memory.max" 2>&1)
  ux systemctl --user stop d04-mem > /dev/null 2>&1
  say "memory.max da unit: $max"
  if [ -n "$C3BAD" ]; then
    res C3 falhou "cgroup não é o do namespace próprio:$C3BAD"
  elif [ "$max" = 67108864 ] && [[ "$mnt" == cgroup2* ]]; then
    res C3 passou "namespace próprio; cgroup2 ($mnt); unit de usuário com MemoryMax=64M tem memory.max=$max"
  else
    res C3 falhou "montagem: $mnt; memory.max da unit: $max; controllers do user@: $uctl"
  fi
}

c4() {
  local run tmp
  step "C4: tmpfs em /run e /tmp"
  run=$(cx findmnt -n -o FSTYPE /run 2>&1)
  tmp=$(cx findmnt -n -o FSTYPE /tmp 2>&1)
  say "/run: $run; /tmp: $tmp"
  if [ "$run" = tmpfs ] && [ "$tmp" = tmpfs ]; then
    res C4 passou "/run e /tmp são tmpfs"
  else
    res C4 falhou "/run: $run; /tmp: $tmp"
  fi
}

c5() {
  step "C5: dstest sem sudo"
  show ux sudo -n true
  if [ "$RC" -ne 0 ]; then
    res C5 passou "sudo -n true falhou para dstest (código $RC)"
  else
    res C5 falhou "sudo -n true passou para dstest"
  fi
}

c6() {
  local a_rc a_st d_rc d_st
  step "C6: polkit deixa subir só uma unit"
  show ux systemctl --no-ask-password start d04-allowed.service
  a_rc=$RC
  a_st=$(cx systemctl is-active d04-allowed.service 2>&1)
  show ux systemctl --no-ask-password start d04-denied.service
  d_rc=$RC
  d_st=$(cx systemctl is-active d04-denied.service 2>&1)
  cx systemctl stop d04-allowed.service > /dev/null 2>&1
  say "d04-allowed: código $a_rc, $a_st; d04-denied: código $d_rc, $d_st"
  if [ "$a_rc" -ne 0 ]; then
    # Sem polkitd vivo, o start espera a autorização e dá "Connection timed out".
    say "polkit.service: $(cx systemctl is-active polkit.service 2>&1)"
    ev "$(cx systemctl status polkit.service --no-pager -n 8 -o cat 2>&1 | tr -d '\r' | tail -n 6)"
  fi
  if [ "$a_rc" -eq 0 ] && [ "$a_st" = active ] && [ "$d_rc" -ne 0 ] && [ "$d_st" != active ]; then
    res C6 passou "a regra subiu d04-allowed e negou d04-denied, que ficou $d_st"
  else
    res C6 falhou "allowed: $a_rc/$a_st; denied: $d_rc/$d_st"
  fi
}

c7() {
  local mgr st
  step "C7: linger e unit de usuário"
  mgr=$(cx systemctl is-active "user@$UID_T.service" 2>&1)
  say "user@<uid>.service: $mgr"
  show "$RT" exec -u dstest "$NAME" systemctl --user is-active default.target
  say "(acima: sem XDG_RUNTIME_DIR nem DBUS_SESSION_BUS_ADDRESS)"
  show ux systemd-run --user --unit d04-c7 sleep 300
  st=$(ux systemctl --user is-active d04-c7 2>&1)
  ux systemctl --user stop d04-c7 > /dev/null 2>&1
  if [ "$mgr" = active ] && [ "$st" = active ]; then
    res C7 passou "linger sobe user@<uid>; unit de usuário ativa com exec -u dstest -e XDG_RUNTIME_DIR=/run/user/<uid> -e DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/<uid>/bus"
  else
    res C7 falhou "user@<uid>: $mgr; unit de usuário: $st"
  fi
}

c8() {
  local out
  step "C8: TTY"
  out=$("$RT" exec -t -u dstest "$NAME" sh -c \
    '[ -t 0 ] && echo stdin-tty; [ -t 1 ] && echo stdout-tty; exec 3<>/dev/tty && echo dev-tty-abre' 2>&1)
  out=${out//$'\r'/}
  ev "$out"
  show "$RT" exec -u dstest "$NAME" sh -c 'exec 3<>/dev/tty && echo dev-tty-abre'
  say "controle sem -t: código $RC"
  if [[ "$out" == *stdin-tty* && "$out" == *dev-tty-abre* ]]; then
    res C8 passou "exec -t: stdin é TTY e /dev/tty abre para dstest"
  else
    res C8 falhou "exec -t: $(printf '%s' "$out" | tr '\n' ' ')"
  fi
}

c9() {
  local a b
  step "C9: imagem reproduzível pelo digest"
  a=$(versions "$TAG" 2>&1)
  build d04-exp:b --no-cache || {
    res C9 falhou "a segunda construção falhou"
    return 0
  }
  b=$(versions d04-exp:b 2>&1)
  ev "$b"
  if [ "$a" = "$b" ]; then
    res C9 passou "duas construções pelo mesmo digest: os-release e versões iguais"
  else
    res C9 falhou "versões diferentes entre as duas construções"
    diff <(printf '%s\n' "$a") <(printf '%s\n' "$b")
  fi
}
