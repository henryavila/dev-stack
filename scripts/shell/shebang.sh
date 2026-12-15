# shellcheck shell=bash
# Biblioteca comum, carregada por `source` pelo gate.sh (que arquivo vai para
# o shellcheck) e pelo check-limits.sh (que arquivo sem .sh é medido como
# shell). Os dois reconhecem o shell pelo shebang com esta mesma função; não é
# ponto de entrada (ADR 0021).
#
# shell_shebang <arquivo>: 0 se a primeira linha é shebang de shell, 1 se não
# é (ou se o arquivo é symlink ou não existe) e 2 se o arquivo não pode ser
# lido (quem chama sai 2: nada garante o que ele é).
#
# Regras (ADR 0015):
#   - a primeira linha é lida até 8.192 bytes, sem BOM UTF-8 no começo, sem
#     CR no fim e sem bytes nulos; ela começa com `#!`;
#   - o comando é a primeira palavra depois do `#!`, com qualquer caminho;
#     sendo `env`, as opções (`-S`, `-Sbash`, `--split-string=`, `-i`, `-0`,
#     `-u NOME`, `-C pasta` e as formas longas) e as atribuições `VAR=valor`
#     são puladas até o comando;
#   - comando sh, bash, dash ou ksh (os shells do shellcheck) é shell; zsh,
#     fish, csh e tcsh não são (o shellcheck não os lê);
#   - o que não dá para classificar com segurança (outra opção do env, env
#     sem comando, outro nome com "sh", como ksh93 ou mksh) é shell se tem
#     "sh": falha para o lado mais estrito.

shell_shebang() { # <arquivo>
  local first="" rest cmd i=0
  local -a w=()
  [[ -f "$1" && ! -L "$1" ]] || return 1
  [[ -r "$1" ]] || return 2
  IFS= read -r first < <(head -c 8192 -- "$1" 2>/dev/null) || :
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
        -S | --split-string | -i | -0 | -v | - | -- | --ignore-environment | --null | --debug)
          i=$((i + 1))
          ;;
        -u | -C | --unset | --chdir) i=$((i + 2)) ;;
        -S?*) w[i]="${w[i]#-S}" ;;
        --split-string=?*) w[i]="${w[i]#--split-string=}" ;;
        -u?* | -C?* | --unset=* | --chdir=*) i=$((i + 1)) ;;
        -*) break ;;
        *=*) i=$((i + 1)) ;;
        *)
          cmd="${w[i]##*/}"
          break
          ;;
      esac
    done
    [[ -n "$cmd" ]] || { [[ "$rest" == *sh* ]]; return; }
  fi
  case "$cmd" in
    sh | bash | dash | ksh) return 0 ;;
    zsh | fish | csh | tcsh) return 1 ;;
    *sh*) return 0 ;;
  esac
  return 1
}
