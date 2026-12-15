#!/usr/bin/env bash
# Testes de comportamento de scripts/check-limits.sh.
# Cada caso monta um repositório git temporário, gera as fixtures que violam
# (ou não) os limites e roda o verificador dentro dele. Nenhuma fixture que
# viola limite é versionada.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-limits.sh"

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

new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
  # As fixtures com CRLF ficam como estão, sem aviso de conversão.
  git -C "$REPO" config core.autocrlf false
}

# Roda o verificador no diretório $1; o resto é o comando.
run_check_in() {
  local dir="$1" err_file
  shift
  err_file="$(mktemp)"
  TMPDIRS+=("$err_file")
  STATUS=0
  OUT="$(cd "$dir" && "$@" 2>"$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
}

run_check() {
  git -C "$REPO" add -A
  run_check_in "$REPO" bash "$CHECK"
}

# Grava $2 linhas no arquivo $1 (relativo ao repositório), criando a pasta.
write_lines() {
  local file="$REPO/$1"
  mkdir -p "$(dirname "$file")"
  awk -v n="$2" -v p="${3:-# linha }" 'BEGIN { for (i = 1; i <= n; i++) print p i }' > "$file"
}

# Acrescenta ao arquivo $1 uma função com cabeça $2, $3 linhas de corpo e
# indentação $4; o corpo é indentado dois espaços a mais. Como no funlen, o
# limite conta só o corpo: nem a linha da definição nem a `}` final.
add_func() {
  local file="$REPO/$1" head="$2" n="$3" ind="${4:-}"
  mkdir -p "$(dirname "$file")"
  {
    printf '%s%s\n' "$ind" "$head"
    awk -v n="$n" -v p="$ind  : " 'BEGIN { for (i = 1; i <= n; i++) print p i }'
    printf '%s}\n' "$ind"
  } >> "$file"
}

