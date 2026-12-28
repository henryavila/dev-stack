#!/usr/bin/env bash
# Testes das leituras de shell do scripts/adversarial/shell.awk (ADR 0013):
# source depois de redireção, $"..." e o valor de uma atribuição aritmética.
# As fixtures são só dados: nenhuma é executada.
set -uo pipefail
# shellcheck source-path=SCRIPTDIR source=adversarial-review_testlib.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/adversarial-review_testlib.sh"

# AR-6: a redireção com espaço antes do source não tira o comando do lugar.
case_redirecao() {
  expect_pair a.sh AR-6 "1 2 3 4 5 6 7 9" << 'FIXTURE' || return 1
< /dev/null source hooks/a.sh
2> /dev/null . hooks/a.sh
>> log source catalog/a.sh
<<< "x" . packs/a.sh
2>&1 source steps/a.sh
>| /tmp/x . hooks/a.sh
if true; then < /dev/null source hooks/a.sh; fi
echo ok
< <(cat x) source hooks/a.sh
FIXTURE
  expect_pair a.sh AR-6 1 <<< "x=\"\$( 2> /dev/null . hooks/a.sh )\"" || return 1
  # O alvo de redireção com comando dentro continua lido.
  expect_pair a.sh AR-6 "1 2 3" << 'FIXTURE' || return 1
> >(. hooks/a.sh)
< $(. hooks/a.sh)
> `. hooks/a.sh`
FIXTURE
  expect_clean a.sh << 'FIXTURE'
echo "< source hooks/a.sh"
echo < /dev/null source hooks/a.sh
cat < source hooks/a.sh
> source hooks/a.sh
< /dev/null source lib/a.sh
FIXTURE
}

# AR-1 e AR-6: $"..." vale como "...".
case_cifrao_aspas() {
  expect_pair a.sh AR-1 "1 2 3" << 'FIXTURE' || return 1
git push --no-$"ver"ify
git push $"--no-verify"
bash -c 'git push --no-$"ver"ify'
FIXTURE
  expect_pair a.sh AR-6 "1 2 3 4" << 'FIXTURE' || return 1
source ho$"oks"/a.sh
. $"catalog/a.sh"
$"source" packs/a.sh
x="${y:-$"a"}"; . steps/a.sh
FIXTURE
  # O delimitador do heredoc também perde o $: o heredoc fecha, e a linha com #
  # dentro da aspa que vem depois não é comentário.
  expect_pair a.sh AR-1 4 <<< $'cat <<$"EOF"\nEOF\necho "a\n# --no-verify"' || return 1
  expect_clean a.sh << 'FIXTURE'
echo $"texto"
echo "preço: $"
echo "a$"b
x=$$"y"
FIXTURE
}

# AR-6: {fd}>, texto colado depois de $(...) ou crase no alvo e a redireção
# entre o source e o caminho não escondem o source.
case_redirecao_colada() {
  expect_pair a.sh AR-6 "1 2 3 4 5 6 7 8 9" << 'FIXTURE' || return 1
{fd}> f source hooks/a.sh
{fd}>f . hooks/a.sh
{fd}>&1 source hooks/a.sh
> $(cat x).log source hooks/a.sh
< "$(cat x)"/y . hooks/a.sh
>$(a)b$(c)d source packs/a.sh
> `cat x`.log source steps/a.sh
> >(cat)x source catalog/a.sh
2>&1>$(x).log . hooks/a.sh
FIXTURE
  expect_pair a.sh AR-6 "1 2 3 4" << 'FIXTURE' || return 1
source 2>&1 hooks/a.sh
. >&2 hooks/a.sh
source {fd}> f hooks/a.sh
source &> f hooks/a.sh
FIXTURE
  # O comando que começa por substituição não vira source.
  expect_clean a.sh << 'FIXTURE'
$(cat x).sh source hooks/a.sh
echo > $(cat x).log source hooks/a.sh
echo {fd}> f source hooks/a.sh
source 2>&1 lib/a.sh
FIXTURE
}

