#!/usr/bin/env bash
# Testes de comportamento de scripts/check-coverage.sh.
# Cada caso monta um módulo Go num repositório git temporário, com .tools
# ligado ao .tools real, e roda o verificador dentro dele. Nenhuma fixture
# abaixo de 90% é versionada.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-coverage.sh"
REAL_TOOLS="$(cd "$SCRIPT_DIR/.." && pwd)/.tools"

if [ ! -x "$REAL_TOOLS/bin/go" ]; then
  echo "erro: $REAL_TOOLS/bin/go ausente; rode bash scripts/tools.sh" >&2
  exit 2
fi

REPO=""
TMPDIRS=()
OUT=""
ERR=""
STATUS=0
FAILED=0
NONE=$'internal/config: ainda não existe\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe'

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

# Repositório com go.mod; sem $1 = "sem-go", .tools aponta para o real.
new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
  printf 'module example.test/fixture\n\ngo 1.22\n' > "$REPO/go.mod"
  if [ "${1:-}" != sem-go ]; then
    ln -s "$REAL_TOOLS" "$REPO/.tools"
  fi
}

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
  run_check_in "$REPO" bash "$CHECK"
}

# Pacote na pasta $1 com $2 funções de uma instrução cada; o teste chama as
# $3 primeiras. Com $3 = -1 o pacote fica sem teste.
write_pkg() {
  local dir="$REPO/$1" name="${1##*/}" i
  mkdir -p "$dir"
  {
    printf 'package %s\n\n' "$name"
    for ((i = 0; i < $2; i++)); do
      printf 'func F%d() int { return %d }\n' "$i" "$i"
    done
  } > "$dir/f.go"
  [ "$3" -ge 0 ] || return 0
  {
    printf 'package %s\n\nimport "testing"\n\nfunc TestF(t *testing.T) {\n' "$name"
    for ((i = 0; i < $3; i++)); do
      printf '\tif F%d() != %d {\n\t\tt.Fatal("F%d")\n\t}\n' "$i" "$i" "$i"
    done
    printf '}\n'
  } > "$dir/f_test.go"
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

case_ausente() {
  new_repo
  run_check
  expect 0 "$NONE"$'\n'"total: 0 achado(s)"
}

case_abaixo() {
  new_repo
  write_pkg internal/config 10 8
  run_check
  expect 1 $'internal/config: cobertura 80,0% (mínimo 90,0%)\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 1 achado(s)'
}

case_acima() {
  new_repo
  write_pkg internal/config 10 10
  run_check
  expect 0 $'internal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 0 achado(s)'
}

# 90,0% exato passa; 8 de 9 (88,9% arredondado) mostra 88,8%, sem arredondar.
case_limite() {
  new_repo
  write_pkg internal/config 10 9
  run_check
  expect 0 $'internal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 0 achado(s)' || return 1
  write_pkg internal/config 9 8
  run_check
  expect 1 $'internal/config: cobertura 88,8% (mínimo 90,0%)\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 1 achado(s)'
}

# 1.799 de 2.000 instruções (89,95%) não arredonda para 90,0% e falha.
case_quase_noventa() {
  local dir
  new_repo
  dir="$REPO/internal/config"
  mkdir -p "$dir"
  {
    printf 'package config\n\nfunc A(x int) int {\n'
    awk 'BEGIN { for (i = 1; i <= 1798; i++) print "\tx++" }'
    printf '\treturn x\n}\n\nfunc B(x int) int {\n'
    awk 'BEGIN { for (i = 1; i <= 200; i++) print "\tx++" }'
    printf '\treturn x\n}\n'
  } > "$dir/a.go"
  printf 'package config\n\nimport "testing"\n\nfunc TestA(t *testing.T) {\n\tif A(0) != 1798 {\n\t\tt.Fatal("A")\n\t}\n}\n' > "$dir/a_test.go"
  run_check
  expect 1 $'internal/config: cobertura 89,9% (mínimo 90,0%)\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 1 achado(s)'
}

case_sem_teste() {
  new_repo
  write_pkg internal/config 10 -1
  run_check
  expect 1 $'internal/config: sem teste, cobertura 0,0% (mínimo 90,0%)\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 1 achado(s)'
}

case_teste_quebrado() {
  new_repo
  write_pkg internal/config 10 10
  printf '\nfunc TestQuebrado(t *testing.T) {\n\tt.Fatal("quebrado")\n}\n' >> "$REPO/internal/config/f_test.go"
  run_check
  expect 1 $'internal/config: go test falhou (código 1)\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 1 achado(s)' || return 1
  [[ "$ERR" == *quebrado* ]]
}

# resolve, plan e subpacotes entram; pasta fora da lista, testdata e pasta
# sem .go de produção, não.
case_lista_e_subpacotes() {
  new_repo
  write_pkg internal/config 10 10
  write_pkg internal/config/sub 10 5
  write_pkg internal/config/testdata/x 10 -1
  write_pkg internal/config/_rascunho 10 -1
  mkdir -p "$REPO/internal/config/vazio"
  write_pkg internal/resolve 10 7
  write_pkg internal/plan 10 6
  write_pkg internal/outro 10 -1
  run_check
  expect 1 $'internal/config/sub: cobertura 50,0% (mínimo 90,0%)\ninternal/resolve: cobertura 70,0% (mínimo 90,0%)\ninternal/plan: cobertura 60,0% (mínimo 90,0%)\ntotal: 3 achado(s)'
}

# Pasta que existe sem pacote Go: linha informativa, sem achado.
case_pasta_sem_go() {
  new_repo
  mkdir -p "$REPO/internal/config/doc"
  printf 'nota\n' > "$REPO/internal/config/doc/README.md"
  run_check
  expect 0 $'internal/config: sem pacote Go\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 0 achado(s)'
}

case_sem_go() {
  new_repo sem-go
  write_pkg internal/config 10 10
  run_check
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] || return 1
  [[ "$ERR" == *".tools/bin/go"* ]] && [[ "$ERR" == *"scripts/tools.sh"* ]]
}

