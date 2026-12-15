#!/usr/bin/env bash
# Testes de comportamento de scripts/check-limits.sh sobre o que a
# tokenização do PowerShell não sabe medir e por isso vira achado: chaves
# sem par, subexpressão em string, aspas tipográficas, class, workflow e
# configuration (também depois de atributo), `#` colado em token, função
# pelo drive function: e fim de linha CR sem LF. Cada caso monta um repositório
# git temporário e gera as fixtures; nenhuma é versionada.
# shellcheck disable=SC2016 # as fixtures são PowerShell literal: $ não expande
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-limits.sh"

REPO=""
TMPDIRS=()
OUT=""
STATUS=0
FAILED=0

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  if [ ${#TMPDIRS[@]} -gt 0 ]; then
    for d in "${TMPDIRS[@]}"; do
      rm -rf "$d"
    done
  fi
}
trap cleanup EXIT

new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
  git -C "$REPO" config core.autocrlf false
}

run_check() {
  git -C "$REPO" add -A
  STATUS=0
  OUT="$(cd "$REPO" && bash "$CHECK" 2>/dev/null)" || STATUS=$?
}

# Escreve $1 linhas de corpo indentado no stdout.
body() {
  awk -v n="$1" 'BEGIN { for (i = 1; i <= n; i++) print "  " i }'
}

expect() {
  [ "$STATUS" -eq "$1" ] || { printf '  código esperado %s, obtido %s\n' "$1" "$STATUS"; return 1; }
  [ "$OUT" = "$2" ] || { printf '  esperado: %q\n  obtido:   %q\n' "$2" "$OUT"; return 1; }
}