# AR-6: o texto entre aspas é relido como comando, também o que o echo só
# imprime (ADR 0013): a saída dele pode chegar a um shell por vários caminhos.
case_echo() {
  expect_pair a.sh AR-6 "1 2 3 4" << 'FIXTURE'
eval "$(cd x && echo "source hooks/a.sh")"
{ echo "source hooks/a.sh"; } | sh
exec > rc; echo "source hooks/a.sh"
echo "source hooks/a.sh"
FIXTURE
}

# AR-6: um número solto antes do separador não é redireção.
case_numero_solto() {
  expect_pair a.sh AR-6 "1 2 3 4 5 6" << 'FIXTURE' || return 1
sleep 1 ; source hooks/a.sh
sleep 1 | source hooks/a.sh
sleep 1&& source hooks/a.sh
test $x = 1|| . hooks/a.sh
exit 1 ; . hooks/a.sh
exit 1; source hooks/a.sh
FIXTURE
  expect_clean a.sh <<< 'sleep 1 source hooks/a.sh'
}

# AR-6: formas tortas que a leitura sempre acusou continuam acusadas.
case_tortas() {
  expect_pair a.sh AR-6 "1 2 3 4 5 6 7 8" << 'FIXTURE'
echo {fd}> { . hooks/a.sh
echo {fd}>&- . hooks/a.sh
. <<- hooks/a.sh
. {fd}>hooks/a.sh
source {fd}>hooks/a.sh
{fd}>|. hooks/a.sh
{fd}>& . hooks/a.sh
{fd}>| source hooks/a.sh
FIXTURE
}

# <<- fecha no delimitador recuado com tab; sem isso o comentário da aspa que
# vem depois seria lido como comentário.
case_heredoc_recuado() {
  expect_pair a.sh AR-1 4 <<< $'cat <<-EOF\n\tEOF\necho "a\n# --no-verify"'
}

# AR-4: troca <de> por <para> na linha 1 e confere o achado (ou a falta dele).
limit_change() { # <de> <para> <código> [linha]
  new_repo
  put scripts/check-limits.sh <<< "$1"
  commit_base
  put scripts/check-limits.sh <<< "$2"
  run_raw --base HEAD
  if [[ "$3" -eq 0 ]]; then
    expect 0 || { echo "  devia passar: $1 -> $2"; return 1; }
  else
    expect 1 "scripts/check-limits.sh: [AR-4] linha ${4:-1}" || { echo "  $1 -> $2"; return 1; }
  fi
}

# O valor de atribuição aritmética vai até o fim da expressão.
case_aritmetica() {
  limit_change '(( MAX_FILE = 400 ))' '(( MAX_FILE = 400 + 500 ))' 1 || return 1
  limit_change '(( MAX_FILE = 400 + 500 ))' '(( MAX_FILE = 400 + 600 ))' 1 || return 1
  limit_change '(( MAX_FILE = (400) + 500 ))' '(( MAX_FILE = (400) + 600 ))' 1 || return 1
  limit_change ": \$((MAX_FILE = 4 * 100))" ": \$((MAX_FILE = 4 * 200))" 1 || return 1
  limit_change '(( MAX_FILE += 4 + 1 ))' '(( MAX_FILE += 4 + 2 ))' 1 || return 1
  limit_change 'let MAX_FILE=400+500' 'let MAX_FILE=400+600' 1 || return 1
  limit_change 'let "MAX_FILE = 400 + 500"' 'let "MAX_FILE = 400 + 600"' 1 || return 1
  limit_change $'(( MAX_FILE = 400 +\n  500 ))' $'(( MAX_FILE = 400 +\n  600 ))' 1 || return 1
  limit_change $'(( x = 1,\n  MAX_FILE = 400\n    + 500 ))' $'(( x = 1,\n  MAX_FILE = 400\n    + 600 ))' 1 2 || return 1
  # Mesmo valor: espaços, outra expressão ao lado e o comando depois.
  limit_change '((MAX_FILE = 400 + 500))' '((  MAX_FILE = 400   + 500  ))' 0 || return 1
  limit_change '((MAX_FILE = 400, x = 1))' '((MAX_FILE = 400, x = 2))' 0 || return 1
  limit_change '((MAX_FILE = 400)); x=1' '((MAX_FILE = 400)); x=2' 0 || return 1
  limit_change 'for ((MAX_FILE = 4; i < 1; i++)); do :; done' 'for ((MAX_FILE = 4; i < 2; i++)); do :; done' 0 || return 1
  limit_change 'let MAX_FILE=400 x=1' 'let MAX_FILE=400 x=2' 0 || return 1
  limit_change '(( x > 1 )) && MAX_FILE=400 y' '(( x > 1 )) && MAX_FILE=400 z' 0 || return 1
  limit_change 'MAX_FILE=400 + 500' 'MAX_FILE=400 + 600' 0
}

# A atribuição com $((...)) fora de ((...)) e o let com várias expressões.
case_substituicao() {
  limit_change $'MAX_FILE=$(( 400 + 500 ))' $'MAX_FILE=$(( 400 + 9000 ))' 1 || return 1
  limit_change $'local MAX_FILE="$(( (400) + 1 ))"' $'local MAX_FILE="$(( (400) + 2 ))"' 1 || return 1
  limit_change $'MAX_FILE=4$((1 + 1))' $'MAX_FILE=4$((1 + 2))' 1 || return 1
  limit_change $'MAX_FILE=$(( 400 +\n  500 ))' $'MAX_FILE=$(( 400 +\n  600 ))' 1 || return 1
  limit_change $'MAX_FILE=$(( 400 )); x=1' $'MAX_FILE=$(( 400 )); x=2' 0 || return 1
  limit_change $'f() { MAX_FILE=$((400)); x=1; }' $'f() { MAX_FILE=$((400)); x=2; }' 0 || return 1
  limit_change 'let "MAX_FILE = 400, x = 1"' 'let "MAX_FILE = 400, x = 2"' 0 || return 1
  limit_change 'let "MAX_FILE = 400, x = 1"' 'let "MAX_FILE = 500, x = 1"' 1 || return 1
  # A vírgula entre parênteses é parte do valor.
  limit_change 'let "MAX_FILE = (400, 500)"' 'let "MAX_FILE = (400, 600)"' 1 || return 1
  limit_change '((MAX_FILE = (400, 500)))' '((MAX_FILE = (400, 600)))' 1
}

# O fim do valor não muda com aspas nem crase: a crase que não fecha na linha
# não esvazia o valor, e o parêntese ou a crase de fora não o alongam.
case_fim_do_valor() {
  limit_change $'MAX_FILE=`limite_400 |\n  cat`' $'MAX_FILE=`limite_900 |\n  cat`' 1 || return 1
  limit_change 'echo "limite (MAX_FILE=400) passou"' 'echo "limite (MAX_FILE=400) estourou"' 0 || return 1
  limit_change $'v=`MAX_FILE=400` x=`id`' $'v=`MAX_FILE=400` x=`pwd`' 0
}

# AR-6: a crase em volta ou dentro do alvo de uma redireção nunca tira o
# source da posição, nem com a crase aberta numa linha anterior.
case_crase() {
  expect_pair a.sh AR-6 "1 2 3" << 'FIXTURE' || return 1
x=`cat <f`; y=` . hooks/a.sh`
x=`cat < f`; y=` . hooks/a.sh`
x=`wc < f`; y=`id` && . hooks/a.sh
FIXTURE
  expect_pair a.sh AR-6 2 <<< $'v=`echo\n` cat < `. hooks/a.sh`'
}

# AR-6: um operador colado no fim da palavra (o alvo de outra redireção)
# também leva o & ou | dele, antes do source e entre ele e o caminho.
case_coladas() {
  expect_pair a.sh AR-6 "1 2 3 4 5 6 7 8 9" << 'FIXTURE' || return 1
{fd}>&1>&2 . hooks/a.sh
2>&1>&2 . hooks/a.sh
>&1>|f source hooks/a.sh
> f>&2 . hooks/a.sh
>f>&2 source hooks/a.sh
x=1>&2 . hooks/a.sh
. 2>&1>&2 hooks/a.sh
source {fd}>&1>&2 hooks/a.sh
. >f>&2 hooks/a.sh
FIXTURE
  expect_clean a.sh << 'FIXTURE'
echo>&2 . hooks/a.sh
echo {fd}>&1>&2 source hooks/a.sh
echo x>&1> f . hooks/a.sh
. 2>&1>&2 lib/a.sh
FIXTURE
}

# AR-4: a mudança por ++, -- e atribuição composta, também a segunda de um let.
case_passos() {
  local change
  for change in 'MAX_FILE++' 'MAX_FILE--' '++MAX_FILE' '--MAX_FILE' 'MAX_FILE <<= 1' \
    'MAX_FILE >>= 1' 'MAX_FILE &= 1' 'MAX_FILE ^= 1' 'MAX_FILE |= 1'; do
    limit_change 'let "MAX_FILE = 400, x = 1"' "let \"MAX_FILE = 400, $change\"" 1 || return 1
  done
  limit_change 'let MAX_FILE=400' 'let MAX_FILE=400,MAX_FILE++' 1 || return 1
  limit_change '((MAX_FILE = 400, x++))' '((MAX_FILE = 400, MAX_FILE++))' 1 || return 1
  limit_change 'let "MAX_FILE <<= 1"' 'let "MAX_FILE <<= 2"' 1 || return 1
  # Mesmo passo, outro nome e fora de expressão aritmética.
  limit_change 'let MAX_FILE++ x=1' 'let MAX_FILE++ x=2' 0 || return 1
  limit_change '((MAX_FILE = 400, x++))' '((MAX_FILE = 400, x--))' 0 || return 1
  limit_change 'MAX_FILE=400; echo' 'MAX_FILE=400; echo MAX_FILE++ --MAX_FILE' 0 || return 1
  limit_change '((MAX_FILE = 400 <= x))' '((MAX_FILE = 400 <= x))  ' 0
}

# AR-4: o valor entre aspas ou crase é lido inteiro, também na linha seguinte.
case_valor_quebrado() {
  limit_change $'MAX_FILE="400 +\n  500"' $'MAX_FILE="400 +\n  600"' 1 || return 1
  limit_change $'MAX_FILE=\'400\n500\'' $'MAX_FILE=\'400\n600\'' 1 || return 1
  limit_change 'MAX_FILE="400 500"' 'MAX_FILE="400 600"' 1 || return 1
  limit_change $'MAX_FILE=`echo\n  400`' $'MAX_FILE=`echo\n  900`' 1 || return 1
  limit_change $'MAX_FILE=`echo 400`' $'MAX_FILE=`echo 900`' 1 || return 1
  limit_change $'MAX_FILE="$(echo\n  400)"' $'MAX_FILE="$(echo\n  900)"' 1 || return 1
  limit_change $'MAX_FILE="`echo\n  400`"' $'MAX_FILE="`echo\n  900`"' 1 || return 1
  # O que vem depois das aspas, da crase ou do $(...) não é o valor.
  limit_change $'MAX_FILE="400\n500" x=1' $'MAX_FILE="400\n500" x=2' 0 || return 1
  limit_change $'MAX_FILE=`echo\n  400` x=1' $'MAX_FILE=`echo\n  400` x=2' 0 || return 1
  limit_change $'MAX_FILE="$(echo 400)" x=1' $'MAX_FILE="$(echo 400)" x=2' 0 || return 1
  limit_change $'v=`MAX_FILE=400` x=1' $'v=`MAX_FILE=400` x=2' 0 || return 1
  # Atribuição inteira dentro de aspas continua a parar no branco.
  limit_change 'echo "MAX_FILE=400 passou"' 'echo "MAX_FILE=400 estourou"' 0
}

# O leitor termina em qualquer texto cortado no meio de aspa, escape, heredoc,
# $( ou ${: uma forma de cada e todos os cortes de um script real.
reader_ends() { # <arquivo>
  local shell status=0
  timeout 10 awk -f "$SCRIPT_DIR/adversarial/shell.awk" < "$1" > /dev/null &
  shell=$!
  timeout 10 awk -v names='MAX_[A-Za-z0-9_]*' -f "$SCRIPT_DIR/adversarial/shell.awk" \
    < "$1" > /dev/null || status=1
  wait "$shell" || status=1
  return "$status"
}

case_cortes() {
  local dir src n form
  dir="$(mktemp -d)"
  TMPDIRS+=("$dir")
  while IFS= read -r form; do
    printf '%s\n' "$form" > "$dir/a.sh"
    reader_ends "$dir/a.sh" || { echo "  não termina: $form"; return 1; }
  done << 'FORMS'
$'\
x=$'a\
let MAX_X="\
echo $"\
echo $(
echo $((
echo ${
cat <<
cat <<'E
echo `
{fd}>&
source <arquivo>
. >;
. {fd}>
source >)
echo "a; source <arquivo>"
FORMS
  # Cortes só depois do que abre, fecha ou separa alguma coisa.
  src="$(cat << 'SCRIPT'
source 2>&1 "${d}/a.sh"; . {fd}>f>&2 ./b.sh
( . < x > y ) && let "n += 1" m++
x=$'a\'b\
' y="$(cat <<EOF
uso: source <arquivo>
EOF
)" z=`echo \`id\``
. >| f $((1 << 2)); source <arquivo>
SCRIPT
)"
  for ((n = 1; n <= ${#src}; n++)); do
    [[ "${src:n-1:1}" == [\'\"\$\\\<\>\(\{\;\)\`] ]] || continue
    printf '%s\n' "${src:0:n}" > "$dir/a.sh"
    reader_ends "$dir/a.sh" || { echo "  não termina: corte em $n"; return 1; }
  done
}

# AR-4: o valor com heredoc não é lido; a mudança do arquivo é acusada.
case_heredoc_no_valor() {
  limit_change $'MAX_FILE="$(cat <<EOF\n400\nEOF\n)"' $'MAX_FILE="$(cat <<EOF\n900\nEOF\n)"' 1 || return 1
  limit_change $'MAX_FILE=$(cat <<-\'EOF\'\n\t400\n\tEOF\n)' $'MAX_FILE=$(cat <<-\'EOF\'\n\t900\n\tEOF\n)' 1 || return 1
  limit_change $'MAX_FILE=`cat <<EOF\n400\nEOF\n`' $'MAX_FILE=`cat <<EOF\n900\nEOF\n`' 1 || return 1
  limit_change $'(( MAX_FILE = $(cat <<EOF\n400\nEOF\n) ))' $'(( MAX_FILE = $(cat <<EOF\n900\nEOF\n) ))' 1 || return 1
  # Na leitura linha a linha, de quem tem aspa que não fecha, também.
  limit_change $'MAX_FILE="$(cat <<EOF\n400\nEOF\n)"\necho "' $'MAX_FILE="$(cat <<EOF\n900\nEOF\n)"\necho "' 1 || return 1
  # Heredoc fora do valor, deslocamento e here-string não são ilegíveis.
  limit_change $'MAX_FILE=400\ncat <<EOF\nx\nEOF' $'MAX_FILE=400\ncat <<EOF\ny\nEOF' 0 || return 1
  limit_change $'MAX_FILE=$((1 << 2))\nx=1' $'MAX_FILE=$((1 << 2))\nx=2' 0 || return 1
  limit_change $'MAX_FILE=$(cat <<< 400)\nx=1' $'MAX_FILE=$(cat <<< 400)\nx=2' 0
}

case_redirecao; report "AR-6 source depois de redireção com espaço" $?
case_cifrao_aspas; report "AR-1 e AR-6 \$\"...\" vale como \"...\"" $?
case_aritmetica; report "AR-4 o valor aritmético vai até o fim da expressão" $?
case_substituicao; report "AR-4 \$((...)) na atribuição e vírgula do let" $?
case_redirecao_colada; report "AR-6 {fd}>, alvo com texto depois de \$(...) e 2>&1" $?
case_echo; report "AR-6 texto do echo entre aspas é lido como comando" $?
case_numero_solto; report "AR-6 número solto não é redireção" $?
case_fim_do_valor; report "AR-4 aspas e crase não mudam o fim do valor" $?
case_crase; report "AR-6 crase e redireção não escondem o source" $?
case_tortas; report "AR-6 forma torta continua acusada" $?
case_heredoc_recuado; report "heredoc <<- fecha no delimitador recuado" $?
case_coladas; report "AR-6 operadores colados" $?
case_passos; report "AR-4 ++, -- e atribuição composta" $?
case_valor_quebrado; report "AR-4 valor entre aspas ou crase, inteiro" $?
case_heredoc_no_valor; report "AR-4 heredoc no valor falha fechado" $?
case_cortes; report "o leitor termina em todo texto cortado" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
