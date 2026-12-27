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

case_redirecao; report "AR-6 source depois de redireção com espaço" $?
case_cifrao_aspas; report "AR-1 e AR-6 \$\"...\" vale como \"...\"" $?
case_aritmetica; report "AR-4 o valor aritmético vai até o fim da expressão" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
