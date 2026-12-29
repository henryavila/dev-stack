#!/bin/sh
# Repõe no arquivo hosts o bloco do devstack, se ele falta: o WSL refaz o
# arquivo a cada início (ADR 0029, item 8). É o que a devstack-hosts.service roda.
#   $1 o arquivo hosts   $2 o bloco guardado pelo keep.sh
# O que já está no arquivo não muda. Bloco pela metade, nele ou no guardado, é
# erro, sem escrever.
set -eu
umask 022

fail() {
  echo "devstack-hosts: $1: rode devstack install" >&2
  exit 1
}

count() {
  grep -cE "^[[:space:]]*# devstack:$1[[:space:]]*\$" "$hosts" || [ "$?" -eq 1 ]
}

[ -e "$2" ] || exit 0
block=$(cat -- "$2")
case $block in
  "# devstack:begin
"*"
# devstack:end") ;;
  *) fail "o bloco guardado em $2 está pela metade" ;;
esac

hosts=$(readlink -f -- "$1")
[ -e "$hosts" ] || : > "$hosts"
begins=$(count begin)
ends=$(count end)
case "$begins $ends" in
  "0 0") ;;
  "1 1") exit 0 ;;
  *) fail "o bloco do devstack em $1 está pela metade" ;;
esac

# Num arquivo sem quebra no fim, a de antes do bloco é dele, e ele fica sem a
# última: é a forma que o devstack lê e desfaz.
cp -p -- "$hosts" "$hosts.devstack"
if [ -n "$(tail -c 1 -- "$hosts")" ]; then
  printf '\n%s' "$block" >> "$hosts.devstack"
else
  printf '%s\n' "$block" >> "$hosts.devstack"
fi
mv -f -- "$hosts.devstack" "$hosts"
