#!/usr/bin/env bash
# Testes de comportamento de scripts/check-coverage.sh sobre o que o go deixa
# fora da conta: nome de arquivo com espaço no perfil, linha de perfil fora do
# formato, arquivos cgo, pacote que o build exclui no linux e o alvo fixo do
# go (linux, arquitetura do host, cgo ligado). Cada caso monta
# um módulo Go num repositório git temporário, com .tools ligado ao real.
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
REST=$'internal/resolve: ainda não existe\ninternal/plan: ainda não existe'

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

# Repositório com go.mod; com $1 = sem-go, sem .tools.
new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
  printf 'module example.test/fixture\n\ngo 1.22\n' > "$REPO/go.mod"
  if [ "${1:-}" != sem-go ]; then
    ln -s "$REAL_TOOLS" "$REPO/.tools"
  fi
}

run_check() {
  run_check_env "" PATH="$PATH"
}

# Roda o verificador com <pasta> à frente do PATH e as variáveis dadas.
run_check_env() { # <pasta> <VAR=valor...>
  local err_file dir="$1"
  shift
  err_file="$(mktemp)"
  TMPDIRS+=("$err_file")
  STATUS=0
  OUT="$(cd "$REPO" && env PATH="${dir:+$dir:}$PATH" "$@" bash "$CHECK" 2>"$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
}

# Grava em $1 (relativo ao repositório) o pacote $2 com $3 funções F<i> de
# uma instrução, a partir de F$4.
write_funcs() {
  local i
  mkdir -p "$(dirname "$REPO/$1")"
  {
    printf 'package %s\n\n' "$2"
    for ((i = $4; i < $4 + $3; i++)); do
      printf 'func F%d() int { return %d }\n' "$i" "$i"
    done
  } > "$REPO/$1"
}

# Teste em $1 do pacote $2 que chama F0.
write_test() {
  mkdir -p "$(dirname "$REPO/$1")"
  printf 'package %s\n\nimport "testing"\n\nfunc TestF(t *testing.T) {\n\tif F0() != 0 {\n\t\tt.Fatal("F0")\n\t}\n}\n' \
    "$2" > "$REPO/$1"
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

# F01: os blocos de `big file.go` entram na conta: 1 de 21 é 4,7%.
case_espaco_no_nome() {
  new_repo
  write_funcs internal/config/f.go config 1 0
  write_funcs 'internal/config/big file.go' config 20 1
  write_test internal/config/f_test.go config
  run_check
  expect 1 "internal/config: cobertura 4,7% (mínimo 90,0%)"$'\n'"$REST"$'\n'"total: 1 achado(s)"
}

# F01: linha do perfil fora do formato (sem a contagem, com texto no lugar
# do número, vazia), perfil sem a linha mode: e perfil vazio saem 2. O go de .tools/bin é
# trocado por um que, no `go test`, só copia o perfil pronto.
case_linha_fora_do_formato() {
  local linha
  new_repo sem-go
  write_funcs internal/config/f.go config 1 0
  write_test internal/config/f_test.go config
  mkdir -p "$REPO/.tools/bin"
  printf '%s\n' '#!/usr/bin/env bash' "[ \"\$1\" = test ] || exec '$REAL_TOOLS/bin/go' \"\$@\"" \
    'for a in "$@"; do' \
    "  case \"\$a\" in -coverprofile=*) cp '$REPO/perfil.txt' \"\${a#-coverprofile=}\" ;; esac" \
    'done' > "$REPO/.tools/bin/go"
  chmod +x "$REPO/.tools/bin/go"
  for linha in 'x/a.go:1.1,2.1 8' 'x/a.go:1.1,2.1 oito 1' '' 'x/a.go 1 1'; do
    printf '%s\n' 'mode: set' 'x/b.go:1.1,2.1 1 1' "$linha" > "$REPO/perfil.txt"
    run_check
    [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"perfil"* ]] ||
      { printf '  linha %q: código %s\n' "$linha" "$STATUS"; return 1; }
  done
  printf '%s\n' 'modo: set' 'x/b.go:1.1,2.1 1 1' > "$REPO/perfil.txt"
  run_check
  [ "$STATUS" -eq 2 ] || { echo "  sem mode: código $STATUS"; return 1; }
  : > "$REPO/perfil.txt"
  run_check
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"perfil"* ]] || { echo "  perfil vazio: código $STATUS"; return 1; }
  printf '%s\n' 'mode: set' 'x/b c.go:1.1,2.1 1 1' > "$REPO/perfil.txt"
  run_check
  expect 0 "$REST"$'\n'"total: 0 achado(s)"
}