report() {
  if [ "$2" -eq 0 ]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

# F02a: } sem par e { que sobra no fim do arquivo são achado, na linha da
# chave; chaves equilibradas, não.
case_chaves_desbalanceadas() {
  new_repo
  printf '}\nfunction Get-A {\n  1\n}\n' > "$REPO/a.ps1"
  printf 'function Get-B {\n  1\n' > "$REPO/b.ps1"
  printf '$x = @{\n  a = 1\n}\n$y = @{\n' > "$REPO/c.ps1"
  printf 'function Get-D { @{ a = 1 } }\n$z = @{ b = @{ c = 2 } }\n' > "$REPO/d.ps1"
  run_check
  expect 1 "a.ps1:1: chaves desbalanceadas (forma não reconhecida)"$'\n'"b.ps1:1: chaves desbalanceadas (forma não reconhecida)"$'\n'"c.ps1:4: chaves desbalanceadas (forma não reconhecida)"$'\n'"total: 3 achado(s)"
}

# F02b: string de aspas duplas ou here-string @"..."@ com $( é achado na
# linha dela; $ sem parêntese, $( escapado por crase e $( em aspas simples,
# não.
case_subexpressao() {
  new_repo
  printf 'function Get-A {\n  "$(" } ")"\n}\n' > "$REPO/a.ps1"
  printf '$t = @"\nvalor $(1 + 1)\n"@\n' > "$REPO/b.ps1"
  printf 'function Get-C {\n  "custo: $a (b)"\n  "`$(nada)"\n  '"'"'$(literal)'"'"'\n}\n' > "$REPO/c.ps1"
  run_check
  expect 1 "a.ps1:2: subexpressão em string não analisável"$'\n'"a.ps1:3: chaves desbalanceadas (forma não reconhecida)"$'\n'"b.ps1:2: subexpressão em string não analisável"$'\n'"total: 3 achado(s)"
}

# F02c: aspas tipográficas fora de comentário são achado (em código, em
# string e em here-string); em comentário, não.
case_aspas_tipograficas() {
  new_repo
  printf 'function Get-A {\n  Write-Output \342\200\234}\342\200\235\n}\n' > "$REPO/a.ps1"
  printf "\$b = 'x\342\200\231y'\n\$c = \"\342\200\236\"\n\$d = @'\n\342\200\230\n'@\n" > "$REPO/b.ps1"
  printf '# \342\200\234}\342\200\235\n<# \342\200\230 #>\nfunction Get-C {\n  1 # \342\200\231\n}\n' > "$REPO/c.ps1"
  run_check
  expect 1 "a.ps1:2: aspas tipográficas não analisáveis"$'\n'"a.ps1:3: chaves desbalanceadas (forma não reconhecida)"$'\n'"b.ps1:1: aspas tipográficas não analisáveis"$'\n'"b.ps1:2: aspas tipográficas não analisáveis"$'\n'"b.ps1:4: aspas tipográficas não analisáveis"$'\n'"total: 5 achado(s)"
}

# F04: class, workflow e configuration (sem caixa) no começo de instrução são
# forma não reconhecida; a palavra em variável, comando ou argumento, não.
case_class_workflow_configuration() {
  new_repo
  printf 'class Foo {\n  [int] Bar() {\n    return 1\n  }\n}\n' > "$REPO/a.ps1"
  printf 'Workflow W {\n  1\n}\n; CONFIGURATION Cfg {\n  1\n}\n' > "$REPO/b.ps1"
  { printf '$class = 1\nGet-Class\nWrite-Output class workflow\nfunction Get-C {\n'; body 60; printf '}\n'; } > "$REPO/c.ps1"
  run_check
  expect 1 "a.ps1:1: forma não reconhecida (class/workflow/configuration)"$'\n'"b.ps1:1: forma não reconhecida (class/workflow/configuration)"$'\n'"b.ps1:4: forma não reconhecida (class/workflow/configuration)"$'\n'"total: 3 achado(s)"
}

# CR sem LF: o arquivo inteiro vira uma linha e escaparia dos limites; é
# achado na primeira linha com CR que não é o do fim (CRLF não é), em .ps1 e
# em .go.
case_cr_sem_lf() {
  new_repo
  { printf 'function Get-A {\r'; awk 'BEGIN { for (i = 1; i <= 500; i++) printf "  %d\r", i }'; printf '}\r'; } > "$REPO/a.ps1"
  printf '1\n2\r3\n' > "$REPO/b.ps1"
  printf 'package a\r\rfunc A() {}\r' > "$REPO/a.go"
  { printf 'function Get-D {\r\n'; body 60 | sed 's/$/\r/'; printf '}\r\n'; } > "$REPO/d.ps1"
  run_check
  expect 1 "a.go:1: fim de linha CR sem LF"$'\n'"a.ps1:1: fim de linha CR sem LF"$'\n'"b.ps1:2: fim de linha CR sem LF"$'\n'"total: 3 achado(s)"
}

# `#` colado no fim de um token (`a#b`) não é comentário no PowerShell, mas
# em `$a#b` é: a tokenização não sabe qual dos dois e acusa, em vez de esconder
# a chave que vem depois (aqui a de Get-A, que tem 63 linhas). O mesmo vale
# para `<#`. `#` no começo da linha ou depois de branco, ; , = | & ( ) { }
# é comentário e não é achado.
case_hash_no_token() {
  new_repo
  { printf 'function Get-A {\n  Write-Output a#b {\n    1\n  }\n'; body 60; printf '  Write-Output c#d }\n'; } > "$REPO/a.ps1"
  printf '# c {\nfunction Get-B { # c {\n  1;# c }\n  (1)# c {\n  $x = 1,# c }\n  $y =# c {\n  1|# c }\n}# c }\n' > "$REPO/b.ps1"
  printf 'Write-Output a<# x #>\n' > "$REPO/c.ps1"
  run_check
  expect 1 "a.ps1:2: # colado em token (forma não reconhecida)"$'\n'"a.ps1:65: # colado em token (forma não reconhecida)"$'\n'"c.ps1:1: # colado em token (forma não reconhecida)"$'\n'"total: 3 achado(s)"
}

# class depois de um atributo (`[DscResource()] class X {`, com ou sem
# espaço) também é forma não reconhecida: os métodos não são medidos.
case_class_com_atributo() {
  new_repo
  { printf '[DscResource()] class X {\n  [void] Set() {\n'; body 61; printf '  }\n}\n'; } > "$REPO/a.ps1"
  printf '[DscResource()]class Y {\n  [int] $n\n}\n' > "$REPO/b.ps1"
  run_check
  expect 1 "a.ps1:1: forma não reconhecida (class/workflow/configuration)"$'\n'"b.ps1:1: forma não reconhecida (class/workflow/configuration)"$'\n'"total: 2 achado(s)"
}

# Função definida pelo drive function: (`${function:X} = {` e
# `$function:X = {`) é medida como função. Outra escrita no drive
# (Set-Item, atribuição sem `{` na mesma linha) é forma não reconhecida; ler
# `$function:X` não é.
case_drive_function() {
  new_repo
  {
    printf '${function:Get-A} = {\n'; body 61; printf '}\n'
    printf '$Function:Get-B = {\n'; body 61; printf '}\n'
    printf '${function:Get-C} = { 1 }\nSet-Item function:Get-D {\n  1\n}\n& $function:Get-C\n'
    printf '$function:Get-E = $function:Get-C\n${function:Get-F} =\n{ 1 }\n$function:Get-G += { 1 }\n'
    printf '$myfunction:x = 1\nGet-Thing -function:1\n'
  } > "$REPO/a.ps1"
  { printf '${function:Get-H} = {\n'; body 60; printf '}\n'; } > "$REPO/b.ps1"
  run_check
  expect 1 "a.ps1:1: função Get-A com 61 linhas no corpo (limite 60)"$'\n'"a.ps1:64: função Get-B com 61 linhas no corpo (limite 60)"$'\n'"a.ps1:128: definição de função em forma não reconhecida"$'\n'"a.ps1:132: definição de função em forma não reconhecida"$'\n'"a.ps1:133: definição de função em forma não reconhecida"$'\n'"a.ps1:135: definição de função em forma não reconhecida"$'\n'"total: 6 achado(s)"
}

# F04 da revisão: ler o drive function: sem `$` (Test-Path, Get-ChildItem,
# Remove-Item) não define função e não é achado; escrever é forma não
# reconhecida: atribuição sem `{` na mesma linha, `+=`, e Set-Item ou
# New-Item (também os apelidos si e ni) com function: como alvo.
case_drive_leitura() {
  new_repo
  printf 'Test-Path function:Get-Foo\nGet-ChildItem Function:\nRemove-Item function:\\Get-Foo\n' > "$REPO/a.ps1"
  {
    printf '$function:Get-A =\n{ 1 }\n${function:Get-B} = $x\n$function:Get-C += { 1 }\n'
    printf 'Set-Item function:Get-D { 1 }\nNew-Item -Path function:Get-E -Value { 1 }\n'
    printf 'si function:Get-F { 1 }\nni Function:\\Get-G -Value { 1 }\n'
  } > "$REPO/b.ps1"
  run_check
  local l want=""
  for l in 1 3 4 5 6 7 8; do
    want+="b.ps1:$l: definição de função em forma não reconhecida"$'\n'
  done
  expect 1 "${want}total: 7 achado(s)"
}

case_chaves_desbalanceadas; report "F02a chaves desbalanceadas no .ps1" $?
case_subexpressao; report "F02b subexpressão em string do .ps1" $?
case_aspas_tipograficas; report "F02c aspas tipográficas no .ps1" $?
case_class_workflow_configuration; report "F04 class, workflow e configuration no .ps1" $?
case_cr_sem_lf; report "CR sem LF no .ps1 e no .go" $?
case_hash_no_token; report "# colado em token no .ps1" $?
case_class_com_atributo; report "class depois de atributo no .ps1" $?
case_drive_function; report "função pelo drive function: no .ps1" $?
case_drive_leitura; report "F04 leitura do drive function: não é achado; escrita é" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