expect() {
  [ "$STATUS" -eq "$1" ] || return 1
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

# Arquivo de 400 linhas passa e de 401 falha, para a extensão $1.
case_tamanho() {
  new_repo
  write_lines "a.$1" 400
  run_check
  expect 0 "total: 0 achado(s)" || return 1
  write_lines "a.$1" 401
  run_check
  expect 1 "a.$1: 401 linhas (limite 400)"$'\n'"total: 1 achado(s)"
}

# Função .sh com 60 linhas de corpo passa e com 61 falha, na forma de
# cabeça $1.
case_funcao_sh() {
  new_repo
  add_func f.sh "$1" 60
  run_check
  expect 0 "total: 0 achado(s)" || return 1
  : > "$REPO/f.sh"
  add_func f.sh "$1" 61
  run_check
  expect 1 "f.sh:1: função nome com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

case_funcao_ps1() {
  new_repo
  add_func f.ps1 "$1" 60
  run_check
  expect 0 "total: 0 achado(s)" || return 1
  : > "$REPO/f.ps1"
  add_func f.ps1 "$1" 61
  run_check
  expect 1 "f.ps1:1: função Get-Nome com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

# Uma `}` mais indentada que a definição não encerra a função; a função
# indentada também é medida até a `}` da indentação dela.
case_fim_na_indentacao() {
  new_repo
  {
    printf 'externa() {\n'
    printf '  if true; then\n  :\n  }\n'
  } > "$REPO/f.sh"
  add_func f.sh 'interna() {' 61 '  '
  printf '}\n' >> "$REPO/f.sh"
  run_check
  expect 1 "f.sh:1: função externa com 66 linhas no corpo (limite 60)"$'\n'"f.sh:5: função interna com 61 linhas no corpo (limite 60)"$'\n'"total: 2 achado(s)"
}

case_sem_fim() {
  new_repo
  printf 'a() {\n  :\n' > "$REPO/f.sh"
  printf 'function Get-B {\n  1\n' > "$REPO/g.ps1"
  run_check
  expect 1 "f.sh:1: função a sem fim reconhecido"$'\n'"g.ps1:1: função Get-B sem fim reconhecido"$'\n'"total: 2 achado(s)"
}

case_forma_nao_reconhecida() {
  new_repo
  printf 'a()\n{\n  :\n}\nb() (\n  :\n)\n' > "$REPO/f.sh"
  printf 'function Get-B\n{\n  1\n}\n' > "$REPO/g.ps1"
  run_check
  expect 1 "f.sh:1: definição de função em forma não reconhecida"$'\n'"f.sh:5: definição de função em forma não reconhecida"$'\n'"g.ps1:1: definição de função em forma não reconhecida"$'\n'"total: 3 achado(s)"
}

# Definição que fecha na mesma linha tem uma linha e não engole a seguinte.
case_uma_linha() {
  new_repo
  printf 'a() { :; }\nb() { echo x; } >&2\n' > "$REPO/f.sh"
  add_func f.sh 'c() {' 61
  printf 'function Get-A { 1 }\n' > "$REPO/g.ps1"
  run_check
  expect 1 "f.sh:3: função c com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

case_crlf() {
  new_repo
  add_func f.sh 'a() {' 61
  sed -i 's/$/\r/' "$REPO/f.sh"
  run_check
  expect 1 "f.sh:1: função a com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

# F03: chaves que se equilibram na linha da definição não a tornam função
# de uma linha; F09: filter é medido como function; F04: o BOM UTF-8 não
# esconde a função da linha 1.
case_ps1_chaves() {
  new_repo
  # shellcheck disable=SC2016 # o $ é texto da fixture .ps1, não expansão
  add_func a.ps1 'function Get-A9 { $h = @{a=1 }' 61
  add_func b.ps1 'filter Get-F {' 61
  printf 'function Get-U { 1 }\nfunction Get-V { @{a=1} }\n' > "$REPO/c.ps1"
  printf '\357\273\277' > "$REPO/d.ps1"
  add_func d.ps1 'function Get-B {' 61
  run_check
  expect 1 "a.ps1:1: função Get-A9 com 61 linhas no corpo (limite 60)"$'\n'"b.ps1:1: função Get-F com 61 linhas no corpo (limite 60)"$'\n'"d.ps1:1: função Get-B com 61 linhas no corpo (limite 60)"$'\n'"total: 3 achado(s)"
}

# F05 (.ps1): chave em string, here-string, comentário e bloco de
# comentário não fecha a função.
case_ps1_strings() {
  new_repo
  {
    printf 'function Get-S {\n'
    # shellcheck disable=SC2016 # o $ é texto da fixture .ps1, não expansão
    printf '%s\n' "  \$a = 'it''s }'" '  $b = "{ `" {"' '  # }' '  <# {' '}' '  #>' \
      '  $h = @"' '}' 'a " b' '{' '"@' "  \$i = @'" '}' "it's" "'@"
    awk 'BEGIN { for (i = 1; i <= 46; i++) print "  $x = " i }'
    printf '}\n'
  } > "$REPO/s.ps1"
  run_check
  expect 1 "s.ps1:1: função Get-S com 61 linhas no corpo (limite 60)"$'\n'"total: 1 achado(s)"
}

# F12: .ps1, .psm1 e .psd1 em qualquer caixa.
case_ps1_extensoes() {
  new_repo
  write_lines a.PS1 401
  write_lines b.psm1 401
  write_lines c.Psd1 401
  add_func m.PSM1 'function Get-M {' 61
  run_check
  expect 1 "a.PS1: 401 linhas (limite 400)"$'\n'"b.psm1: 401 linhas (limite 400)"$'\n'"c.Psd1: 401 linhas (limite 400)"$'\n'"m.PSM1:1: função Get-M com 61 linhas no corpo (limite 60)"$'\n'"total: 4 achado(s)"
}

# Definição no meio da linha é medida; nome fora do padrão é achado.
case_ps1_meio_da_linha() {
  new_repo
  add_func a.ps1 'function Get-A { 1 }; function Get-B {' 61
  # shellcheck disable=SC2016 # o $ é texto da fixture .ps1, não expansão
  add_func b.ps1 '$x = 1; function Get-C {' 61
  printf 'function Conversão {\n  1\n}\nfunction 1a {\n  1\n}\n' > "$REPO/c.ps1"
  run_check
  expect 1 "a.ps1:1: função Get-B com 61 linhas no corpo (limite 60)"$'\n'"b.ps1:1: função Get-C com 61 linhas no corpo (limite 60)"$'\n'"c.ps1:1: definição de função em forma não reconhecida"$'\n'"c.ps1:4: definição de função em forma não reconhecida"$'\n'"total: 4 achado(s)"
}

# Hook de 151 linhas em catalog/ ou packs/ falha; 150 passa; o mesmo
# arquivo fora dessas pastas passa.
case_hook() {
  local dir
  for dir in catalog/git packs/laravel; do
    new_repo
    write_lines "$dir/hook.sh" 150
    run_check
    expect 0 "total: 0 achado(s)" || return 1
    write_lines "$dir/hook.sh" 151
    run_check
    expect 1 "$dir/hook.sh: hook com 151 linhas (limite 150)"$'\n'"total: 1 achado(s)" || return 1
    git -C "$REPO" mv "$dir/hook.sh" outro.sh
    run_check
    expect 0 "total: 0 achado(s)" || return 1
  done
}

# 15.000 linhas no núcleo passam, e as mesmas linhas em _test.go,
# internal/testkit/, gerado ou fora de internal/ não contam; a linha 15.001
# no núcleo falha e o achado diz o total.
case_nucleo() {
  local i
  new_repo
  for i in $(seq 1 37); do
    write_lines "internal/p$((i % 5))/a$i.go" 400 '// '
  done
  write_lines internal/p0/resto.go 200 '// '
  write_lines internal/p0/a_test.go 400 '// '
  write_lines internal/testkit/fake.go 400 '// '
  write_lines internal/testkit/sub/fake.go 400 '// '
  write_lines cmd/devstack/main.go 400 '// '
  {
    printf '// Code generated by gen. DO NOT EDIT.\n'
    awk 'BEGIN { for (i = 1; i <= 399; i++) print "// " i }'
  } > "$REPO/internal/p1/gerado.go"
  run_check
  expect 0 "total: 0 achado(s)" || return 1
  write_lines internal/p2/um.go 1 '// '
  run_check
  expect 1 "internal/: núcleo com 15001 linhas de Go (limite 15000)"$'\n'"total: 1 achado(s)"
}

# Grava em $1 um .go de 500 linhas com as linhas de cabeçalho $2.
write_generated() {
  {
    printf '%b' "$2"
    awk -v n="$((500 - $(printf '%b' "$2" | wc -l)))" 'BEGIN { for (i = 1; i <= n; i++) print "// " i }'
  } > "$REPO/$1"
}

case_gerado() {
  new_repo
  write_generated a.go '// Code generated by gen. DO NOT EDIT.\n'
  write_generated b.go '\n//go:build tools\n\n// Code generated by x. DO NOT EDIT.\r\n'
  run_check
  expect 0 "total: 0 achado(s)" || return 1
  write_generated c.go '// Code generated by gen. DO NOT EDIT\n'
  write_generated d.go 'package x\n// Code generated by gen. DO NOT EDIT.\n'
  write_generated e.go '//go:generate x\n// Code generated by gen. DO NOT EDIT.\n'
  write_generated f.go ' // Code generated by gen. DO NOT EDIT.\n'
  run_check
  expect 1 "c.go: 500 linhas (limite 400)"$'\n'"d.go: 500 linhas (limite 400)"$'\n'"e.go: 500 linhas (limite 400)"$'\n'"f.go: 500 linhas (limite 400)"$'\n'"total: 4 achado(s)"
}

# Gerado vale só para .go: o mesmo cabeçalho num .sh não tira o limite.
case_gerado_so_go() {
  new_repo
  {
    printf '# Code generated by gen. DO NOT EDIT.\n'
    awk 'BEGIN { for (i = 1; i <= 400; i++) print "# " i }'
  } > "$REPO/a.sh"
  run_check
  expect 1 "a.sh: 401 linhas (limite 400)"$'\n'"total: 1 achado(s)"
}

case_nome_estranho() {
  new_repo
  write_lines 'pasta ç/um arquivo.sh' 401
  write_lines $'com\nquebra.go' 401
  write_lines 'com "aspas".ps1' 401
  run_check
  expect 1 "com?quebra.go: 401 linhas (limite 400)"$'\n'"com \"aspas\".ps1: 401 linhas (limite 400)"$'\n'"pasta ç/um arquivo.sh: 401 linhas (limite 400)"$'\n'"total: 3 achado(s)"
}

case_nao_rastreado() {
  new_repo
  write_lines rastreado.sh 10
  git -C "$REPO" add rastreado.sh
  write_lines solto.sh 401
  add_func solto.ps1 'function Get-X {' 61
  run_check_in "$REPO" bash "$CHECK"
  expect 0 "total: 0 achado(s)"
}

# Rastreado que sumiu da árvore de trabalho e symlink não são medidos.
case_sumido_e_symlink() {
  new_repo
  write_lines grande.sh 401
  git -C "$REPO" add grande.sh
  rm "$REPO/grande.sh"
  write_lines .alvo 401
  ln -s .alvo "$REPO/link.sh"
  git -C "$REPO" add link.sh
  run_check_in "$REPO" bash "$CHECK"
  expect 0 "total: 0 achado(s)"
}

# Roda da subpasta e confere o repositório inteiro.
case_subpasta() {
  new_repo
  write_lines a.go 401
  mkdir -p "$REPO/sub/dir"
  git -C "$REPO" add -A
  run_check_in "$REPO/sub/dir" bash "$CHECK"
  expect 1 "a.go: 401 linhas (limite 400)"$'\n'"total: 1 achado(s)"
}

case_fora_de_repo() {
  local d
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  run_check_in "$d" env GIT_CEILING_DIRECTORIES="$d" bash "$CHECK"
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"não é um repositório git"* ]]
}

case_argumento() {
  new_repo
  run_check_in "$REPO" bash "$CHECK" extra
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *uso:* ]]
}

case_falha_de_escrita() {
  new_repo
  write_lines a.go 401
  git -C "$REPO" add -A
  STATUS=0
  (cd "$REPO" && bash "$CHECK" > /dev/full 2>/dev/null) || STATUS=$?
  [ "$STATUS" -eq 2 ]
}

case_tamanho go; report "arquivo .go de 400 passa e de 401 falha" $?
case_tamanho sh; report "arquivo .sh de 400 passa e de 401 falha" $?
case_tamanho ps1; report "arquivo .ps1 de 400 passa e de 401 falha" $?
case_funcao_sh 'nome() {'; report "função sh nome() {" $?
case_funcao_sh 'function nome {'; report "função sh function nome {" $?
case_funcao_sh 'function nome() {'; report "função sh function nome() {" $?
case_funcao_ps1 'function Get-Nome {'; report "função ps1 function Nome {" $?
# shellcheck disable=SC2016 # o $ é texto da fixture .ps1, não expansão
case_funcao_ps1 'Function Get-Nome([int]$a, $b = (1)) {'; report "função ps1 Function Nome(...) {" $?
case_fim_na_indentacao; report "fim na indentação da definição" $?
case_sem_fim; report "função sem fim reconhecido" $?
case_forma_nao_reconhecida; report "forma de função não reconhecida" $?
case_uma_linha; report "função de uma linha" $?
case_crlf; report "função com CRLF" $?
case_ps1_chaves; report "F03 chaves na linha da definição, F09 filter, F04 BOM" $?
case_ps1_strings; report "F05 chave em string e comentário do .ps1" $?
case_ps1_extensoes; report "F12 .ps1, .psm1 e .psd1 em qualquer caixa" $?
case_ps1_meio_da_linha; report "definição .ps1 no meio da linha" $?
case_hook; report "hook em catalog/ e packs/" $?
case_nucleo; report "núcleo de 15.000 passa e de 15.001 falha" $?
case_gerado; report "gerado fora do limite só no padrão exato" $?
case_gerado_so_go; report "gerado só vale para .go" $?
case_nome_estranho; report "nome com espaço, aspas e quebra de linha" $?
case_nao_rastreado; report "arquivo não rastreado é ignorado" $?
case_sumido_e_symlink; report "rastreado sumido e symlink não são medidos" $?
case_subpasta; report "roda de subpasta" $?
case_fora_de_repo; report "fora de repositório sai 2" $?
case_argumento; report "argumento sai 2" $?
case_falha_de_escrita; report "falha de escrita sai 2" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