# F03: pacote só com arquivo cgo tem código e é medido (1 de 2, 50,0%).
case_cgo() {
  new_repo
  mkdir -p "$REPO/internal/config"
  printf 'package config\n\n// static int um(void) { return 1; }\nimport "C"\n\nfunc F0() int { return 0 }\n\nfunc F1() int { return int(C.um()) }\n' \
    > "$REPO/internal/config/c.go"
  write_test internal/config/c_test.go config
  run_check
  expect 1 "internal/config: cobertura 50,0% (mínimo 90,0%)"$'\n'"$REST"$'\n'"total: 1 achado(s)"
}

# F03: no pacote só com cgo, TestMain sem m.Run deixa o perfil sem blocos; as
# instruções do arquivo cgo contam, e isso é 0%.
case_cgo_testmain() {
  new_repo
  mkdir -p "$REPO/internal/config"
  printf 'package config\n\n// static int um(void) { return 1; }\nimport "C"\n\nfunc F0() int { return int(C.um()) }\n' \
    > "$REPO/internal/config/c.go"
  printf 'package config\n\nimport "testing"\n\nfunc TestMain(m *testing.M) {}\n' > "$REPO/internal/config/c_test.go"
  run_check
  expect 1 "internal/config: perfil sem blocos (o teste não chamou m.Run?), cobertura 0,0% (mínimo 90,0%)"$'\n'"$REST"$'\n'"total: 1 achado(s)"
}

# F03: pacote cujos .go o build exclui no linux (só _windows.go, ou só
# //go:build ignore) é achado, na pasta da lista e em subpasta. Pasta só com
# teste, só com _x.go ou sob testdata não é pacote, como no go.
case_excluido_no_linux() {
  new_repo
  write_funcs internal/config/f_windows.go config 1 0
  run_check
  expect 1 "internal/config: pacote sem arquivos para linux; cobertura não medida"$'\n'"$REST"$'\n'"total: 1 achado(s)" || return 1
  rm "$REPO/internal/config/f_windows.go"
  write_funcs internal/config/f.go config 1 0
  write_test internal/config/f_test.go config
  write_funcs internal/config/win/f_windows.go win 1 0
  write_funcs internal/config/win/g_windows.go win 1 1
  { printf '//go:build ignore\n\n'; cat "$REPO/internal/config/f.go"; } > "$REPO/internal/config/ign.go.tmp"
  mkdir -p "$REPO/internal/config/ignora"
  mv "$REPO/internal/config/ign.go.tmp" "$REPO/internal/config/ignora/i.go"
  write_test internal/config/so_teste/x_test.go so_teste
  write_funcs internal/config/rascunho/_x.go rascunho 1 0
  write_funcs internal/config/testdata/t_windows.go t 1 0
  run_check
  expect 1 "internal/config/ignora: pacote sem arquivos para linux; cobertura não medida"$'\n'"internal/config/win: pacote sem arquivos para linux; cobertura não medida"$'\n'"$REST"$'\n'"total: 2 achado(s)"
}

