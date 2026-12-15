#!/usr/bin/env bash
# Confere os sinais dos não-objetivos de docs/SPEC.md no código Go que o
# repositório compila. A tabela de sinais é scripts/nongoals/rules.txt.
#
# Como:
#   1. Exporta o índice do git para uma pasta temporária (arquivo não
#      rastreado não conta; vale o conteúdo do índice, como no check-terms).
#   2. Cada go.mod rastreado fora de testdata/ é um módulo. O go.mod passa
#      por `go mod edit -json`: require e replace contam como import. Um
#      replace local leva o módulo apontado para a análise também.
#   3. `go list -e -deps -test` em cada módulo, para GOOS linux, darwin e
#      windows com GOARCH amd64 e arm64, diz os imports e os arquivos que o
#      Go de fato compila: resolve symlink, pacote em testdata/ importado e
#      build constraints.
#   4. scripts/nongoals/scan.awk lê todo .go rastreado, compilado ou não
#      (veja o cabeçalho dele); a lista do go list diz só os imports e quais
#      arquivos compilam.
# O Go vem de <raiz>/.tools/bin/go, sem rede (GOPROXY=off, -mod=readonly).
# Sem go.mod rastreado nada compila, o Go não é exigido e todo .go é lido
# como fora do build.
# vendor/, go.work e submódulo não são analisados: viram achado.
#
# Saída: "caminho:linha: [regra] mensagem" em stdout e "total: N achado(s)".
# Código: 0 sem achado; 1 com achado; 2 incompleto (nada foi verificado).
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
unset CDPATH
export LC_ALL=C

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
LIB="$HERE/nongoals"

# Erro do pacote que não esconde import: pacote só de outro GOOS importado
# por arquivo comum (ele é lido no GOOS dele). Qualquer outro erro num
# pacote do repositório (import mal escrito, por exemplo) sai 2.
TOLERATED='build constraints exclude all Go files'

# Um registro por linha, separado por tab; veja scan.awk (G é arquivo cgo,
# K é pacote do #cgo pkg-config).
# Com -test, as variantes de teste do pacote trazem nos Imports os imports
# dos _test.go.
# shellcheck disable=SC2016 # o texto é template do go list, não expansão do shell
TPL='{{$d := .Dir}}P	{{$d}}	{{if .Error}}{{printf "%q" .Error.Err}}{{end}}
{{range .Imports}}I	{{$d}}	{{.}}
{{end}}{{range .GoFiles}}F	{{$d}}	{{.}}
{{end}}{{range .CgoFiles}}G	{{$d}}	{{.}}
{{end}}{{range .CgoPkgConfig}}K	{{$d}}	{{.}}
{{end}}{{range .TestGoFiles}}F	{{$d}}	{{.}}
{{end}}{{range .XTestGoFiles}}F	{{$d}}	{{.}}
{{end}}'

work="" tree="" GO=""
declare -A seen=()
links=()
# shellcheck disable=SC2329
cleanup() {
  if [ -n "$work" ]; then
    rm -rf "$work"
  fi
  return 0
}
trap cleanup EXIT

# Qualquer falha que não seja "achado" termina em 2.
# shellcheck disable=SC2329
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

# Roda o Go fixado sem rede, sem config do usuário e sem workspace. O cgo
# fica ligado: o cross-compile o desliga por padrão, e o arquivo cgo de
# outro GOOS sairia da lista do que compila.
go_run() {
  env GOENV=off GOFLAGS=-mod=readonly GOPROXY=off GOSUMDB=off GOWORK=off \
    GOTOOLCHAIN=local CGO_ENABLED=1 "$GO" "$@"
}

# Estrutura que o verificador não analisa vira achado, sem regra: sai 1 e
# pede um ADR antes de entrar.
unsupported() {
  printf '%s: %s\n' "${1//[[:cntrl:]]/?}" "$2" >> "$work/findings"
}

# Classifica um caminho rastreado: vendor/ e go.work viram achado; .go e
# go.mod com caractere de controle saem 2 (o nome cru quebraria as listas e
# a saída); os .go vão para $work/gofiles e os go.mod fora de testdata/,
# para $work/mods.
classify() {
  local path="$1" v
  case "/$path" in
    */vendor/*)
      v="/$path"
      v="${v%%/vendor/*}"
      v="${v#/}${v:+/}vendor/"
      if [ -z "${seen[$v]:-}" ]; then
        seen[$v]=1
        unsupported "$v" 'dependências vendorizadas não são suportadas (exigem ADR)'
      fi
      ;;
  esac
  case "/$path" in
    */go.work | */go.work.sum) unsupported "$path" 'workspace não suportado (exige ADR)' ;;
    *.go | */go.mod)
      case "$path" in
        *[[:cntrl:]]*) fail_closed "caminho de código Go com caractere de controle no índice (${path//[[:cntrl:]]/?}); renomeie o arquivo" ;;
      esac
      ;;
  esac
  case "$path" in
    *.go) printf '%s\n' "$path" >> "$work/gofiles" ;;
  esac
  case "/$path" in
    */testdata/*) ;;
    /go.mod) printf '.\n' >> "$work/mods" ;;
    */go.mod) printf '%s\n' "$(dirname -- "$path")" >> "$work/mods" ;;
  esac
}

