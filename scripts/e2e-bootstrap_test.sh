#!/usr/bin/env bash
# O caminho da pessoa nova no e2e (A1-M1), sem o Windows: do e2e/windows/run.sh
# --windows, pelo prepare.sh de verdade, até a suíte compilada rodar o
# bootstrap.sh e achar o devstack no PATH de um shell novo.
#
# Tudo roda num namespace com /mnt, /etc, /opt e /home vazios e temporários: o
# Windows e os arquivos desta máquina não são alcançáveis. Os programas de
# sistema que o prepare.sh chama são falsos, e da suíte só rodam os testes que não
# tocam em máquina nenhuma (os de $TESTS), nunca os casos.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source-path=SCRIPTDIR source=e2e-wsl_testlib.sh
source "$SCRIPT_DIR/e2e-wsl_testlib.sh"

HOSTED=(GITHUB_ACTIONS=true RUNNER_ENVIRONMENT=github-hosted)
TESTS='^(TestNewcomer|TestNewcomerTerminal|TestNewcomerSHA|TestRoundLimits|TestHostsRestore|TestHostsKeep)$'

# A máquina: só o que a trava pede do runner, e o $WORK em /mnt/w, porque ele pode
# morar numa das pastas que somem.
make_empty_box() {
  cat > "$WORK/empty.sh" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
work="$1"
shift
mount -t tmpfs tmpfs /mnt
mkdir -p /mnt/w /mnt/c/Users/runneradmin /mnt/c/hostedtoolcache/windows
mount --bind "$work" /mnt/w
for dir in /etc /opt /home; do
  mount -t tmpfs tmpfs "$dir"
done
mkdir -p /etc/sudoers.d
exec "$@"
EOF
}

# A distro: o prepare.sh roda de verdade, e a linha da suíte também, com o filtro
# dos testes no fim. O ambiente dela é o que o run.sh passou, e mais nada.
make_distro() {
  cat > "$FAKEBIN/wsl.exe" << 'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> /mnt/w/wsl.log
case " $* " in
  *" --list "*) [[ ! -f /etc/devstack-e2e ]] || cat /etc/devstack-e2e ;;
  *" -- bash -s -- "*)
    while [[ "$1" != -- ]]; do shift; done
    PATH="/mnt/w/system:$PATH" "${@:2}" ;;
  *" -- id -u dono "*) echo 0 ;;
  *" -- cat /etc/devstack-e2e "*) cat /etc/devstack-e2e ;;
  *" --exec "*)
    while [[ "$1" != --exec ]]; do shift; done
    env > /mnt/w/outer.env
    "${@:2}" "-test.run=$(< /mnt/w/tests)" ;;
esac
EOF
}

# O que o prepare.sh chama e não pode rodar aqui.
make_system() {
  local name
  mkdir -p "$WORK/system"
  for name in apt-get loginctl runuser systemctl chown useradd; do
    cat > "$WORK/system/$name" << 'EOF'
#!/usr/bin/env bash
printf '%s %s\n' "${0##*/}" "$*" >> /mnt/w/system.log
case "${0##*/} $*" in
  "systemctl is-system-running") echo running ;;
  "systemctl is-active "*) echo active ;;
  runuser*) echo running ;;
  useradd*) mkdir -p /home/dono ;;
