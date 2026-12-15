#!/usr/bin/env bash
# Liga o user namespace sem privilégio no runner da CI e prova que funciona.
# Roda no job gate do .github/workflows/ci.yml, antes do gate.sh --ci
# (ADR 0014; D05-82 no ADR 0019).
#
# A suíte scripts/agent-distro_verify_env_test.sh precisa de unshare -r e de
# binfmt_misc por namespace. O Ubuntu do runner traz
# kernel.apparmor_restrict_unprivileged_userns=1, que barra os dois.
#
#   1. Se a chave existe e não está em 0, grava 0 com "sudo -n sysctl -w" e
#      relê o valor. sysctl ausente, chave ausente, gravação recusada ou sem
#      efeito só avisam: as sondas decidem.
#   2. Sondas: as duas do userns_ok de agent-distro_testlib.sh (binfmt_misc
#      montado num namespace sem rede; unshare --map-user=4242
#      --map-group=0 true) mais o unshare -rm do caso do reexec da suíte
#      (unshare -rm true). Todas rodam.
#
# Saída: 0 com as três sondas passando; 1 se alguma falhou; 2 com argumento.
# sudo, sysctl e unshare vêm do PATH; os testes põem falsos na frente dele.
set -uo pipefail

KEY=kernel.apparmor_restrict_unprivileged_userns
WROTE_FAILED=0

say() { printf 'ci-userns: %s\n' "$*"; }
warn() { printf 'ci-userns: %s\n' "$*" >&2; }

# Grava 0 na chave quando ela existe e não está em 0, e relê o valor.
release_key() {
  local value now err
  if ! command -v sysctl > /dev/null 2>&1; then
    warn "sysctl ausente no PATH; nada a gravar, as sondas decidem"
    return 0
  fi
  if ! value="$(sysctl -n "$KEY" 2> /dev/null)"; then
    warn "$KEY ausente neste kernel; nada a gravar, as sondas decidem"
    return 0
  fi
  if [[ "$value" == 0 ]]; then
    say "$KEY já está em 0"
    return 0
  fi
  if ! err="$(sudo -n sysctl -w "$KEY=0" 2>&1 > /dev/null)"; then
    WROTE_FAILED=1
    warn "não gravou $KEY=0 (estava em $value): $err"
    return 0
  fi
  now="$(sysctl -n "$KEY" 2> /dev/null)" || now="ilegível"
  if [[ "$now" != 0 ]]; then
    WROTE_FAILED=1
    warn "gravou $KEY=0, mas a releitura dá $now (estava em $value)"
    return 0
  fi
  say "$KEY: $value -> $now (relido)"
}

# Roda uma sonda; em falha, diz qual foi e o erro dela. 0 se passou.
probe() { # <descrição> <comando...>
  local desc=$1 err
  shift
  if err="$("$@" 2>&1 > /dev/null)"; then
    say "ok: $desc"
    return 0
  fi
  warn "FALHA: $desc: ${err:-sem mensagem}"
  return 1
}

main() {
  local failed=0
  if [[ $# -gt 0 ]]; then
    warn "uso: bash scripts/ci-userns.sh (sem argumentos)"
    return 2
  fi
  release_key
  probe "unshare -rm true" unshare -rm true || failed=1
  probe "binfmt_misc num namespace (unshare -rmn)" \
    unshare -rmn sh -c 'mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc' ||
    failed=1
  probe "unshare --map-user=4242 --map-group=0 true" \
    unshare --map-user=4242 --map-group=0 true || failed=1
  if [[ "$failed" -ne 0 ]]; then
    warn "user namespace sem privilégio indisponível neste runner; a suíte" \
      "scripts/agent-distro_verify_env_test.sh falharia (ADR 0019)"
    [[ "$WROTE_FAILED" -eq 0 ]] || warn "a gravação de $KEY=0 também falhou"
    return 1
  fi
  say "user namespace sem privilégio disponível"
  return 0
}

main "$@"
