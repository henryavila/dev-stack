#!/usr/bin/env bash
# Entrega o binário do devstack fixado no .devstack/devstack.lock do projeto
# (ADR 0030, itens 3 e 4). Roda em servidor de produção: só bash, awk, curl e
# coreutils.
#
# Uso: fetch.sh --project <pasta> [--base-url <url>]
#   stdout: só o caminho do binário, e só quando sai 0. O resto vai ao stderr.
#   --base-url: https:// ou file:///, sem ? nem #. O arquivo baixado é
#     <url>/<versão>/devstack-<plataforma>.
#
# Códigos:
#   0  o caminho impresso tem o SHA-256 do lock;
#   1  não há binário conferido: download que falhou, SHA-256 diferente, link
#      simbólico no cache ou cache que não dá para gravar;
#   2  não dá para começar: argumento, lock, plataforma, HOME ou ferramenta.
#   Sinal: 128 mais o número dele.
#
# Cache: ${XDG_CACHE_HOME:-$HOME/.cache}/devstack/<versão>/<plataforma>/devstack.
# O SHA-256 é conferido a cada uso. O download vai para .devstack.tmp.* na mesma
# pasta, e só depois de conferido ganha o bit de execução e o nome final.
set -euo pipefail
unset CDPATH
export LC_ALL=C
umask 077

RELEASES=https://github.com/henryavila/dev-stack/releases/download
TMP_PREFIX=.devstack.tmp.
# Um download em curso grava sempre (o curl desiste com 60 s parado): temporário
# sem escrita há mais de uma hora é sobra de processo morto.
STALE_SECONDS=3600

project="" base_url=""
version="" platform="" expected=""
bin="" tmp="" tampered=0

say() {
  printf 'fetch: %s\n' "$1" >&2
}

fail() { # <código> <mensagem>
  say "erro: $2"
  exit "$1"
}

usage() {
  fail 2 "$1; uso: fetch.sh --project <pasta> [--base-url <url>]"
}