# Exporta o índice para $tree e lista em $work/mods as pastas dos go.mod
# rastreados fora de testdata/. Sem filtro do git (lfs, crypt): o blob cru.
export_index() {
  local list="$work/list" rec rest mode sha path dest target status=0
  local -a records=()
  git ls-files -s -z > "$list" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git ls-files falhou (código $status); a lista de arquivos rastreados não é confiável"
  fi
  mapfile -d '' -t records < "$list"
  : > "$work/mods"
  for rec in "${records[@]}"; do
    [ -n "$rec" ] || continue
    mode="${rec%% *}"
    rest="${rec#* }"
    sha="${rest%% *}"
    path="${rest#*$'\t'}"
    dest="$tree/$path"
    case "$mode" in
      160000)
        unsupported "$path/" 'submódulo não suportado (exige ADR)'
        continue
        ;;
      100644 | 100755 | 120000) ;;
      *) fail_closed "modo git inesperado ($mode) em ${path//[[:cntrl:]]/?}" ;;
    esac
    mkdir -p -- "$(dirname -- "$dest")"
    status=0
    git cat-file blob "$sha" > "$dest" 2>/dev/null || status=$?
    if [ "$status" -ne 0 ]; then
      fail_closed "git cat-file falhou (código $status) em ${path//[[:cntrl:]]/?}"
    fi
    # Symlink volta a ser symlink: o Go compila o alvo, e o alvo é lido.
    if [ "$mode" = 120000 ]; then
      target="$(<"$dest")"
      rm -f -- "$dest"
      ln -s -- "$target" "$dest"
      links+=("$path")
    fi
    classify "$path"
  done
  check_links
}

# Normaliza pelo texto o caminho absoluto $1 (., .. e barras repetidas).
lexical() {
  local part out=""
  local -a parts=()
  IFS=/ read -r -d '' -a parts < <(printf '%s\0' "$1") || :
  for part in "${parts[@]}"; do
    case "$part" in
      '' | .) ;;
      ..) out="${out%/*}" ;;
      *) out+="/$part" ;;
    esac
  done
  printf '%s\n' "${out:-/}"
}

