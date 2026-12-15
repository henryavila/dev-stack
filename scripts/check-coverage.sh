#!/usr/bin/env bash
# Cobertura mínima de 90,0% nos pacotes puros da decisão 19.
#
# Para cada pasta da lista fixa abaixo (mudar a lista exige ADR):
#   - pasta que não existe: linha informativa `<pasta>: ainda não existe`,
#     sem achado; pasta sem pacote Go: `<pasta>: sem pacote Go`;
#   - os pacotes dela vêm de `go list ./<pasta>/...` (segue a pasta mesmo
#     quando é symlink; testdata, _* e .* ficam fora, como no go); para cada
#     um com .go que não é teste, roda `go test -coverprofile` e exige
#     cobertura >= 90,0%;
#   - .go com cgo conta como código; pasta com .go de produção que o go list
#     não dá como pacote (o build exclui todos no linux) é achado, porque a
#     cobertura dela não é medida;
#   - pacote sem arquivo de teste conta como 0,0%;
#   - `go test` que falha (teste quebrado ou que não compila) é achado;
#   - perfil sem bloco nenhum (TestMain que não chama m.Run) com instruções no
#     pacote é 0,0%. O número de instruções vem do próprio instrumentador do
#     go (`go tool cover -mode=set -var`, soma do NumStmt de cada arquivo),
#     que é o que gera os blocos do perfil; sem instrução nenhuma, passa.
#
# A cobertura é a fração de instruções cobertas do perfil, comparada em
# inteiros (sem arredondar para cima). Perfil sem a linha `mode:` ou com linha
# fora do formato `arquivo:l.c,l.c instruções contagem` é incompleto (saída
# 2); o nome do arquivo pode ter espaço. O go é sempre o de <raiz>/.tools/bin/go
# e o ambiente do go é fixo: GOTOOLCHAIN=local (não troca de versão sozinho),
# GOFLAGS vazio, GOENV=off (ignora `go env -w`) e GOWORK=off (ignora go.work
# acima do repositório).
#
# O alvo também é fixo, porque o perfil muda com ele: GOOS=linux (o que o
# script mede e diz, "sem arquivos para linux"), GOARCH vazio, que é a
# arquitetura do host (o go test roda o binário: amd64 fixo não rodaria num
# host arm64), e CGO_ENABLED=1 (.go com cgo conta como código; desligado, o go
# os ignora). Num host que não é linux o go test não roda o binário linux: sai
# 2 sem medir. Sem compilador C no PATH, o go test de um pacote com cgo (ou
# que importa net) falha: também sai 2, porque é o ambiente.
#
# Saída: `caminho: mensagem` em stdout e, no fim, `total: N achado(s)`; a saída
# do go que falhou vai para stderr. Código 0 sem achado, 1 com achado,
# 2 incompleto (inclusive `go list` que falha).
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
unset CDPATH
export LC_ALL=C
export GOTOOLCHAIN=local GOFLAGS='' GOENV=off GOWORK=off GOOS=linux CGO_ENABLED=1
unset GOARCH

readonly PACKAGES=(internal/config internal/resolve internal/plan)
readonly MIN_TENTHS=900 # 90,0% em décimos de ponto percentual

# Lê um perfil de cobertura e escreve "<instruções> <cobertas>". Um bloco que
# aparece mais de uma vez conta uma vez, coberto se alguma vez foi. Cada linha
# é lida pela direita (o nome do arquivo pode ter espaço); a primeira tem de
# ser `mode:` e qualquer outra fora do formato escreve só X.
read -r -d '' PROFILE_AWK << 'AWK' || :
  NR == 1 { if ($0 !~ /^mode: [a-z]+$/) bad = 1; next }
  $0 !~ /^.+:[0-9]+\.[0-9]+,[0-9]+\.[0-9]+ [0-9]+ [0-9]+$/ { bad = 1; next }
  {
    k = substr($0, 1, length($0) - length($NF) - length($(NF - 1)) - 2)
    stmts[k] = $(NF - 1)
    if ($NF > 0) hit[k] = 1
  }
  END {
    if (bad || NR == 0) { print "X"; exit }
    total = 0; covered = 0
    for (k in stmts) { total += stmts[k]; if (k in hit) covered += stmts[k] }
    printf "%d %d\n", total, covered
  }
