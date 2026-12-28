#!/usr/bin/env bash
# Prova uma release publicada (ADR 0030, item 5), numa máquina limpa: roda o
# bootstrap.sh dela e confere a versão instalada; depois troca os hashes da
# cópia e exige código 1 e nada instalado. O bootstrap.sh pode instalar git e
# gh pelo apt; o resto fica num HOME temporário.
#
# Uso: release-prova.sh <url base> <versão>
#   <url base>: https:// ou file:///; o arquivo é <url base>/<versão>/bootstrap.sh.
#   O binário vem do endereço que está dentro do bootstrap.sh.
#
# Códigos: 0 as duas execuções deram o esperado; 1 alguma não deu; 2 não deu
# para verificar (argumento, ferramenta ou bootstrap.sh que não baixa).
set -euo pipefail
export LC_ALL=C

ZEROS=0000000000000000000000000000000000000000000000000000000000000000
work=""

die() { # <código> <mensagem>
  printf 'release-prova: erro: %s\n' "$2" >&2
  exit "$1"
}

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  [[ -z "$work" ]] || rm -rf -- "$work"
}

# Roda <script> pela entrada padrão, como `curl | bash`, com <home> vazio. Sem
# as variáveis que o fariam instalar um binário local.
run_bootstrap() { # <script> <home>
  mkdir -- "$2" || die 2 "não deu para criar a pasta temporária"
  env -u DEVSTACK_BINARY -u DEVSTACK_SHA256 DEBIAN_FRONTEND=noninteractive "HOME=$2" bash < "$1"
}

# A cópia com os dois hashes trocados por zeros.
swap_hashes() { # <de> <para>
  local line count=0
  while IFS= read -r line || [[ -n "$line" ]]; do
    if [[ "$line" =~ ^(sha256_(amd64|arm64))=\"[0-9a-f]{64}\"$ ]]; then
      line="${BASH_REMATCH[1]}=\"$ZEROS\""
      count=$((count + 1))
    fi
    printf '%s\n' "$line"
  done < "$1" > "$2"
  [[ "$count" -eq 2 ]] || die 1 "o bootstrap.sh publicado não traz os dois hashes preenchidos"
}

prove_install() { # <versão>
  local status=0 reported
  run_bootstrap "$work/bootstrap.sh" "$work/certo" || status=$?
  [[ "$status" -eq 0 ]] || die 1 "o bootstrap.sh publicado saiu $status; o esperado era 0"
  reported="$("$work/certo/.local/bin/devstack" version --json)" || die 1 "o devstack instalado não rodou"
  [[ "$reported" == *"\"version\":\"$1\""* ]] || die 1 "o devstack instalado não diz a versão $1: $reported"
}

# O código 1 também é o do download que falha: a mensagem tem de ser a do hash.
prove_refusal() {
  local status=0 errors left
  swap_hashes "$work/bootstrap.sh" "$work/trocado.sh"
  run_bootstrap "$work/trocado.sh" "$work/trocado" 2> "$work/erros" || status=$?
  errors="$(< "$work/erros")"
  printf '%s\n' "$errors" >&2
  [[ "$status" -eq 1 && "$errors" == *SHA-256* ]] ||
    die 1 "com o hash trocado, o bootstrap.sh saiu $status; o esperado era 1, pelo SHA-256"
  left="$(find "$work/trocado" ! -type d)" || die 2 "o find falhou"
  [[ -z "$left" ]] || die 1 "com o hash trocado, sobrou arquivo: $left"
}

main() {
  local base version program
  [[ $# -eq 2 ]] || die 2 "uso: release-prova.sh <url base> <versão>"
  base="${1%/}" version=$2
  [[ "$base" =~ ^(https://[^/]|file:///) && ! "$base" =~ [[:space:][:cntrl:]?#] ]] ||
    die 2 "a url base aceita só https:// e file:///, sem espaço, ? nem #"
  [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die 2 "a versão não tem a forma v1.2.3"
  for program in curl env find mktemp; do
    type -P "$program" > /dev/null || die 2 "$program não está no PATH"
  done
  trap cleanup EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM
  work="$(mktemp -d)" || die 2 "não deu para criar a pasta temporária"
  curl -q -fsSL --globoff --proto '=https,file' --proto-redir '=https' --retry 3 --connect-timeout 30 --max-time 120 \
    -o "$work/bootstrap.sh" -- "$base/$version/bootstrap.sh" || die 2 "não deu para baixar $base/$version/bootstrap.sh"
  prove_install "$version"
  prove_refusal
  printf 'release-prova: %s instala, e com o hash trocado é recusada\n' "$version"
}

main "$@"