# O go é sempre o de .tools/bin: um go no PATH que passa tudo é ignorado.
case_ignora_go_do_path() {
  local fake
  fake="$(mktemp -d)"
  TMPDIRS+=("$fake")
  printf '#!/bin/sh\nexit 0\n' > "$fake/go"
  chmod +x "$fake/go"
  new_repo
  write_pkg internal/config 10 8
  run_check_in "$REPO" env PATH="$fake:$PATH" bash "$CHECK"
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"internal/config: cobertura 80,0%"* ]]
}

# Bloco repetido no perfil conta uma vez, coberto se alguma vez foi. O go de
# .tools/bin é trocado por um que, no `go test`, só copia um perfil pronto; o
# resto vai para o go real.
case_perfil_repetido() {
  new_repo sem-go
  write_pkg internal/config 1 1
  mkdir -p "$REPO/.tools/bin"
  printf '%s\n' 'mode: set' 'x/a.go:1.1,2.1 8 1' 'x/a.go:3.1,4.1 1 0' \
    'x/a.go:3.1,4.1 1 0' 'x/a.go:5.1,6.1 1 0' 'x/a.go:5.1,6.1 1 1' > "$REPO/perfil.txt"
  printf '%s\n' '#!/usr/bin/env bash' "[ \"\$1\" = test ] || exec '$REAL_TOOLS/bin/go' \"\$@\"" \
    'for a in "$@"; do' \
    "  case \"\$a\" in -coverprofile=*) cp '$REPO/perfil.txt' \"\${a#-coverprofile=}\" ;; esac" \
    'done' > "$REPO/.tools/bin/go"
  chmod +x "$REPO/.tools/bin/go"
  run_check
  expect 0 $'internal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 0 achado(s)'
}

# F01: TestMain que não chama m.Run deixa o perfil sem blocos; com
# instruções no pacote, isso é 0%. Pacote sem instrução nenhuma passa.
case_testmain() {
  local body
  for body in '' 'os.Exit(0)'; do
    new_repo
    write_pkg internal/config 10 10
    printf 'package config\n\nimport (\n\t"os"\n\t"testing"\n)\n\nvar _ = os.Exit\n\nfunc TestMain(m *testing.M) {\n\t%s\n}\n' \
      "$body" > "$REPO/internal/config/main_test.go"
    run_check
    expect 1 $'internal/config: perfil sem blocos (o teste não chamou m.Run?), cobertura 0,0% (mínimo 90,0%)\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 1 achado(s)' || return 1
  done
  new_repo
  mkdir -p "$REPO/internal/config"
  printf 'package config\n\nconst X = 1\n\ntype T struct{ A int }\n' > "$REPO/internal/config/c.go"
  printf 'package config\n\nimport "testing"\n\nfunc TestX(t *testing.T) {\n\tif X != 1 {\n\t\tt.Fatal("X")\n\t}\n}\n' > "$REPO/internal/config/c_test.go"
  run_check
  expect 0 $'internal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 0 achado(s)'
}

# F06: GOFLAGS e GOENV do ambiente não mudam a medida (a tag esconderia o
# arquivo sem teste).
case_ambiente_go() {
  local envfile
  new_repo
  write_pkg internal/config 10 10
  printf '//go:build !semteste\n\npackage config\n\nfunc G0() int { return 0 }\nfunc G1() int { return 1 }\n' > "$REPO/internal/config/g.go"
  envfile="$REPO/goenv"
  # GOOS/GOARCH só no arquivo do GOENV: se ele valesse, o go test falharia.
  printf 'GOFLAGS=-tags=semteste\nGOOS=js\nGOARCH=wasm\n' > "$envfile"
  local want=$'internal/config: cobertura 83,3% (mínimo 90,0%)\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 1 achado(s)'
  run_check_in "$REPO" env GOFLAGS=-tags=semteste bash "$CHECK"
  expect 1 "$want" || return 1
  run_check_in "$REPO" env -u GOFLAGS GOENV="$envfile" bash "$CHECK"
  expect 1 "$want"
}

