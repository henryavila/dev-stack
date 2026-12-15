#!/usr/bin/env bash
# Cobertura mínima de 90,0% nos pacotes puros da decisão 19.
#
# Para cada pasta da lista fixa abaixo (mudar a lista exige ADR):
#   - pasta que não existe: linha informativa `<pasta>: ainda não existe`,
#     sem achado;
#   - cada pacote dentro dela (a própria pasta e as subpastas com .go que não
#     é teste; testdata, _* e .* ficam fora, como no go): roda
#     `go test -coverprofile` e exige cobertura >= 90,0%;
#   - pacote sem _test.go conta como 0,0%;
#   - `go test` que falha (teste quebrado ou que não compila) é achado.
#
# A cobertura é a fração de instruções cobertas do perfil, comparada em
# inteiros (sem arredondar para cima). O go é sempre o de <raiz>/.tools/bin/go,
# com GOTOOLCHAIN=local para não trocar de versão sozinho.
#
# Saída: `caminho: mensagem` em stdout e, no fim, `total: N achado(s)`; a saída
# do go test que falhou vai para stderr. Código 0 sem achado, 1 com achado,
# 2 incompleto.
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
unset CDPATH
export LC_ALL=C
export GOTOOLCHAIN=local

readonly PACKAGES=(internal/config internal/resolve internal/plan)
readonly MIN_TENTHS=900 # 90,0% em décimos de ponto percentual

# Lê um perfil de cobertura e escreve "<instruções> <cobertas>". Um bloco que
# aparece mais de uma vez conta uma vez, coberto se alguma vez foi.
read -r -d '' PROFILE_AWK << 'AWK' || :
  NR > 1 && NF == 3 {
    stmts[$1] = $2
    if ($3 > 0) hit[$1] = 1
  }
  END {
    total = 0; covered = 0
    for (k in stmts) { total += stmts[k]; if (k in hit) covered += stmts[k] }
    printf "%d %d\n", total, covered
  }
AWK
readonly PROFILE_AWK

list_tmp="" prof_tmp="" log_tmp=""
# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local f
  for f in "$list_tmp" "$prof_tmp" "$log_tmp"; do
    if [ -n "$f" ]; then
      rm -f "$f"
    fi
  done
  return 0
}
trap cleanup EXIT

# Qualquer falha que não seja achado termina em 2.
# shellcheck disable=SC2329 # chamada pelo trap
on_err() {
  local s=$?
  trap - ERR
  printf 'erro: falha inesperada (código %d); nada foi verificado\n' "$s" >&2 || :
  exit 2
}
trap on_err ERR

fail_closed() {
  printf 'erro: %s; nada foi verificado\n' "$1" >&2
  exit 2
}

# $1 é o nome da variável global que recebe o caminho do temporário.
new_tmp() {
  local p status=0
  p="$(umask 077 && mktemp "${TMPDIR:-/tmp}/check-coverage.XXXXXX" 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "mktemp falhou (código $status); não foi possível criar arquivo temporário"
  fi
  printf -v "$1" '%s' "$p"
}

count=0
GO=""

finding() {
  printf '%s\n' "$1"
  count=$((count + 1))
}

# Verdadeiro quando a pasta $1 tem um .go do tipo $2: test (_test.go) ou src
# (.go que não é teste).
has_go() {
  local f kind
  for f in "$1"/*.go; do
    [ -f "$f" ] || continue
    case "$f" in
      *_test.go) kind='test' ;;
      *) kind='src' ;;
    esac
    if [ "$kind" = "$2" ]; then
      return 0
    fi
  done
  return 1
}

# Mede a cobertura do pacote da pasta $1 (relativa à raiz).
check_package() {
  local dir="$1" label status=0 sums total covered tenths
  label="${dir//[[:cntrl:]]/?}"
  if ! has_go "$dir" test; then
    finding "$label: sem teste, cobertura 0,0% (mínimo 90,0%)"
    return 0
  fi
  : > "$prof_tmp"
  "$GO" test -coverprofile="$prof_tmp" "./$dir" > "$log_tmp" 2>&1 || status=$?
  if [ "$status" -ne 0 ]; then
    cat "$log_tmp" >&2
    finding "$label: go test falhou (código $status)"
    return 0
  fi
  sums="$(awk "$PROFILE_AWK" < "$prof_tmp")" || fail_closed "não foi possível ler o perfil de cobertura de $label"
  read -r total covered <<< "$sums"
  if [ "$total" -eq 0 ]; then
    return 0
  fi
  if [ $((covered * 1000)) -lt $((total * MIN_TENTHS)) ]; then
    tenths=$((covered * 1000 / total))
    finding "$label: cobertura $((tenths / 10)),$((tenths % 10))% (mínimo 90,0%)"
  fi
}

# Lista em $list_tmp as pastas de pacote sob $1, em ordem.
list_packages() {
  local status=0
  { find "$1" \( -name testdata -o -name '_*' -o -name '.*' \) -prune -o -type d -print0 \
    | sort -z; } > "$list_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "find falhou (código $status) em $1"
  fi
}

main() {
  local root pkg dir status found
  local -a dirs=()

  if [ "$#" -ne 0 ]; then
    fail_closed "uso: check-coverage.sh (sem argumentos)"
  fi
  status=0
  root="$(git rev-parse --show-toplevel 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ] || [ -z "$root" ]; then
    fail_closed "não é um repositório git; não há pacotes para verificar"
  fi
  cd "$root" || fail_closed "não foi possível entrar na raiz do repositório"

  GO="$root/.tools/bin/go"
  if [ ! -x "$GO" ]; then
    fail_closed "ferramenta ausente: .tools/bin/go (bash scripts/tools.sh a instala)"
  fi
  new_tmp list_tmp
  new_tmp prof_tmp
  new_tmp log_tmp

  for pkg in "${PACKAGES[@]}"; do
    if [ ! -d "$pkg" ]; then
      printf '%s: ainda não existe\n' "$pkg"
      continue
    fi
    list_packages "$pkg"
    mapfile -d '' -t dirs < "$list_tmp"
    found=0
    for dir in "${dirs[@]}"; do
      if has_go "$dir" src; then
        found=1
        check_package "$dir"
      fi
    done
    if [ "$found" -eq 0 ]; then
      printf '%s: sem pacote Go\n' "$pkg"
    fi
  done

  printf 'total: %d achado(s)\n' "$count"
  if [ "$count" -eq 0 ]; then
    exit 0
  fi
  exit 1
}

main "$@"