# Symlink rastreado que resolve fora da árvore, ou cujo alvo não existe
# nela, aponta para o que o índice não tem: vira achado. Quando nem a
# pasta do alvo existe, readlink -f falha, e o lugar sai do texto do alvo.
check_links() {
  local path real target
  [ ${#links[@]} -gt 0 ] || return 0
  for path in "${links[@]}"; do
    if ! real="$(readlink -f -- "$tree/$path" 2>/dev/null)"; then
      target="$(readlink -- "$tree/$path")"
      case "$target" in
        /*) real="$target" ;;
        *) real="$(lexical "$(dirname -- "$tree/$path")/$target")" ;;
      esac
    fi
    case "$real" in
      "$tree" | "$tree"/*)
        [ -e "$tree/$path" ] || unsupported "$path" 'symlink quebrado: o alvo não existe no repositório'
        ;;
      *) unsupported "$path" 'symlink para fora do repositório não é suportado (exige ADR)' ;;
    esac
  done
}

# Confere o go.mod do módulo $1 e devolve em $work/locals os replaces locais.
check_gomod() {
  local m="$1" label="go.mod" status=0
  [ "$m" = . ] || label="$m/go.mod"
  (cd "$tree/$m" && go_run mod edit -json) > "$work/modjson" 2> "$work/err" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "go mod edit falhou em ${label//[[:cntrl:]]/?}: $(head -c 400 "$work/err")"
  fi
  : > "$work/locals"
  status=0
  awk -v rules="$LIB/rules.txt" -v gomod="$tree/$m/go.mod" -v label="$label" \
    -v locals="$work/locals" -f "$LIB/rules.awk" -f "$LIB/gomod.awk" \
    < "$work/modjson" >> "$work/findings" || status=$?
  [ "$status" -eq 0 ] || exit 2
}

# Acrescenta a mods os módulos de replace local. O replace que não aponta
# para um módulo rastreado (fora da árvore, pasta não rastreada, sem
# go.mod) faz o Go ler código que o índice não tem: vira achado.
add_locals() {
  local m="$1" label="go.mod" p real rel
  [ "$m" = . ] || label="$m/go.mod"
  while IFS= read -r p; do
    case "$p" in
      /*) real="$p" ;;
      *) real="$tree/$m/$p" ;;
    esac
    real="$(cd -- "$real" 2>/dev/null && pwd -P)" || real=""
    case "$real" in
      "$tree") rel=. ;;
      "$tree"/*) rel="${real#"$tree"/}" ;;
      *) rel="" ;;
    esac
    if [ -z "$rel" ] || [ ! -f "$real/go.mod" ]; then
      unsupported "$label" "replace local \"$p\" não aponta para módulo rastreado (exige ADR)"
      continue
    fi
    printf '%s\n' "$rel" >> "$work/mods"
  done < "$work/locals"
}

# Um go list por alvo: GOOS linux, darwin e windows, GOARCH amd64 e arm64.
list_module() {
  local m="$1" goos goarch status
  for goos in linux darwin windows; do
    for goarch in amd64 arm64; do
      status=0
      (cd "$tree/$m" && GOOS="$goos" GOARCH="$goarch" go_run list -e -deps -test -f "$TPL" ./...) \
        >> "$work/raw" 2> "$work/err" || status=$?
      if [ "$status" -ne 0 ]; then
        fail_closed "go list falhou no módulo ${m//[[:cntrl:]]/?} ($goos/$goarch): $(head -c 400 "$work/err")"
      fi
    done
  done
}

# Fica só com pacotes do repositório, com pasta relativa; erro que pode
# esconder import sai 2. Grava $work/records, ordenado e sem repetição.
normalize() {
  local status=0 bad
  awk -F '\t' -v root="$tree" -v tol="$TOLERATED" '
    $2 != root && index($2, root "/") != 1 { next }
    { rel = ($2 == root) ? "." : substr($2, length(root) + 2) }
    $1 == "P" && $3 != "" && $3 !~ tol { print "E\t" rel "\t" $3; next }
    $1 == "I" || $1 == "K" { print $1 "\t" rel "\t" $3 }
    ($1 == "F" || $1 == "G") && $3 !~ /\// { print $1 "\t" rel "\t" $3 }
  ' "$work/raw" | sort -u > "$work/records" || status=$?
  [ "$status" -eq 0 ] || fail_closed "não foi possível ler a saída do go list"
  bad="$(awk -F '\t' '$1 == "E" { print $2 ": " $3; exit }' "$work/records")"
  if [ -n "$bad" ]; then
    fail_closed "erro do Go num pacote do repositório (${bad//[[:cntrl:]]/?})"
  fi
}

main() {
  local root status=0 i=0 m count=0
  local -a mods=()

  if ! git rev-parse --is-inside-work-tree > /dev/null 2>&1; then
    fail_closed "não é um repositório git; não há arquivos rastreados para verificar"
  fi
  root="$(git rev-parse --show-toplevel 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git rev-parse falhou (código $status); não foi possível localizar a raiz do repositório"
  fi
  cd "$root" || fail_closed "não foi possível entrar na raiz do repositório"

  work="$(umask 077 && mktemp -d "${TMPDIR:-/tmp}/check-nongoals.XXXXXX" 2>/dev/null)" ||
    fail_closed "mktemp falhou; não foi possível criar pasta temporária"
  mkdir "$work/tree"
  tree="$(cd "$work/tree" && pwd -P)"
  : > "$work/findings"
  : > "$work/raw"
  : > "$work/records"
  : > "$work/gofiles"
  export_index

  if [ -s "$work/mods" ]; then
    GO="$root/.tools/bin/go"
    if [ ! -x "$GO" ]; then
      fail_closed "ferramenta ausente: .tools/bin/go (bash scripts/tools.sh a instala)"
    fi
    while :; do
      mapfile -t mods < <(awk '!seen[$0]++' "$work/mods")
      [ "$i" -lt "${#mods[@]}" ] || break
      m="${mods[$i]}"
      check_gomod "$m"
      add_locals "$m"
      list_module "$m"
      i=$((i + 1))
    done
    normalize
  fi
  status=0
  awk -v root="$tree" -v rules="$LIB/rules.txt" -v recs="$work/records" -f "$LIB/rules.awk" \
    -f "$LIB/scan.awk" "$work/records" "$work/gofiles" >> "$work/findings" || status=$?
  [ "$status" -eq 0 ] || exit 2

  count="$(wc -l < "$work/findings")"
  cat "$work/findings"
  printf 'total: %d achado(s)\n' "$count"
  if [ "$count" -eq 0 ]; then
    exit 0
  fi
  exit 1
}

main "$@"