esac
EOF
  done
  # A conta só existe depois do useradd.
  printf '#!/bin/sh\n[ -d /home/dono ] || exit 1\necho 0\n' > "$WORK/system/id"
  chmod +x "$WORK/system"/*
}

# O go do run.sh entrega a suíte de verdade, já compilada, e um devstack qualquer.
make_built() {
  mkdir -p "$WORK/built"
  (cd "$ROOT" && env CGO_ENABLED=0 GOTOOLCHAIN=local GOENV=off GOWORK=off GOFLAGS= \
    "$ROOT/.tools/bin/go" test -c -tags e2e -o "$WORK/built/suite.test" ./e2e/suite) || return 1
  printf 'devstack do PR\n' > "$WORK/built/devstack"
  cat > "$REPO/.tools/bin/go" << 'EOF'
#!/bin/sh
while [ "$1" != "-o" ]; do shift; done
cp "/mnt/w/built/$(basename "$2")" "$2" && chmod 755 "$2"
EOF
}

# Roda o run.sh --windows na máquina vazia.
run_new() {
  rm -f -- "$WORK/wsl.log" "$WORK/system.log" "$REPO/.tools/e2e-windows.state"
  STATUS=0
  OUT="$(env -i PATH="/mnt/w/bin:$SYS_PATH" TMPDIR=/mnt/w/tmp FAKE_WSL_STATE=/mnt/w/tmp "${HOSTED[@]}" \
    unshare -rm bash "$WORK/empty.sh" "$WORK" \
    bash /mnt/w/repo/e2e/windows/run.sh --windows 2>&1)" || STATUS=$?
}

passed() { # <teste...>
  local name
  for name in "$@"; do
    [[ $'\n'"$OUT" == *$'\n'"--- PASS: $name "* ]] || { echo "  não passou: $name"; echo "$OUT"; return 1; }
  done
}

case_caminho() {
  run_new
  [[ "$STATUS" -eq 0 ]] || { echo "  código $STATUS"; echo "$OUT"; return 1; }
  passed TestNewcomer TestNewcomerTerminal TestNewcomerSHA TestRoundLimits || return 1
  [[ "$(<"$WORK/wsl.log")" == *" -u dono --exec /usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin HOME=/home/dono "* ]] ||
    { echo "  a suíte não começou com o ambiente vazio"; return 1; }
}

# O que roda como root no início do WSL (ADR 0029, item 8) é testado sobre
# arquivos temporários. Sem os scripts na distro o teste passa sem rodar nada: por
# isso a linha que diz de onde eles vieram é exigida.
case_unit_dos_hosts() {
  local name
  run_new
  [[ "$STATUS" -eq 0 ]] || { echo "  código $STATUS"; echo "$OUT"; return 1; }
  passed TestHostsRestore TestHostsKeep || return 1
  for name in TestHostsRestore TestHostsKeep; do
    [[ "$OUT" == *"$name com os scripts de /opt/e2e/scripts"* ]] || { echo "  rodou sem os scripts: $name"; return 1; }
  done
}

# A distro começa sem o devstack e sem o gh: é o bootstrap que os instala. O
# prepare.sh só leva os arquivos para /opt/e2e.
case_distro_sem_devstack() {
  run_new
  [[ "$STATUS" -eq 0 && "$(<"$WORK/system.log")" == *"apt-get install "* ]] || return 1
  [[ " $(<"$WORK/system.log") " != *[[:space:]]gh[[:space:]]* ]] || { echo "  o preparo instala o gh"; return 1; }
  [[ "$(<"$WORK/system.log")" != *devstack* ]] || { echo "  o preparo põe algo do devstack"; return 1; }
}

# Um bootstrap.sh que instala sem conferir o hash derruba a rodada: a prova do
# SHA trocado não passa por outro motivo.
case_bootstrap_sem_conferir() {
  local script="$REPO/bootstrap.sh" status=0
  sed 's/^  \[\[ "..got%% \*}" == ".want" \]\] ||$/  true ||/' "$ROOT/bootstrap.sh" > "$script"
  ! cmp -s "$script" "$ROOT/bootstrap.sh" || { echo "  a mutação não mudou nada"; return 1; }
  run_new
  cp "$ROOT/bootstrap.sh" "$script"
  [[ "$STATUS" -eq 1 && "$OUT" == *"--- FAIL: TestNewcomerSHA"* ]] || status=1
  passed TestNewcomer || status=1
  return "$status"
}

# A rodada do container-dono é obrigatória e tem de ser uma das duas; cada uma
# traz os casos dela. O -test.list não roda teste nenhum.
case_rodadas() {
  local round want out status
  printf 'x' > "$WORK/devstack"
  while read -r round want; do
    status=0
    out="$(env -i PATH="$SYS_PATH" DEVSTACK_BINARY="$WORK/devstack" DEVSTACK_E2E_ENV=container-dono \
      DEVSTACK_SHA256="$(sha256sum "$WORK/devstack" | cut -d' ' -f1)" DEVSTACK_E2E_DISK_FULL=/x \
      DEVSTACK_E2E_ROUND="${round#-}" "$WORK/built/suite.test" -test.list '^NADA$' 2>&1)" || status=$?
    [[ "$status" -eq "$want" ]] || { echo "  rodada '$round': código $status, quero $want: $out"; return 1; }
    [[ "$want" -eq 0 || "$out" == *DEVSTACK_E2E_ROUND* ]] || return 1
  done <<< $'casos 0\nbootstrap 0\noutra 1\n- 1'
}

# O prazo do e2e-linux cobre os das três rodadas, que a suíte escreve, e 10 min
# de preparo e folga: ferramentas, imagem, compilação e dois containers.
job_time_ok() { # <e2e.yml>
  local minutes line sum=0 rounds=0
  minutes="$(awk '/^  [^ ]/ { injob = /^  e2e-linux:$/ } injob && $1 == "timeout-minutes:" { print $2 }' "$1")"
  [[ "$minutes" =~ ^[0-9]+$ ]] || return 1
  while IFS= read -r line; do
    [[ "$line" =~ prazo\ da\ rodada\ [a-z/-]+:\ ([0-9]+)\ s$ ]] || continue
    sum=$((sum + BASH_REMATCH[1])) rounds=$((rounds + 1))
  done <<< "$OUT"
  [[ "$rounds" -eq 3 && $((minutes * 60)) -ge $((sum + 600)) ]] ||
    { echo "  job: $minutes min; $rounds rodadas somam $sum s"; return 1; }
}

case_prazo_do_job() {
  local yml="$ROOT/.github/workflows/e2e.yml"
  run_new
  job_time_ok "$yml" || return 1
  sed '/^  e2e-linux:$/,/^    steps:$/s/timeout-minutes: .*/timeout-minutes: 61/' "$yml" > "$WORK/curto.yml"
  ! job_time_ok "$WORK/curto.yml" > /dev/null
}

setup_e2e
trap cleanup EXIT
mkdir -p "$WORK/tmp"
# O repositório de mentira só tem a pasta; aqui os scripts são os de verdade.
if ! cp -R "$ROOT/internal/platform/wsl/scripts/." "$REPO/internal/platform/wsl/scripts/"; then
  echo "FAIL os scripts do adaptador wsl não foram copiados"
  exit 1
fi
printf '%s\n' "$TESTS" > "$WORK/tests"
make_empty_box
make_distro
make_system
if ! make_built; then
  echo "FAIL a suíte não compilou"
  exit 1
fi

case_caminho
report "do run.sh ao shell novo: o devstack instalado sai do PATH" $?
case_unit_dos_hosts
report "os scripts da devstack-hosts.service rodam sobre arquivos temporários" $?
case_distro_sem_devstack
report "a distro preparada não tem o devstack nem o gh" $?
case_bootstrap_sem_conferir
report "bootstrap que não confere o hash derruba a prova do SHA trocado" $?
case_rodadas
report "container-dono sem rodada válida não roda" $?

case_prazo_do_job
report "o prazo do e2e-linux cobre as três rodadas, o preparo e a folga; 61 min não" $?

finish
