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
#   1  não há binário conferido: download que falhou, SHA-256 diferente ou que
#      não deu para calcular, link simbólico no cache, cache que não dá para
#      gravar ou stdout que não aceita o caminho;
#   2  não dá para começar: argumento, lock, plataforma, HOME ou ferramenta.
#   Sinal: 128 mais o número dele.
#
# Cache: ${XDG_CACHE_HOME:-$HOME/.cache}/devstack/<versão>/<plataforma>/devstack.
# O SHA-256 é conferido a cada uso. O download vai para .devstack.tmp.* na mesma
# pasta, e só depois de conferido ganha o bit de execução e o nome final.
set -euo pipefail
export LC_ALL=C
umask 077

RELEASES=https://github.com/henryavila/dev-stack/releases/download
TMP_PREFIX=.devstack.tmp.
# Um download em curso grava sempre (o curl desiste com 60 s parado): temporário
# sem escrita há mais de uma hora é sobra de processo morto.
STALE_SECONDS=3600

project="" base_url=""
version="" platform="" expected=""
bin="" tmp="" tampered=0 actual=""

say() {
  # Stderr cheio ou sem leitor não muda o código de saída.
  printf 'fetch: %s\n' "$1" >&2 2> /dev/null || true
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
# n conta as seis linhas da forma do ADR, na ordem dele: antes da primeira seção
# e dentro das duas, comentário, CR, espaço a mais e repetição são recusados.
# Outra seção, com cabeçalho de nomes simples, só cabe entre partes completas (n
# em 1, 3 ou 6) e é pulada até o próximo cabeçalho. Toda linha que começa com
# "[", mesmo recuada, é tratada como cabeçalho, e o texto em várias linhas é
# recusado: nada pulado esconde nem abre uma das duas. O hash é medido com
# length(): awk antigo não tem {64}.
parse_lock() {
  awk '
    function refuse(message) { print message; refused = 1; exit 2 }
    function refuse_line(want) { refuse("linha " NR ": esperado " want) }
    BEGIN {
      fixed[1] = "schema = 1"; fixed[2] = "[devstack]"; fixed[4] = "[devstack.sha256]"
      key[3] = "version"; key[5] = "linux-amd64"; key[6] = "linux-arm64"
      name = "[A-Za-z0-9_-]+([.][A-Za-z0-9_-]+)*"
      header = "^(\\[" name "\\]|\\[\\[" name "\\]\\])$"
    }
    index($0, "\"\"\"") || index($0, "\047\047\047") { refuse_line("texto numa linha só") }
    $0 == "" { next }
    n == 1 || n == 3 || n == 6 {
      wanted = (n == 6) ? "" : fixed[n + 1]
      if ($0 ~ /^[ \t\r\f\v]*\[/ && $0 != wanted) {
        bare = $0; gsub(/[][]/, "", bare)
        if ($0 !~ header || bare == "devstack" || bare == "devstack.sha256") refuse_line((n == 6 ? "o fim do arquivo" : wanted) " ou outra seção")
        skipping = 1
      }
      if (skipping && $0 != wanted) next
      skipping = 0
    }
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

# Compara o arquivo com o hash do lock e deixa em $actual o que leu:
#   0 igual, 1 diferente, 2 não deu para conferir. Diferente nunca é o palpite
#   de quem não conseguiu ler.
compare() { # <arquivo>
  actual=""
  [[ ! -L "$1" ]] || return 2
  actual="$({ sha256sum < "$1"; } 2> /dev/null)" || return 2
  actual="${actual%% *}"
  [[ ${#actual} -eq 64 && ! "$actual" =~ [^0-9a-f] ]] || return 2
  [[ "$actual" == "$expected" ]]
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
  local dir="${bin%/*}" status=0
  need curl
  tmp="$(mktemp "$dir/${TMP_PREFIX}XXXXXXXXXX")" || fail 1 "não deu para gravar em $dir"
  download || fail 1 "o download de $version para $platform falhou"
  compare "$tmp" || status=$?
  case "$status" in
    0) ;;
    1) fail 1 "SHA-256 do binário baixado é $actual, e o lock pede $expected" ;;
    *) fail 1 "não deu para conferir o SHA-256 do arquivo baixado" ;;
  esac
  # O caminho é absoluto: sem "--", que com POSIXLY_CORRECT viraria um arquivo.
  chmod 700 "$tmp" || fail 1 "não deu para tornar executável o arquivo baixado"
  # -T: se virou pasta no meio, falha em vez de mover para dentro dela.
  mv -fT -- "$tmp" "$bin" || fail 1 "não deu para gravar $bin"
  tmp="" tampered=0
}

# Tira o adulterado do cache sem apagar pelo nome: outra execução pode já ter
# posto o binário certo ali. Move para um temporário, confere o que de fato foi
# movido e só apaga o que não bate; o certo, ou o que não deu para conferir,
# volta. Resta uma janela: se o movido era o certo, o nome some entre o mv de ida
# e o de volta, e quem já recebeu o caminho pode não achar o binário nesse
# instante. Um SIGKILL nela deixa o arquivo como sobra, e a próxima execução
# baixa de novo.
discard_tampered() {
  local aside status=0
  [[ -f "$bin" && ! -L "$bin" ]] || return 0
  aside="$(mktemp "${bin%/*}/${TMP_PREFIX}XXXXXXXXXX")" || return 0
  if ! mv -fT -- "$bin" "$aside"; then
    rm -f -- "$aside"
    return 0
  fi
  compare "$aside" || status=$?
  case "$status" in
    0) mv -fT -- "$aside" "$bin" ;;
    1) rm -f -- "$aside" ;;
    # -n: não passa por cima do que outra execução tenha posto no meio.
    *) mv -nT -- "$aside" "$bin" ;;
  esac
}

# Em toda saída, também por sinal: para o curl, apaga o temporário e tira o
# cache adulterado que não foi trocado.
cleanup() {
  local status=$? job
  trap '' HUP INT QUIT TERM
  set +e
  for job in $(jobs -p); do
    kill -KILL "$job" 2> /dev/null
    wait "$job" 2> /dev/null
  done
  [[ -z "$tmp" ]] || rm -f -- "$tmp"
  [[ "$tampered" -eq 0 ]] || discard_tampered
  exit "$status"
}

# Entrega o cache válido (0) ou diz que é preciso baixar (1).
use_cache() {
  local status=0
  [[ -e "$bin" ]] || return 1
  compare "$bin" || status=$?
  case "$status" in
    0) [[ -x "$bin" ]] || chmod 700 "$bin" || fail 1 "não deu para tornar executável $bin" ;;
    1)
      tampered=1
      say "cache adulterado, baixando de novo: $bin"
      return 1
      ;;
    *)
      # Sumiu no meio: outra execução o tirou para conferir.
      [[ -e "$bin" ]] || return 1
      fail 1 "não deu para conferir o SHA-256 de $bin; nada foi apagado"
      ;;
  esac
}

main() {
  # Pipe sem leitor vira erro de escrita, que cada um trata.
  trap '' PIPE
  # O stdout de verdade fica no 3; o que qualquer comando escrever vai ao stderr.
  exec 3>&1 1>&2
  parse_args "$@"
  need awk chmod mkdir mktemp mv rm sha256sum stat uname
  read_lock
  trap cleanup EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 131' QUIT
  trap 'exit 143' TERM
  prepare_cache
  sweep_stale
  use_cache || fetch_binary
  printf '%s\n' "$bin" >&3 || fail 1 "não deu para escrever o caminho no stdout"
}

main "$@"