# F07: go.work num diretório acima não muda o resultado.
case_go_work() {
  local base
  base="$(mktemp -d)"
  TMPDIRS+=("$base")
  printf 'go 1.22\n\nuse ./outro\n' > "$base/go.work"
  mkdir -p "$base/outro"
  printf 'module example.test/outro\n\ngo 1.22\n' > "$base/outro/go.mod"
  REPO="$base/repo"
  mkdir -p "$REPO"
  git -C "$REPO" init -q
  printf 'module example.test/fixture\n\ngo 1.22\n' > "$REPO/go.mod"
  ln -s "$REAL_TOOLS" "$REPO/.tools"
  write_pkg internal/config 10 8
  run_check
  expect 1 $'internal/config: cobertura 80,0% (mínimo 90,0%)\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 1 achado(s)'
}

# F08: internal/config como symlink rastreado é medido, como o go compila.
case_symlink() {
  new_repo
  write_pkg src/config 10 8
  mkdir -p "$REPO/internal"
  ln -s ../src/config "$REPO/internal/config"
  git -C "$REPO" add -A
  run_check
  expect 1 $'internal/config: cobertura 80,0% (mínimo 90,0%)\ninternal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 1 achado(s)'
}

# F11: o go não troca de versão sozinho (GOTOOLCHAIN=local), nem com auto
# no ambiente; GOPROXY=off evita rede se a fixação sumir.
case_gotoolchain() {
  new_repo
  printf 'module example.test/fixture\n\ngo 1.99\n' > "$REPO/go.mod"
  write_pkg internal/config 10 10
  run_check_in "$REPO" env GOTOOLCHAIN=auto GOPROXY=off bash "$CHECK"
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"GOTOOLCHAIN=local"* ]]
}

# Pasta da lista que o go list não consegue ler (aqui, um módulo aninhado)
# sai 2; não vira "sem pacote Go".
case_go_list_erro() {
  new_repo
  write_pkg internal/config 10 10
  printf 'module example.test/aninhado\n\ngo 1.22\n' > "$REPO/internal/config/go.mod"
  run_check
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"go list"* ]] && [[ "$ERR" == *"main module"* ]]
}

# Teste externo (package x_test) conta como teste; pasta só com teste não é
# pacote a medir.
case_teste_externo() {
  new_repo
  write_pkg internal/config 2 -1
  printf 'package config_test\n\nimport (\n\t"testing"\n\n\tc "example.test/fixture/internal/config"\n)\n\nfunc TestF(t *testing.T) {\n\tif c.F0()+c.F1() != 1 {\n\t\tt.Fatal("F")\n\t}\n}\n' \
    > "$REPO/internal/config/f_test.go"
  mkdir -p "$REPO/internal/config/integra"
  printf 'package integra\n\nimport "testing"\n\nfunc TestI(t *testing.T) {}\n' > "$REPO/internal/config/integra/i_test.go"
  run_check
  expect 0 $'internal/resolve: ainda não existe\ninternal/plan: ainda não existe\ntotal: 0 achado(s)'
}

case_subpasta() {
  new_repo
  write_pkg internal/config 10 8
  run_check_in "$REPO/internal/config" bash "$CHECK"
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"internal/config: cobertura 80,0%"* ]]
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
  STATUS=0
  (cd "$REPO" && bash "$CHECK" > /dev/full 2>/dev/null) || STATUS=$?
  [ "$STATUS" -eq 2 ]
}

case_ausente; report "pastas ausentes saem 0 com linha informativa" $?
case_abaixo; report "abaixo de 90% sai 1" $?
case_acima; report "acima de 90% sai 0" $?
case_limite; report "90,0% exato passa e o número não arredonda" $?
case_quase_noventa; report "89,95% não vira 90,0%" $?
case_sem_teste; report "pacote sem teste conta 0%" $?
case_teste_quebrado; report "teste quebrado sai 1" $?
case_lista_e_subpacotes; report "resolve, plan e subpacotes; fora da lista não" $?
case_pasta_sem_go; report "pasta sem pacote Go" $?
case_sem_go; report ".tools/bin/go ausente sai 2" $?
case_ignora_go_do_path; report "ignora go do PATH" $?
case_perfil_repetido; report "bloco repetido no perfil conta uma vez" $?
case_subpasta; report "roda de subpasta" $?
case_testmain; report "F01 TestMain sem m.Run conta 0%" $?
case_ambiente_go; report "F06 GOFLAGS e GOENV não mudam a medida" $?
case_go_work; report "F07 go.work acima é ignorado" $?
case_symlink; report "F08 pasta da lista como symlink" $?
case_gotoolchain; report "F11 GOTOOLCHAIN=local" $?
case_go_list_erro; report "go list com erro sai 2" $?
case_teste_externo; report "teste externo conta; pasta só de teste não" $?
case_fora_de_repo; report "fora de repositório sai 2" $?
case_argumento; report "argumento sai 2" $?
case_falha_de_escrita; report "falha de escrita sai 2" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
