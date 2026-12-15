#!/usr/bin/env bash
# Testes de comportamento de scripts/check-coverage.sh sobre o que o go deixa
# fora da conta: nome de arquivo com espaço no perfil, linha de perfil fora do
# formato, arquivos cgo e pacote que o build exclui no linux. Cada caso monta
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
  local err_file
  err_file="$(mktemp)"
  TMPDIRS+=("$err_file")
  STATUS=0
  OUT="$(cd "$REPO" && bash "$CHECK" 2>"$err_file")" || STATUS=$?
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
# do número, vazia) sai 2; a linha mode: sozinha não. O go de .tools/bin é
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
  printf '%s\n' 'mode: set' 'x/b c.go:1.1,2.1 1 1' > "$REPO/perfil.txt"
  run_check
  expect 0 "$REST"$'\n'"total: 0 achado(s)"
}

case_espaco_no_nome; report "F01 .go com espaço no nome entra na conta" $?
case_linha_fora_do_formato; report "F01 linha do perfil fora do formato sai 2" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
