#!/bin/sh
# Guarda o bloco do devstack e a unit que o repõe no /etc/hosts (ADR 0029, item
# 8). Roda como root, pelo EditHosts, com o texto na linha de comando.
#   $1 a raiz do sistema, vazia fora dos testes
#   $2 o texto da devstack-hosts.service   $3 o texto do restore.sh
# O bloco vem pela entrada. Vazio, a unit e os arquivos saem.
set -eu
umask 022
dir=$1/etc/devstack
units=$1/etc/systemd/system
unit=devstack-hosts.service

# O arquivo só aparece no lugar com o conteúdo inteiro.
put() { # <arquivo> <texto>
  printf '%s' "$2" > "$1.novo"
  mv -fT -- "$1.novo" "$1"
}

block=$(cat)
if [ -z "$block" ]; then
  # Sem o systemctl disable: numa distro sem systemd, isto tem de ir até o fim.
  rm -f -- "$units/multi-user.target.wants/$unit" "$units/$unit" "$dir/hosts.sh" "$dir/hosts.bloco"
  if [ -d "$1/run/systemd/system" ]; then systemctl daemon-reload; fi
  exit 0
fi

# Quem escreve na pasta escolheria o que a unit roda como root.
[ -d "$dir" ] || mkdir -- "$dir"
case $(stat -c '%u:%A' -- "$dir") in
  "$(id -u):d"????-??-?) ;;
  *)
    echo "$dir tem de ser uma pasta de root, sem escrita para grupo ou outros" >&2
    exit 1
    ;;
esac
put "$dir/hosts.sh" "$3"
put "$dir/hosts.bloco" "$block
"
put "$units/$unit" "$2"
systemctl enable "$unit"
