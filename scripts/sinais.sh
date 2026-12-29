#!/usr/bin/env bash
# Sinais de alerta (ADR 0030, item 8; escopo v2, "Sinais de alerta"). Uma
# linha por sinal, na saída: nome<TAB>valor<TAB>limite<TAB>estado, com o
# estado ok, alerta ou não medido. Sem --abrir, só lê.
#
# Uso: sinais.sh [--json] [--abrir] [--hoje AAAA-MM-DD]
# Saída: 0 tudo ok; 1 algum alerta; 2 algum sinal não medido, issue que não
# deu para abrir ou uso errado (2 vence 1).
set -uo pipefail
unset CDPATH GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY
export LC_ALL=C GIT_NO_REPLACE_OBJECTS=1 GIT_OPTIONAL_LOCKS=0

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
root="$(cd -- "$script_dir/.." && pwd -P)"
finished=0 work="" today="" today_day=0 history="" repo='{owner}/{repo}'

usage() {
  cat << 'HELP'
uso: sinais.sh [--json] [--abrir] [--hoje AAAA-MM-DD]

  --json    saída no schema 1 (alerta é fail, não medido é unverified)
  --abrir   uma issue com a etiqueta "sinal" por alerta, se não há uma aberta
            de mesmo autor e título; nunca fecha
  --hoje    a data de referência, em UTC (testes)

Conta os commits alcançáveis do HEAD, em UTC. A janela de 30 dias é pela data
do committer: hoje e os 29 anteriores. A de 7 dias são os 7 dias completos
antes de hoje, pela entrada na main (a data do primeiro commit first-parent que
trouxe o commit). O merge não conta como commit: contam os que ele traz. O
squash conta como um commit; o rebase, pela data nova. Clone raso não é medido.

  fix-30d               assuntos fix sobre os commits de 30 dias (> 40%)
  arquivo-corrigido-3x  arquivos em 3 ou mais commits fix em 7 dias (>= 5)
  e2e-verde             último e2e.yml verde de um push na main: dias e
                        commits desde ele, merges incluídos (> 14 ou > 100)
  pr-esperando-wsl      PRs abertos há mais de 7 dias sem o check e2e-wsl
                        verde no head (>= 1)
  crescimento           linhas somadas menos apagadas na main nos 7 dias
                        (> 5000), ou o Go de internal/ no HEAD sem teste,
                        testkit e gerado (> 26000)
  estrutura-sem-adr     entradas na main (first-parent) de 30 dias que o
                        check-governance.sh recusa por estrutura sem ADR (>= 1)
  commits-num-dia       dia do committer, com commit que entrou nos 7 dias, com
                        mais de 30 commits e sem e2e verde na main nesse dia
  commits-so-docs       commits de 30 dias que só mexem em docs/, .ai/,
                        .claude/ e *.md (> 50%)
  testes-estaticos-shell
                        scripts/*_test.sh com L-TXT sobre todos eles (> 5%);
                        os testes em Go não são medidos
  custo-por-entrega     entregas do trailer Entrega (menos avulso) com mais fix
                        que feat em 30 dias (>= 1); só conta commit com data
                        de committer a partir da gravada no check-trailer.sh, e
                        não é medido se a maioria deles não traz o trailer
HELP
}

die() {
  printf 'sinais: erro: %s\n' "$1" >&2
  exit 2
}

for lib in git checks api; do
  [[ -f "$script_dir/sinais/$lib.sh" ]] || die "auxiliar ausente: scripts/sinais/$lib.sh"
done
# shellcheck source-path=SCRIPTDIR source=sinais/git.sh
source "$script_dir/sinais/git.sh" || die "scripts/sinais/git.sh não carrega"
# shellcheck source-path=SCRIPTDIR source=sinais/checks.sh
source "$script_dir/sinais/checks.sh" || die "scripts/sinais/checks.sh não carrega"
# shellcheck source-path=SCRIPTDIR source=sinais/api.sh
source "$script_dir/sinais/api.sh" || die "scripts/sinais/api.sh não carrega"

# Uma linha de sinal. O valor só leva número, id de entrega já conferido e
# texto fixo: nada que venha de commit, de arquivo ou da API.
row() { # <nome> <valor> <limite> <estado>
  printf '%s\t%s\t%s\t%s\n' "$@"
}

# ok ou alerta, conforme a condição aritmética.
judge() { # <nome> <valor> <limite> <1 se é alerta, 0 se não>
  local state=ok
  [[ "$4" -eq 0 ]] || state=alerta
  row "$1" "$2" "$3" "$state"
}

unmeasured() { # <nome> <limite> <motivo>
  row "$1" "$3" "$2" 'não medido'
}

day_of() { # <data que o date lê>
  local s
  s="$(date -u -d "$1" +%s 2> /dev/null)" || return 1
  printf '%d\n' $((s / 86400))
}

# Os dez sinais, na ordem da tabela do escopo.
signals() {
  signal_fix
  signal_files
  signal_e2e
  signal_pulls
  signal_growth
  signal_structure
  signal_busy_day
  signal_docs
  signal_static
  signal_cost
}

emit_json() { # <código> <linhas>
  command -v jq > /dev/null || die "jq ausente"
  jq -Rn --argjson exit "$1" '{schema: 1, exit: $exit, items: [inputs | split("\t") |
    {id: ("sinal/" + .[0]), label: .[0],
     state: ({"ok": "ok", "alerta": "fail"}[.[3]] // "unverified"),
     detail: (.[1] + "; limite " + .[2])}]}' <<< "$2"
}

main() {
  local json=0 open=0 status=0 out states
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --json) json=1 ;;
      --abrir) open=1 ;;
      --hoje)
        [[ $# -ge 2 && "$2" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || die "--hoje pede AAAA-MM-DD"
        today=$2
        shift
        ;;
      -h | --help)
        usage
        exit 0
        ;;
      *) die "uso: sinais.sh [--json] [--abrir] [--hoje AAAA-MM-DD]" ;;
    esac
    shift
  done
  [[ -n "$today" ]] || today="$(date -u +%F)"
  today_day="$(day_of "$today")" || die "data inválida"
  [[ ! "${GITHUB_REPOSITORY:-}" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || repo=$GITHUB_REPOSITORY
  work="$(mktemp -d)" || die "mktemp falhou"
  trap 'on_exit $?' EXIT
  cd -- "$root" || die "não entrou na raiz do repositório"
  load_history
  out="$(signals)"
  states="$(cut -f 4 <<< "$out")"
  [[ $'\n'"$states"$'\n' != *$'\nalerta\n'* ]] || status=1
  [[ $'\n'"$states"$'\n' != *$'\nnão medido\n'* ]] || status=2
  [[ "$(grep -c . <<< "$out")" -eq 10 ]] || status=2
  if [[ "$open" -eq 1 ]]; then
    open_issues "$out" || status=2
  fi
  if [[ "$json" -eq 1 ]]; then
    emit_json "$status" "$out" || die "não foi possível escrever a saída"
  else
    printf '%s\n' "$out" || die "não foi possível escrever a saída"
  fi
  finished=1
  exit "$status"
}

# Saída que não passou pelo fim do main é 2: um erro do próprio script não pode
# parecer o 1 de "só alerta", que deixa o job verde.
# shellcheck disable=SC2329 # chamada pelo trap
on_exit() { # <código>
  rm -rf -- "$work"
  [[ "$finished" -eq 1 || "$1" -eq 2 ]] || exit 2
}

main "$@"
