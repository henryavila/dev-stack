#!/usr/bin/env bash
# Testes de comportamento das funções .sh no scripts/check-limits.sh, que as
# mede pelo shfmt (.tools/bin/shfmt). Cada caso monta um repositório git
# temporário com .tools ligado ao real e gera as fixtures; nenhuma fixture que
# viola limite é versionada.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-limits.sh"
REAL_TOOLS="$(cd "$SCRIPT_DIR/.." && pwd)/.tools"

if [ ! -x "$REAL_TOOLS/bin/shfmt" ]; then
  echo "erro: $REAL_TOOLS/bin/shfmt ausente; rode bash scripts/tools.sh" >&2
  exit 2
fi

REPO=""
TMPDIRS=()
OUT=""
ERR=""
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

# Repositório com .tools ligado ao real; com $1 = sem-tools, sem .tools.
new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
  git -C "$REPO" config core.autocrlf false
  if [ "${1:-}" != sem-tools ]; then
    ln -s "$REAL_TOOLS" "$REPO/.tools"
  fi
}

run_check() {
  local err_file
  git -C "$REPO" add -A
  err_file="$(mktemp)"
  TMPDIRS+=("$err_file")
  STATUS=0
  OUT="$(cd "$REPO" && bash "$CHECK" 2>"$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
}

# Escreve $1 linhas de corpo indentado no stdout.
body() {
  awk -v n="$1" 'BEGIN { for (i = 1; i <= n; i++) print "  : " i }'
}

# Grava no arquivo $1 uma função com cabeça $2 e $3 linhas de corpo.
write_func() {
  { printf '%s\n' "$2"; body "$3"; printf '}\n'; } > "$REPO/$1"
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

# 60 linhas de corpo passam e 61 falham, na forma de cabeça $1.
case_corpo() {
  new_repo
  write_func f.sh "$1" 60
  run_check
  expect 0 "total: 0 achado(s)" || return 1
  write_func f.sh "$1" 61
  run_check
  expect 1 "f.sh:1: função nome com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

# A { na linha seguinte conta como corpo: o corpo vai da linha seguinte à
# definição até a anterior à } final.
case_chave_na_outra_linha() {
  new_repo
  { printf 'nome()\n{\n'; body 59; printf '}\n'; } > "$REPO/f.sh"
  run_check
  expect 0 "total: 0 achado(s)" || return 1
  { printf 'nome()\n{\n'; body 60; printf '}\n'; } > "$REPO/f.sh"
  run_check
  expect 1 "f.sh:1: função nome com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

# F02: nome fora de [A-Za-z0-9_] e definição no meio da linha são medidos.
case_f02() {
  new_repo
  write_func a.sh 'conversão() {' 61
  write_func b.sh '1a6() {' 61
  write_func c.sh 'a+5() {' 61
  write_func d.sh ': ; a3() {' 61
  run_check
  expect 1 "a.sh:1: função conversão com 61 linhas no corpo (limite 60)"$'\n'"b.sh:1: função 1a6 com 61 linhas no corpo (limite 60)"$'\n'"c.sh:1: função a+5 com 61 linhas no corpo (limite 60)"$'\n'"d.sh:1: função a3 com 61 linhas no corpo (limite 60)"$'\n'"total: 4 achado(s)"
}

# F03: chaves que fecham na linha da definição não a tornam de uma linha.
case_f03() {
  new_repo
  write_func a.sh 'a4() { { :; }' 61
  printf 'b() { :; }\nc() { echo x; } >&2\nd() { { :; }; }\n' > "$REPO/b.sh"
  run_check
  expect 1 "a.sh:1: função a4 com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

# F05: } na coluna da definição em heredoc, em string e em grupo { } interno
# não encerra a função.
case_f05() {
  new_repo
  {
    printf 'j() {\n  cat <<EOF\n{\n}\nEOF\n  x="a\n}\nb"\n{\n  :\n}\n'
    body 51
    printf '}\n'
  } > "$REPO/j.sh"
  run_check
  expect 1 "j.sh:1: função j com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

# Função dentro de função: as duas são medidas.
case_aninhada() {
  new_repo
  { printf 'externa() {\n  interna() {\n'; body 61; printf '  }\n'; body 2; printf '}\n'; } > "$REPO/f.sh"
  run_check
  expect 1 "f.sh:1: função externa com 65 linhas no corpo (limite 60)"$'\n'"f.sh:2: função interna com 61 linhas no corpo (limite 60)"$'\n'"total: 2 achado(s)"
}

case_crlf_bom() {
  new_repo
  write_func a.sh 'a() {' 61
  sed -i 's/$/\r/' "$REPO/a.sh"
  { printf '\357\273\277'; printf 'b() {\n'; body 61; printf '}\n'; } > "$REPO/b.sh"
  run_check
  expect 1 "a.sh:1: função a com 61 linhas no corpo (limite 60)"$'\n'"b.sh:1: função b com 61 linhas no corpo (limite 60)"$'\n'"total: 2 achado(s)"
}

# .sh que o shfmt não lê é achado na linha 1, com a mensagem do shfmt.
case_nao_analisavel() {
  new_repo
  printf 'a() {\n  :\n' > "$REPO/a.sh"
  printf 'if true; then\n  :\n' > "$REPO/b.sh"
  run_check
  expect 1 "a.sh:1: não analisável pelo shfmt"$'\n'"b.sh:1: não analisável pelo shfmt"$'\n'"total: 2 achado(s)" || return 1
  [[ "$ERR" == *"must be"* || "$ERR" == *"must end"* ]]
}

# Sem .tools/bin/shfmt e com .sh rastreado: sai 2, antes de imprimir achado.
# Sem .sh, o shfmt não é preciso.
case_sem_shfmt() {
  new_repo sem-tools
  awk 'BEGIN { for (i = 1; i <= 401; i++) print "// " i }' > "$REPO/a.go"
  run_check
  expect 1 "a.go: 401 linhas (limite 400)"$'\n'"total: 1 achado(s)" || return 1
  write_func f.sh 'a() {' 1
  run_check
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] || return 1
  [[ "$ERR" == *".tools/bin/shfmt"* ]] && [[ "$ERR" == *"scripts/tools.sh"* ]]
}

# Instala em $REPO/.tools/bin/shfmt um falso com o corpo $1 (bash); $SHFMT_REAL
# é o shfmt real.
fake_shfmt() {
  mkdir -p "$REPO/.tools/bin"
  printf '#!/usr/bin/env bash\nSHFMT_REAL=%q\n%s\n' "$REAL_TOOLS/bin/shfmt" "$1" > "$REPO/.tools/bin/shfmt"
  chmod +x "$REPO/.tools/bin/shfmt"
}

# Saída do shfmt em formato que o leitor não conhece, sem nada ou com código
# diferente de 0 e 1: sai 2, nunca passa nem vira achado.
case_json_inesperado() {
  local key
  new_repo sem-tools
  write_func f.sh 'a() {' 61
  for key in Pos End Name; do
    fake_shfmt "\"\$SHFMT_REAL\" \"\$@\" | sed 's/^\\t\\t\\t\\t\"$key\": {/\\t\\t\\t\\t\"Outro\": {/'"
    run_check
    [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"saída inesperada do shfmt"* ]] ||
      { echo "  sem $key: código $STATUS"; return 1; }
  done
  fake_shfmt 'cat > /dev/null'
  run_check
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"saída inesperada do shfmt"* ]] || { echo "  saída vazia"; return 1; }
  fake_shfmt 'exit 3'
  run_check
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"shfmt falhou (código 3)"* ]] || { echo "  código 3"; return 1; }
}