AWK
readonly PROFILE_AWK

# Lê a saída de `go tool cover -mode=set -var` e escreve a soma do NumStmt.
read -r -d '' NUMSTMT_AWK << 'AWK' || :
  /NumStmt:/ { on = 1; next }
  on && /^[ \t]*},?[ \t]*$/ { on = 0 }
  on && $1 ~ /^[0-9]+,$/ { n += $1 + 0 }
  END { printf "%d\n", n }
AWK
readonly NUMSTMT_AWK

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
declare -A LISTED=() # pasta de cada pacote com código que o go list deu

finding() {
  printf '%s\n' "$1"
  count=$((count + 1))
}

# Escreve em stdout o número de instruções dos .go de produção do pacote $1,
# medido pelo instrumentador de cobertura do go.
source_statements() {
  local pkg="$1" file sum n=0 status=0
  local -a files=()
  mapfile -t files < <("$GO" list -f '{{range .GoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}' "$pkg" 2>/dev/null) || :
  for file in "${files[@]}"; do
    [ -n "$file" ] || continue
    sum="$("$GO" tool cover -mode=set -var=DevstackCover "$file" 2>/dev/null | awk "$NUMSTMT_AWK")" || status=$?
    if [ "$status" -ne 0 ] || [ -z "$sum" ]; then
      fail_closed "go tool cover falhou em $file"
    fi
    n=$((n + sum))
  done
  if [ "${#files[@]}" -eq 0 ]; then
    fail_closed "go list não listou os arquivos de $pkg"
  fi
  printf '%d\n' "$n"
}

# Mede a cobertura do pacote $1 (caminho de importação), impresso como $2;
# $3 é o número de arquivos de teste.
check_package() {
  local pkg="$1" label="$2" tests="$3" status=0 sums total covered tenths
  if [ "$tests" -eq 0 ]; then
    finding "$label: sem teste, cobertura 0,0% (mínimo 90,0%)"
    return 0
  fi
  : > "$prof_tmp"
  "$GO" test -coverprofile="$prof_tmp" "$pkg" > "$log_tmp" 2>&1 || status=$?
  if [ "$status" -ne 0 ]; then
    cat "$log_tmp" >&2
    # Sem compilador C o cgo ligado não compila (net, os/user): é o
    # ambiente, não o pacote.
    if grep -E 'C compiler .*not found' "$log_tmp" > /dev/null; then
      fail_closed "sem compilador C no PATH para o cgo (CGO_ENABLED=1) ao testar $label; instale um (gcc)"
    fi
    finding "$label: go test falhou (código $status)"
    return 0
  fi
  sums="$(awk "$PROFILE_AWK" < "$prof_tmp")" || fail_closed "não foi possível ler o perfil de cobertura de $label"
  if [ "$sums" = X ]; then
    fail_closed "perfil de cobertura de $label fora do formato esperado"
  fi
  read -r total covered <<< "$sums"
  if [ "$total" -eq 0 ]; then
    total="$(source_statements "$pkg")"
    if [ "$total" -gt 0 ]; then
      finding "$label: perfil sem blocos (o teste não chamou m.Run?), cobertura 0,0% (mínimo 90,0%)"
    fi
    return 0
  fi
  if [ $((covered * 1000)) -lt $((total * MIN_TENTHS)) ]; then
    tenths=$((covered * 1000 / total))
    finding "$label: cobertura $((tenths / 10)),$((tenths % 10))% (mínimo 90,0%)"
  fi
}