parse_args() {
  while [[ $# -gt 0 ]]; do
    [[ "$1" == --project || "$1" == --base-url ]] || usage "argumento desconhecido"
    [[ -n "${2:-}" ]] || usage "$1 sem valor"
    if [[ "$1" == --project ]]; then
      [[ -z "$project" ]] || usage "--project repetido"
      project=$2
    else
      [[ -z "$base_url" ]] || usage "--base-url repetido"
      base_url=$2
    fi
    shift 2
  done
  [[ -n "$project" ]] || usage "falta --project"
  base_url="${base_url:-$RELEASES}"
  [[ "$base_url" =~ ^(https://[^/]|file:///) && ! "$base_url" =~ [[:space:][:cntrl:]?#] ]] ||
    fail 2 "--base-url aceita só https:// e file:///, sem espaço, ? nem #"
  base_url="${base_url%/}"
}

need() { # <programa...>
  local program
  for program in "$@"; do
    type -P "$program" > /dev/null || fail 2 "$program não está no PATH"
  done
}

# Escreve "<versão> <hash amd64> <hash arm64>", ou o motivo da recusa e sai 2.
# As linhas que não são vazias têm de ser as seis da forma do ADR, na ordem dele:
# comentário, CR, espaço a mais, repetição e outra seção caem todos aqui. O hash
# é medido com length(): awk antigo não tem {64}.
parse_lock() {
  awk '
    function refuse(message) { print message; refused = 1; exit 2 }
    function refuse_line(want) { refuse("linha " NR ": esperado " want) }
    BEGIN {
      fixed[1] = "schema = 1"; fixed[2] = "[devstack]"; fixed[4] = "[devstack.sha256]"
      key[3] = "version"; key[5] = "linux-amd64"; key[6] = "linux-arm64"
    }
    $0 == "" { next }
    { n++ }
    n > 6 { refuse_line("o fim do arquivo") }
    n in fixed {
      if ($0 != fixed[n]) refuse_line(fixed[n])
      next
    }
    {
      prefix = key[n] " = \""
      value[n] = substr($0, length(prefix) + 1, length($0) - length(prefix) - 1)
      if ($0 != prefix value[n] "\"") refuse_line(key[n] " = \"...\"")
    }
    n == 3 && (length(value[n]) > 32 || value[n] !~ /^v(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$/) {
      refuse_line("versão no formato v1.2.3")
    }
    n > 4 && (length(value[n]) != 64 || value[n] ~ /[^0-9a-f]/) {
      refuse_line("SHA-256 com 64 dígitos hexadecimais minúsculos")
    }
    END {
      if (refused) exit 2
      if (n < 6) refuse("incompleto: faltam linhas da forma do ADR 0030")
      print value[3], value[5], value[6]
    }'
}

read_lock() {
  local lock="$project/.devstack/devstack.lock" fields amd64 arm64
  [[ -f "$lock" && -r "$lock" ]] || fail 2 "não dá para ler o arquivo $lock"
  fields="$(parse_lock < "$lock")" || fail 2 "$lock: ${fields:-o awk falhou}"
  read -r version amd64 arm64 <<< "$fields"
  case "$(uname -s) $(uname -m)" in
    "Linux x86_64") platform=linux-amd64 expected=$amd64 ;;
    "Linux aarch64" | "Linux arm64") platform=linux-arm64 expected=$arm64 ;;
    *) fail 2 "plataforma sem binário publicado: $(uname -s) $(uname -m)" ;;
  esac
}

refuse_link() { # <caminho>
  [[ ! -L "$1" ]] || fail 1 "link simbólico no cache: $1"
}

# Cria a pasta do cache e recusa link em cada nível abaixo de devstack/. A
# versão e a plataforma já passaram pelo formato.
prepare_cache() {
  local dir="${XDG_CACHE_HOME:-${HOME:+$HOME/.cache}}" level
  [[ -n "$dir" ]] || fail 2 "sem HOME nem XDG_CACHE_HOME"
  [[ "$dir" == /* ]] || fail 2 "o caminho do cache não é absoluto: $dir"
  [[ "$dir" != *$'\n'* ]] || fail 2 "o caminho do cache tem quebra de linha"
  dir="$dir/devstack"
  mkdir -p -- "$dir" || fail 1 "não deu para criar $dir"
  for level in "$version" "$platform"; do
    dir="$dir/$level"
    refuse_link "$dir"
    # Outra execução pode criar a pasta no meio: mkdir -p aceita.
    mkdir -p -- "$dir" || fail 1 "não deu para criar $dir"
    refuse_link "$dir"
  done
  bin="$dir/devstack"
  refuse_link "$bin"
  [[ ! -e "$bin" || -f "$bin" ]] || fail 1 "não é arquivo comum: $bin"
}

# Apaga as sobras de processo morto com SIGKILL. Data no futuro (relógio que
# voltou) também é sobra. Nada aqui derruba a execução.
sweep_stale() {
  local file now modified age
  printf -v now '%(%s)T' -1
  for file in "${bin%/*}/$TMP_PREFIX"*; do
    modified="$(stat -c %Y -- "$file" 2> /dev/null)" || continue
    age=$((now - modified))
    if ((age > STALE_SECONDS || age < -STALE_SECONDS)); then
      rm -f -- "$file" 2> /dev/null || true
    fi
  done
}

file_hash() { # <arquivo>
  local line
  line="$(sha256sum 2> /dev/null < "$1")" || return 1
  printf '%s' "${line%% *}"
}

matches() { # <arquivo>
  local actual
  actual="$(file_hash "$1" 2> /dev/null)" && [[ "$actual" == "$expected" ]]
}

# Baixa para $tmp. O curl roda em segundo plano porque o bash só atende o sinal
# quando o comando da frente termina. Ele não herda o descritor 3: órfão de um
# SIGKILL, seguraria o stdout de quem chamou.
download() {
  local url="$base_url/$version/devstack-$platform" scheme="${base_url%%:*}"
  local options=(--fail --silent --show-error --globoff --proto "=$scheme"
    --connect-timeout 30 --speed-limit 1 --speed-time 60 --max-time 1800
    --max-filesize 268435456)
  if [[ "$scheme" == https ]]; then
    options+=(--location --max-redirs 5 --proto-redir "=https")
  fi
  # -q, sempre o primeiro: sem o .curlrc de quem roda.
  curl -q "${options[@]}" --output "$tmp" -- "$url" 3>&- &
  wait "$!"
}

fetch_binary() {
  local dir="${bin%/*}" actual
  need curl
  tmp="$(mktemp "$dir/${TMP_PREFIX}XXXXXXXXXX")" || fail 1 "não deu para gravar em $dir"
  download || fail 1 "o download de $version para $platform falhou"
  actual="$(file_hash "$tmp")" || fail 1 "não deu para ler o arquivo baixado"
  [[ "$actual" == "$expected" ]] ||
    fail 1 "SHA-256 do binário baixado é $actual, e o lock pede $expected"
  chmod 700 -- "$tmp" || fail 1 "não deu para tornar executável o arquivo baixado"
  # -T: se virou pasta no meio, falha em vez de mover para dentro dela.
  mv -fT -- "$tmp" "$bin" || fail 1 "não deu para gravar $bin"
  tmp="" tampered=0
}

# Em toda saída, também por sinal: para o curl, apaga o temporário e o cache
# adulterado. O adulterado só sai aqui, e conferido de novo, porque outra
# execução pode já ter posto o binário certo no lugar.
cleanup() {
  local status=$? job
  trap '' HUP INT QUIT PIPE TERM
  set +e
  for job in $(jobs -p); do
    kill -KILL "$job" 2> /dev/null
    wait "$job" 2> /dev/null
  done
  [[ -z "$tmp" ]] || rm -f -- "$tmp"
  if [[ "$tampered" -eq 1 && ! -L "$bin" ]] && ! matches "$bin"; then
    rm -f -- "$bin"
  fi
  exit "$status"
}

main() {
  # O stdout de verdade fica no 3; o que qualquer comando escrever vai ao stderr.
  exec 3>&1 1>&2
  parse_args "$@"
  need awk chmod mkdir mktemp mv rm sha256sum stat uname
  read_lock
  trap cleanup EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 131' QUIT
  trap 'exit 141' PIPE
  trap 'exit 143' TERM
  prepare_cache
  sweep_stale
  if [[ -e "$bin" ]] && matches "$bin"; then
    [[ -x "$bin" ]] || chmod 700 -- "$bin" || fail 1 "não deu para tornar executável $bin"
  else
    if [[ -e "$bin" ]]; then
      tampered=1
      say "cache adulterado, baixando de novo: $bin"
    fi
    fetch_binary
  fi
  printf '%s\n' "$bin" >&3
}

main "$@"