# O .sh é lido como bash, mesmo com shebang de sh.
case_shebang_sh() {
  new_repo
  { printf '#!/bin/sh\nfunction e {\n  [[ -n x ]]\n'; body 60; printf '}\n'; } > "$REPO/e.sh"
  run_check
  expect 1 "e.sh:2: função e com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

# A extensão .sh é comparada sem caixa, como a do PowerShell.
case_extensao_sem_caixa() {
  new_repo
  awk 'BEGIN { for (i = 1; i <= 401; i++) print "# " i }' > "$REPO/A.SH"
  write_func b.Sh 'b() {' 61
  run_check
  expect 1 "A.SH: 401 linhas (limite 400)"$'\n'"b.Sh:1: função b com 61 linhas no corpo (limite 60)"$'\n'"total: 2 achado(s)"
}

# D05-22: shell sem .sh, reconhecido pelo shell_shebang de
# scripts/shell/shebang.sh (o mesmo do shellcheck do gate.sh), e todo
# arquivo sob scripts/hooks/ têm os tetos do .sh: 400 linhas, função de 60 e,
# em catalog/ ou packs/, hook de 150. Outro shebang não conta.
case_shebang_sem_extensao() {
  local s n=0 want=""
  local longo=/opt/ferramentas/versao-com-nome-bem-comprido/e-mais-uma-pasta/bin
  new_repo
  for s in '#!/bin/sh' '#!/usr/bin/env bash' '#!/usr/bin/env -S bash -eu' '#!/bin/dash' \
    '#!/bin/ksh' '#!/usr/bin/env -Sbash' '#!/usr/bin/env VAR=1 bash' '\357\273\277#!/bin/bash' \
    "#!$longo/bash" '#!/usr/bin/ksh93'; do
    n=$((n + 1))
    { printf '%b\n' "$s"; body 399; } > "$REPO/f$n"
  done
  mkdir -p "$REPO/scripts/hooks"
  { printf '# hook sem shebang\n'; body 399; } > "$REPO/scripts/hooks/pre-x"
  run_check
  expect 0 "total: 0 achado(s)" || return 1
  for n in 1 10 2 3 4 5 6 7 8 9; do
    printf ': fim\n' >> "$REPO/f$n"
    want+="f$n: 401 linhas (limite 400)"$'\n'
  done
  printf ': fim\n' >> "$REPO/scripts/hooks/pre-x"
  want+="scripts/hooks/pre-x: 401 linhas (limite 400)"$'\n'
  { printf '#!/usr/bin/env python3\n'; body 400; } > "$REPO/py"
  { printf '#!/bin/zsh\n'; body 400; } > "$REPO/z"
  { printf '#!/usr/bin/env pwsh\n'; body 400; } > "$REPO/p"
  { printf '#!/usr/bin/env xonsh\n'; body 400; } > "$REPO/x"
  { printf '#!/usr/bin/ssh-agent bash\n'; body 400; } > "$REPO/a"
  { printf '# sem shebang\n'; body 400; } > "$REPO/LEIA"
  { printf '\n#!/bin/bash\n'; body 400; } > "$REPO/depois"
  run_check
  expect 1 "${want}total: 11 achado(s)"
}

# Função e hook: o shell sem extensão é medido como o .sh.
case_shebang_funcao_e_hook() {
  new_repo
  { printf '#!/usr/bin/env bash\nnome() {\n'; body 61; printf '}\n'; } > "$REPO/ferramenta"
  mkdir -p "$REPO/catalog/git" "$REPO/packs/x"
  { printf '#!/bin/sh\n'; body 150; } > "$REPO/catalog/git/hook"
  { printf '#!/bin/bash\n'; body 149; } > "$REPO/packs/x/hook"
  run_check
  expect 1 "catalog/git/hook: hook com 151 linhas (limite 150)"$'\n'"ferramenta:2: função nome com 61 linhas no corpo (limite 60)"$'\n'"total: 2 achado(s)"
}

# F5: arquivo sem extensão medida que não pode ser lido sai 2, como o .sh
# ilegível; nada é dado como medido. R1: env com opção desconhecida também.
case_ilegivel() {
  local f
  for f in ferramenta a.sh; do
    new_repo
    printf '#!/bin/bash\n:\n' > "$REPO/$f"
    git -C "$REPO" add -A
    chmod 000 "$REPO/$f"
    STATUS=0
    OUT="$(cd "$REPO" && bash "$CHECK" 2>/dev/null)" || STATUS=$?
    chmod 644 "$REPO/$f"
    [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] || { echo "  $f: código $STATUS"; return 1; }
  done
  new_repo
  printf '#!/usr/bin/env --nova-opcao bash\n:\n' > "$REPO/ferramenta"
  git -C "$REPO" add -A
  run_check
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] || { echo "  env desconhecido: código $STATUS"; return 1; }
}

