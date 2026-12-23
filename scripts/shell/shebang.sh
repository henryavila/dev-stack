# shellcheck shell=bash
# Biblioteca comum, carregada por `source` pelo gate.sh (que arquivo vai para
# o shellcheck), pelo check-limits.sh (que arquivo sem .sh é medido como
# shell) e pelo check-governance.sh (em que arquivo o R3 procura a
# diretiva do shellcheck, ADR 0017). Os três reconhecem o shell pelo
# shebang com esta mesma função; não é ponto de entrada (ADR 0021).
#
# shell_shebang <arquivo>: 0 se a primeira linha é shebang de shell, 1 se não
# é (ou se o arquivo é symlink ou não existe) e 2 quando não dá para saber:
# arquivo que não pode ser lido ou env com opção desconhecida. Quem chama
# sai 2 (incompleto).
#
# Regras (ADR 0015):
#   - a primeira linha é lida até 8.192 bytes, sem BOM UTF-8 no começo, sem
#     CR no fim e sem bytes nulos; ela começa com `#!`;
#   - o comando é a primeira palavra depois do `#!`, com qualquer caminho;
#     sendo `env`, as opções do env do GNU coreutils e as atribuições
#     `VAR=valor` são puladas até o comando; opção que esta função não
#     conhece dá 2;
#   - shell é um nome da lista fechada SHELL_SHEBANG_NAMES, os shells que
#     o shellcheck fixado lê (o --help lista sh, bash, dash, ksh e busybox;
#     oksh e bats ele aceita sem aviso, e ash ele lê como dash, com o aviso
#     SC2187), seguido ou não de versão (`-`opcional e [0-9][0-9.-]*, como
#     bash5, bash-5.2, ksh93, ksh2020) e/ou de `.exe` (sh.exe), ou
#     `busybox sh`; qualquer outro interpretador (pwsh, zsh, xonsh,
#     python3...) não é.

SHELL_SHEBANG_NAMES=(sh bash dash ash ksh oksh bats)

shell_shebang() { # <arquivo>
  local first="" data="" rest cmd base name i=0
  local -a w=()
  [[ -f "$1" && ! -L "$1" ]] || return 1
  [[ -r "$1" ]] || return 2
  data="$(head -c 8192 -- "$1" 2>/dev/null | LC_ALL=C tr -d '\000')" || :
  first="${data%%$'\n'*}"
  first="${first#$'\xef\xbb\xbf'}"
  first="${first%$'\r'}"
  [[ "$first" == '#!'* ]] || return 1
  rest="${first#??}"
  read -r -a w <<< "$rest" || :
  [[ ${#w[@]} -gt 0 ]] || return 1
  cmd="${w[0]##*/}"
  if [[ "$cmd" == env ]]; then
    i=1
    cmd=""
    while [[ $i -lt ${#w[@]} ]]; do
      case "${w[i]}" in
        -S | --split-string | -i | --ignore-environment | -0 | --null | -v | --debug | \
          --list-signal-handling | --default-signal | --default-signal=* | --ignore-signal | \
          --ignore-signal=* | --block-signal | --block-signal=* | - | --)
          i=$((i + 1))
          ;;
        -u | -C | --unset | --chdir) i=$((i + 2)) ;;
        -S?*) w[i]="${w[i]#-S}" ;;
        --split-string=?*) w[i]="${w[i]#--split-string=}" ;;
        -u?* | -C?* | --unset=?* | --chdir=?*) i=$((i + 1)) ;;
        -*) return 2 ;;
        *=*) i=$((i + 1)) ;;
        *)
          cmd="${w[i]##*/}"
          break
          ;;
      esac
    done
    [[ -n "$cmd" ]] || return 1
  fi
  if [[ "$cmd" == busybox ]]; then
    [[ "${w[i + 1]:-}" == sh ]]
    return
  fi
  base="${cmd%.exe}"
  for name in "${SHELL_SHEBANG_NAMES[@]}"; do
    [[ "$base" != "$name" && ! "$base" =~ ^$name-?[0-9][0-9.-]*$ ]] || return 0
  done
  return 1
}
