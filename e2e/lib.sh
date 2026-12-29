#!/usr/bin/env bash
# Biblioteca comum dos scripts do e2e (ADR 0025), carregada por source por
# e2e/linux/run.sh e e2e/windows/run.sh. Não roda sozinha.
# Código dos run.sh: 0 passou; 1 um caso falhou; 2 o ambiente não subiu ou
# nada rodou.

E2E_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
E2E_GO="$E2E_ROOT/.tools/bin/go"
E2E_WORK=""
export E2E_NAME
E2E_SHA=""

e2e_die() {
  printf 'e2e/%s: %s\n' "$E2E_ENV" "$1" >&2
  exit 2
}

# O script não tem flags.
e2e_no_args() {
  if [[ "$#" -ne 0 ]]; then
    printf 'uso: bash e2e/%s/run.sh\n' "$E2E_ENV" >&2
    exit 2
  fi
}

e2e_require_go() {
  if [[ ! -x "$E2E_GO" ]]; then
    e2e_die ".tools/bin/go ausente; rode bash scripts/tools.sh"
  fi
}

e2e_new_work() {
  if ! E2E_WORK="$(mktemp -d "${TMPDIR:-/tmp}/devstack-e2e.XXXXXX")"; then
    e2e_die "não criou pasta temporária"
  fi
}

# Gera devstack-e2e-<hex> em E2E_NAME; $1 é o número de bytes sorteados.
e2e_new_name() {
  local hex
  hex="$(od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n')" || return 1
  [[ "$hex" =~ ^[0-9a-f]+$ ]] || return 1
  E2E_NAME="devstack-e2e-$hex"
}

# Constrói o devstack e o teste da suíte em $E2E_WORK.
e2e_build_binaries() {
  (cd "$E2E_ROOT" && env CGO_ENABLED=0 GOTOOLCHAIN=local GOENV=off GOWORK=off GOFLAGS= \
    "$E2E_GO" build -o "$E2E_WORK/devstack" ./cmd/devstack) || return 1
  (cd "$E2E_ROOT" && env CGO_ENABLED=0 GOTOOLCHAIN=local GOENV=off GOWORK=off GOFLAGS= \
    "$E2E_GO" test -c -tags e2e -o "$E2E_WORK/suite.test" ./e2e/suite) || return 1
}

# SHA-256 do devstack construído em E2E_SHA.
e2e_binary_sha() {
  local sum
  sum="$(sha256sum "$E2E_WORK/devstack" 2>/dev/null)" || return 1
  E2E_SHA="${sum%% *}"
  [[ -n "$E2E_SHA" ]] || return 1
}

# O fim da saída de um comando que falhou, no stderr e sem NUL nem CR: o
# wsl.exe escreve o erro no stdout, e o que roda na distro, no stderr.
e2e_show_output() { # <pasta com os arquivos out e err>
  local stream text
  for stream in out err; do
    [[ -s "$1/$stream" ]] || continue
    text="$(tr -d '\000\r' < "$1/$stream" | tail -n 30)" || true
    printf 'e2e/%s: fim do std%s:\n%s\n' "$E2E_ENV" "$stream" "$text" >&2
  done
}

# Traduz o código da suíte no código do run.sh; sai.
e2e_report_status() {
  case "$1" in
    0) printf 'e2e/%s: suíte passou\n' "$E2E_ENV" ;;
    1) printf 'e2e/%s: um caso falhou\n' "$E2E_ENV" >&2; exit 1 ;;
    2) printf 'e2e/%s: nada rodou\n' "$E2E_ENV" >&2; exit 2 ;;
    *) printf 'e2e/%s: erro inesperado da suíte (código %s)\n' "$E2E_ENV" "$1" >&2; exit 2 ;;
  esac
}