# O alvo é fixo (linux, arquitetura do host, cgo ligado): GOOS, GOARCH e
# CGO_ENABLED do ambiente não mudam a medida. F0 tem teste; F1 (_linux.go),
# F2 (//go:build cgo) e F3 (_<arquitetura do host>.go) não: 1 de 4. Um
# go_<GOOS>_<GOARCH>_exec falso no PATH impede que um binário de outro alvo
# rode de verdade (o go test o usa no lugar do binário).
case_alvo_fixo() {
  local arch other fake want v
  arch="$("$REAL_TOOLS/bin/go" env GOHOSTARCH)" || return 1
  other=arm64
  [ "$arch" != arm64 ] || other=amd64
  fake="$(mktemp -d)"
  TMPDIRS+=("$fake")
  for v in "windows_$arch" "windows_$other" "linux_$other"; do
    printf '#!/bin/sh\necho "alvo errado: %s" >&2\nexit 1\n' "$v" > "$fake/go_${v}_exec"
    chmod +x "$fake/go_${v}_exec"
  done
  new_repo
  write_funcs internal/config/f.go config 1 0
  write_test internal/config/f_test.go config
  write_funcs internal/config/g_linux.go config 1 1
  { printf '//go:build cgo\n\n'; write_funcs internal/config/h.go config 1 2; cat "$REPO/internal/config/h.go"; } > "$REPO/h.tmp"
  mv "$REPO/h.tmp" "$REPO/internal/config/h.go"
  write_funcs "internal/config/k_$arch.go" config 1 3
  want="internal/config: cobertura 25,0% (mínimo 90,0%)"$'\n'"$REST"$'\n'"total: 1 achado(s)"
  run_check
  expect 1 "$want" || return 1
  for v in GOOS=windows "GOARCH=$other" CGO_ENABLED=0 GOOS=darwin; do
    run_check_env "$fake" "$v"
    expect 1 "$want" || { echo "  com $v"; return 1; }
  done
}

# O alvo é o linux: num host que não é linux o go test não roda o binário, e
# o verificador sai 2 sem medir. O go de .tools/bin diz que o host é darwin.
case_host_nao_linux() {
  new_repo sem-go
  write_funcs internal/config/f.go config 1 0
  write_test internal/config/f_test.go config
  mkdir -p "$REPO/.tools/bin"
  printf '%s\n' '#!/usr/bin/env bash' \
    "if [ \"\$1 \$2\" = 'env GOHOSTOS' ]; then echo darwin; exit 0; fi" \
    "exec '$REAL_TOOLS/bin/go' \"\$@\"" > "$REPO/.tools/bin/go"
  chmod +x "$REPO/.tools/bin/go"
  run_check
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"host linux"* ]]
}

# F07 da revisão: com o cgo ligado e sem compilador C no PATH, um pacote que
# importa net não compila. É falha de ambiente, não do pacote: sai 2 e diz
# que falta o compilador. Um pacote sem cgo continua medido.
case_sem_compilador_c() {
  local nocc f b
  nocc="$(mktemp -d)"
  TMPDIRS+=("$nocc")
  for f in /usr/bin/* /bin/*; do
    b="${f##*/}"
    case "$b" in
      gcc* | cc | c89* | c99* | *-gcc* | clang* | tcc | cpp* | *-cpp*) continue ;;
    esac
    [ -e "$nocc/$b" ] || ln -s "$f" "$nocc/$b"
  done
  new_repo
  mkdir -p "$REPO/internal/config"
  printf 'package config\n\nimport "net"\n\nfunc F0() int { return net.IPv4len - 4 }\n' > "$REPO/internal/config/f.go"
  write_test internal/config/f_test.go config
  run_check_env "" PATH="$nocc"
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"compilador C"* ]] ||
    { printf '  sem compilador, com net: código %s, saída %q\n' "$STATUS" "$OUT"; return 1; }
  new_repo
  write_funcs internal/config/f.go config 2 0
  write_test internal/config/f_test.go config
  run_check_env "" PATH="$nocc"
  expect 1 "internal/config: cobertura 50,0% (mínimo 90,0%)"$'\n'"$REST"$'\n'"total: 1 achado(s)"
}

case_espaco_no_nome; report "F01 .go com espaço no nome entra na conta" $?
case_linha_fora_do_formato; report "F01 linha do perfil fora do formato sai 2" $?
case_cgo; report "F03 pacote só com cgo é medido" $?
case_cgo_testmain; report "F03 instruções do cgo contam com TestMain sem m.Run" $?
case_excluido_no_linux; report "F03 pacote que o build exclui no linux é achado" $?
case_alvo_fixo; report "GOOS, GOARCH e CGO_ENABLED do ambiente não mudam a medida" $?
case_host_nao_linux; report "host que não é linux sai 2" $?
case_sem_compilador_c; report "F07 sem compilador C com o cgo ligado sai 2" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