# O reconhecimento é a biblioteca comum com o gate.sh: nenhum dos dois tem
# uma cópia própria, e sem ela o check-limits sai 2 sem medir.
case_biblioteca_comum() {
  local d
  ! grep -q '^shell_shebang()' "$CHECK" "$SCRIPT_DIR/gate.sh" || return 1
  grep -q 'shell/shebang.sh' "$CHECK" && grep -q 'shell/shebang.sh' "$SCRIPT_DIR/gate.sh" || return 1
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  mkdir -p "$d/limits"
  cp "$CHECK" "$d/"
  cp "$SCRIPT_DIR/limits/measure.awk" "$d/limits/"
  cp "$SCRIPT_DIR/limits/ceilings.tsv" "$d/limits/"
  new_repo
  write_func a.sh 'a() {' 1
  git -C "$REPO" add -A
  STATUS=0
  OUT="$(cd "$REPO" && bash "$d/check-limits.sh" 2>"$d/err")" || STATUS=$?
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && grep -q 'scripts/shell/shebang.sh' "$d/err"
}

case_corpo 'nome() {'; report "corpo 60/61 em nome() {" $?
case_corpo 'function nome {'; report "corpo 60/61 em function nome {" $?
case_corpo 'function nome() {'; report "corpo 60/61 em function nome() {" $?
case_chave_na_outra_linha; report "{ na linha seguinte conta como corpo" $?
case_f02; report "F02 nome fora do padrão e definição no meio da linha" $?
case_f03; report "F03 chaves fechadas na linha da definição" $?
case_f05; report "F05 } em heredoc, string e grupo interno" $?
case_aninhada; report "função aninhada" $?
case_crlf_bom; report "CRLF e BOM" $?
case_nao_analisavel; report ".sh não analisável pelo shfmt" $?
case_sem_shfmt; report "shfmt ausente sai 2 só com .sh" $?
case_json_inesperado; report "saída do shfmt inesperada sai 2" $?
case_shebang_sh; report "shebang de sh é lido como bash" $?
case_extensao_sem_caixa; report "extensão .sh sem caixa" $?
case_shebang_sem_extensao; report "shell sem .sh, pelo shebang, e scripts/hooks/ têm teto de 400" $?
case_shebang_funcao_e_hook; report "shell sem .sh: função de 60 e hook de 150" $?
case_ilegivel; report "shell sem .sh ou .sh ilegível, ou env desconhecido, sai 2" $?
case_biblioteca_comum; report "shebang pela biblioteca comum com o gate.sh; sem ela sai 2" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
