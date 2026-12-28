#!/usr/bin/env bash
# Modo --windows do e2e/windows/run.sh, carregado por source: a trava e as duas
# metades dos casos que mudam o Windows (ADR 0025, item 9). Não roda sozinho.
#
# As metades ficam em volta do wsl --shutdown, que só o workflow chama: ele
# derruba todas as distros da máquina, também a que roda este script. O arquivo
# de estado leva o nome da distro de uma para a outra (escolha do executor:).

hosted_state="$E2E_ROOT/.tools/e2e-windows.state"
hosted_files=/opt/e2e
# Segundos. Os da suíte (windowsLimit, em windows_test.go) são menores. A soma
# destes com os 900 s da suíte do wsl dá 45 min, sem o preparo; o job tem 75.
hosted_limit_antes=1380
hosted_limit_depois=420
# Do run.sh, que as lê depois.
export call_limit created install_called

# escolha do executor: além das duas variáveis do cartão, duas pastas. Quem as
# exporta à mão, para repetir um log da CI, ainda para nas pastas, que só existem
# na máquina do runner.
hosted_only() {
  [[ "${GITHUB_ACTIONS:-}" == true ]] ||
    e2e_die "--windows muda o Windows e só roda no runner do GitHub: GITHUB_ACTIONS não é true; nada foi feito"
  [[ "${RUNNER_ENVIRONMENT:-}" == github-hosted ]] ||
    e2e_die "--windows só roda no runner hospedado: RUNNER_ENVIRONMENT não é github-hosted; nada foi feito"
  local dir
  for dir in /mnt/c/Users/runneradmin /mnt/c/hostedtoolcache/windows; do
    [[ -d "$dir" ]] ||
      e2e_die "--windows só roda na máquina do runner hospedado, e esta não tem $dir; nada foi feito"
  done
}

# Põe na pasta compartilhada o que a preparação leva para dentro da distro: a
# /mnt/wsl é memória, e não passa do wsl --shutdown.
hosted_share() { # <pasta>
  cp -R "$E2E_ROOT/e2e/suite/testdata/fixture" "$1/fixture" || return 1
  cp -R "$E2E_ROOT/internal/platform/wsl/scripts" "$1/scripts" || return 1
  chmod -R u+rwX,go+rX "$1"
}

hosted_suite() { # <antes ou depois> <prazo em segundos>
  local -a envs=(
    PATH=/usr/sbin:/usr/bin:/sbin:/bin
    HOME=/home/dono
    "XDG_RUNTIME_DIR=/run/user/${uid:?}"
    "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/${uid:?}/bus"
    "DEVSTACK_BINARY=$hosted_files/devstack"
    "DEVSTACK_SHA256=$E2E_SHA"
    DEVSTACK_E2E_ENV=windows
    "DEVSTACK_E2E_HALF=$1"
    "GITHUB_ACTIONS=$GITHUB_ACTIONS"
    "RUNNER_ENVIRONMENT=$RUNNER_ENVIRONMENT"
  )
  call_limit="$2"
  suite_call dono "$hosted_files/suite.test" "${envs[@]}"
}

# A distro só fica de pé se a suíte rodou, com ou sem caso que falhou.
hosted_first() {
  local status=0
  new_distro
  hosted_suite antes "$hosted_limit_antes" || status=$?
  if [[ "$status" -le 1 ]]; then
    printf '%s\n%s\n%s\n' "$name" "$E2E_SHA" "$status" > "$hosted_state" ||
      e2e_die "não guardou o estado da primeira metade"
    created=0
    install_called=0
  fi
  e2e_report_status "$status"
}

# O nome vem do arquivo, então o marcador tem de dizer o mesmo antes de
# qualquer coisa: aqui, marcador ilegível também é recusa.
hosted_second() {
  local first="" status=0 marker=""
  [[ -f "$hosted_state" ]] || e2e_die "sem a primeira metade (--windows), não há distro para continuar"
  { read -r name && read -r E2E_SHA && read -r first; } < "$hosted_state" ||
    e2e_die "o estado da primeira metade está incompleto"
  [[ "$name" =~ ^devstack-e2e-[0-9a-f]{8}$ && "$E2E_SHA" =~ ^[0-9a-f]{64}$ && "$first" =~ ^[01]$ ]] ||
    e2e_die "o estado da primeira metade está fora do formato; nada foi feito"
  marker="$(marker_name)" || e2e_die "não leu o marcador da distro $name; nada foi feito"
  [[ "$marker" == "$name" ]] || e2e_die "a distro $name tem outro marcador; nada foi feito"
  install_called=1
  rm -f -- "$hosted_state"
  read_uid || e2e_die "não leu o uid do dono"
  read_interop
  hosted_suite depois "$hosted_limit_depois" || status=$?
  if [[ "$first" -gt "$status" ]]; then
    echo "e2e/windows: a segunda metade passou, e um caso da primeira falhou" >&2
    status="$first"
  fi
  e2e_report_status "$status"
}
