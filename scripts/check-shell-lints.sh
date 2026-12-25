#!/usr/bin/env bash
# Lints de shell do D01 que faltavam (D05-27, D05-101; ADR 0024, "Fora do
# analisador"), sobre os arquivos de shell rastreados pelo git, escolhidos
# como no shellcheck do gate.sh: *.sh, todo arquivo sob scripts/hooks/ e o
# arquivo sem extensão conhecida que o shell_shebang de
# scripts/shell/shebang.sh reconhece como shell. PowerShell pela extensão
# fica de fora.
#
#   L-EVAL   todo eval (D05-101): eval, builtin eval, command eval.
#   L-GREPQ  grep, egrep ou fgrep com -q (sozinho ou num grupo: -qs, -Eq) ou
#            --quiet/--silent depois de | ou |&: com o pipefail, o grep -q
#            sai cedo, quem escreve no pipe leva SIGPIPE e o pipe falha.
#   L-AP13   | tee (AP-13): no caminho do executor, o tee prende o TTY e
#            esconde o código de saída de quem escreve.
#   L-TXT    num *_test.sh, grep num script: um argumento do grep que termina
#            em .sh ou passa por scripts/hooks/ (AP-11, ADR 0012): teste de
#            texto do fonte em vez do comportamento.
#
# Como o texto é lido (sem parser de shell): o conteúdo entre aspas simples,
# duplas e $'...' não é código, salvo o $(...) dentro de aspas duplas; o
# comentário vai do # em começo de palavra até o fim da linha; o corpo de
# heredoc é dado. A aspa aberta numa linha continua na seguinte, e a linha
# que termina em \ (fora de aspa simples) ou em | continua na seguinte: o
# comando é analisado inteiro e o achado sai na linha em que ele termina. O
# que fica de fora: o comando montado em variável ou passado a bash -c, sh -c
# ou xargs (ali é texto entre aspas), o grep que lê o script pelo stdin
# (cat x.sh | grep) e o nome do script guardado numa variável no L-TXT.
#
# Saída: `caminho:linha: [L-X] mensagem` e, no fim, `total: N achado(s)`.
# Código 0 sem achado, 1 com achado e 2 quando não conseguiu verificar.
set -euo pipefail
unset CDPATH
export LC_ALL=C

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
root="$(cd -- "$script_dir/.." && pwd -P)"

err() {
  printf 'check-shell-lints: erro: %s\n' "$1" >&2
}

# Escreve uma linha da saída. Stdout fechado ou cheio é incompleto (2), não
# achado (1): sem a saída inteira, nada garante que verificou.
emit() { # <texto>
  printf '%s\n' "$1" || {
    err "não foi possível escrever a saída"
    exit 2
  }
}

# O programa awk mora em scripts/shell-lints/rules.awk e o reconhecimento do
# shell pelo shebang, comum com o gate.sh, em scripts/shell/shebang.sh (ADR
# 0021). Sem eles, nada é verificado.
rules="$script_dir/shell-lints/rules.awk"
for aux in shell-lints/rules.awk shell/shebang.sh; do
  if [[ ! -f "$script_dir/$aux" || -L "$script_dir/$aux" || ! -r "$script_dir/$aux" ]]; then
    err "auxiliar ausente ou ilegível: scripts/$aux; nada foi verificado"
    exit 2
  fi
done
# shellcheck source=/dev/null # biblioteca comum com o gate.sh
source "$script_dir/shell/shebang.sh"

# Arquivos de shell rastreados, como no gate.sh; 2 se o git falha ou um
# shebang não dá para classificar.
shell_files() {
  local list f status
  local -a all=()
  list="$(mktemp)" || return 2
  if ! git -C "$root" ls-files -z > "$list"; then
    rm -f -- "$list"
    err "git ls-files falhou; a lista de arquivos rastreados não é confiável"
    return 2
  fi
  mapfile -d '' -t all < "$list"
  rm -f -- "$list"
  for f in "${all[@]}"; do
    [[ -f "$root/$f" && ! -L "$root/$f" ]] || continue
    case "$f" in
      *.sh | scripts/hooks/*) printf '%s\0' "$f" ;;
      *.go | *.[pP][sS]1 | *.[pP][sS][mM]1 | *.[pP][sS][dD]1) ;;
      *)
        status=0
        (cd -- "$root" && shell_shebang "$f") || status=$?
        if [[ "$status" -eq 0 ]]; then
          printf '%s\0' "$f"
        elif [[ "$status" -eq 2 ]]; then
          err "não foi possível classificar o shebang de $f"
          return 2
        fi
        ;;
    esac
  done
}

main() {
  local listfile out status=0
  local -a files=()
  if [[ "$#" -ne 0 ]]; then
    err "uso: check-shell-lints.sh (sem argumentos)"
    exit 2
  fi
  listfile="$(mktemp)" || exit 2
  if ! shell_files > "$listfile"; then
    rm -f -- "$listfile"
    exit 2
  fi
  mapfile -d '' -t files < "$listfile"
  rm -f -- "$listfile"
  if [[ ${#files[@]} -eq 0 ]]; then
    emit "total: 0 achado(s)"
    exit 0
  fi
  out="$(cd -- "$root" && awk -f "$rules" -- "${files[@]}")" || status=$?
  if [[ "$status" -ne 0 ]]; then
    err "awk falhou (código $status); nada foi verificado"
    exit 2
  fi
  local last="${out##*$'\n'}"
  if [[ ! "$last" =~ ^total:\ [0-9]+\ achado\(s\)$ ]]; then
    err "awk terminou sem a linha total; nada garante que verificou"
    exit 2
  fi
  emit "$out"
  [[ "$last" == "total: 0 achado(s)" ]] || exit 1
}

main "$@"
