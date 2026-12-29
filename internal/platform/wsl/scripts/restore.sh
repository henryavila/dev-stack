#!/bin/sh
# Repõe no arquivo hosts o bloco do devstack, se ele falta: o WSL refaz o
# arquivo a cada início (ADR 0029, item 8). É o que a devstack-hosts.service roda.
#   $1 o arquivo hosts   $2 o bloco guardado pelo keep.sh
# O que já está no arquivo não muda. Bloco pela metade, nele ou no guardado, é
# erro, sem escrever. Arquivo que é link também, se o bloco falta.
set -eu
umask 022

fail() {
  echo "devstack-hosts: $1: rode devstack install" >&2
  exit 1
}

[ -e "$2" ] || exit 0
block=$(cat -- "$2")
case $block in
  "# devstack:begin
"*"
# devstack:end") ;;
  *) fail "o bloco guardado em $2 está pela metade" ;;
esac

# Os marcadores, na ordem: fim antes do começo também é bloco pela metade.
marks=
if [ -e "$1" ]; then
  marks=$(sed -n -e 's/^[[:space:]]*# devstack:begin[[:space:]]*$/begin/p' \
    -e 's/^[[:space:]]*# devstack:end[[:space:]]*$/end/p' -- "$1")
fi
case $marks in
  "") ;;
  "begin
end") exit 0 ;;
  *) fail "o bloco do devstack em $1 está pela metade" ;;
esac

# Um link pode levar a uma pasta de outra conta, e o root escreveria onde ela
# mandasse. Sem link, a cópia nasce ao lado do arquivo, com nome novo.
[ ! -L "$1" ] || fail "$1 é um link, e o bloco não foi reposto"
new=$(mktemp -- "$1.XXXXXX")
trap 'rm -f -- "$new"' EXIT
if [ -e "$1" ]; then cp -p -- "$1" "$new"; else chmod 0644 "$new"; fi

# Num arquivo sem quebra no fim, a de antes do bloco é dele, e ele fica sem a
# última: é a forma que o devstack lê e desfaz.
if [ -n "$(tail -c 1 -- "$new")" ]; then
  printf '\n%s' "$block" >> "$new"
else
  printf '%s\n' "$block" >> "$new"
fi
mv -fT -- "$new" "$1"