# Grava em $list_tmp um pacote por linha de ./$1/...: caminho de importação,
# número de .go de produção, de .go com cgo, de teste e de teste externo, E
# quando o go acusou erro, e a pasta, separados por 0x1f (separador que não é
# espaço, para campo vazio não sumir no read).
list_packages() {
  local status=0
  "$GO" list -e -f '{{.ImportPath}}{{"\x1f"}}{{len .GoFiles}}{{"\x1f"}}{{len .CgoFiles}}{{"\x1f"}}{{len .TestGoFiles}}{{"\x1f"}}{{len .XTestGoFiles}}{{"\x1f"}}{{if .Error}}E{{end}}{{"\x1f"}}{{.Dir}}' \
    "./$1/..." > "$list_tmp" 2> "$log_tmp" || status=$?
  if [ "$status" -ne 0 ]; then
    cat "$log_tmp" >&2
    fail_closed "go list falhou (código $status) em $1"
  fi
}

# Dá como achado cada pasta sob $1 (raiz $2) com .go de produção que o go list
# não deu como pacote com código: o build exclui todos no linux (_windows.go,
# //go:build ignore). testdata, _* e .* ficam fora, como no go. Retorna 0 se
# achou alguma.
check_unlisted() {
  local root_dir="$1" root="$2" file dir label status=0 found=1
  local -A seen=()
  local -a files=()
  find -H "$root/$root_dir" -mindepth 1 \( -name testdata -o -name '_*' -o -name '.*' \) -prune \
    -o -type f -name '*.go' ! -name '*_test.go' -print0 2> "$log_tmp" | sort -z > "$list_tmp" || status=$?
  if [ "$status" -ne 0 ]; then
    cat "$log_tmp" >&2
    fail_closed "find falhou (código $status) em $root_dir"
  fi
  mapfile -d '' -t files < "$list_tmp"
  for file in "${files[@]}"; do
    dir="${file%/*}"
    [ -z "${LISTED[$dir]+x}" ] && [ -z "${seen[$dir]+x}" ] || continue
    seen[$dir]=1
    label="${dir#"$root"/}"
    finding "${label//[[:cntrl:]]/?}: pacote sem arquivos para linux; cobertura não medida"
    found=0
  done
  return "$found"
}

# Mede os pacotes da pasta $1 da lista, a partir da raiz $2.
check_root() {
  local root_dir="$1" root="$2" pkg dir src cgo test xtest err label found=0
  list_packages "$root_dir"
  while IFS=$'\x1f' read -r pkg src cgo test xtest err dir; do
    [ -n "$pkg" ] || continue
    src=$((src + cgo))
    # Erro sem arquivo de produção é o go sem conseguir ler a pasta (padrão
    # fora do módulo, go.mod aninhado): nada foi medido.
    if [ -n "$err" ] && [ "$src" -eq 0 ]; then
      "$GO" list "$pkg" >&2 || :
      fail_closed "go list não conseguiu ler $root_dir"
    fi
    [ "$src" -gt 0 ] || continue
    found=1
    LISTED[$dir]=1
    label="$pkg"
    case "$dir" in
      "$root"/*) label="${dir#"$root"/}" ;;
    esac
    check_package "$pkg" "${label//[[:cntrl:]]/?}" $((test + xtest))
  done < "$list_tmp"
  if check_unlisted "$root_dir" "$root"; then
    found=1
  fi
  if [ "$found" -eq 0 ]; then
    printf '%s: sem pacote Go\n' "$root_dir"
  fi
}

main() {
  local root pkg status host=""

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
  status=0
  host="$("$GO" env GOHOSTOS 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ] || [ "$host" != linux ]; then
    fail_closed "o alvo é o linux e só roda num host linux (host: ${host:-desconhecido})"
  fi
  new_tmp list_tmp
  new_tmp prof_tmp
  new_tmp log_tmp

  for pkg in "${PACKAGES[@]}"; do
    if [ ! -d "$pkg" ]; then
      printf '%s: ainda não existe\n' "$pkg"
      continue
    fi
    check_root "$pkg" "$root"
  done

  printf 'total: %d achado(s)\n' "$count"
  if [ "$count" -eq 0 ]; then
    exit 0
  fi
  exit 1
}

main "$@"
