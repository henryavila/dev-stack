#!/usr/bin/env bash
# Limites duros da decisão 19 sobre os arquivos rastreados pelo git.
#
#   - arquivo .go, .sh ou .ps1 com mais de 400 linhas;
#   - função .sh ou .ps1 com mais de 60 linhas (em Go é o funlen do golangci);
#   - hook bash (.sh sob catalog/ ou packs/) com mais de 150 linhas;
#   - núcleo com mais de 15.000 linhas de Go: .go sob internal/, sem _test.go,
#     sem internal/testkit/ e sem gerado.
#
# Gerado: .go cuja primeira linha que não é vazia nem //go:build casa com
# ^// Code generated .* DO NOT EDIT\.$. Fica fora dos limites de linhas e do
# núcleo. Nenhuma outra exclusão existe.
#
# Linhas: as do arquivo da árvore de trabalho; a última conta mesmo sem \n.
# Symlink e submódulo não são medidos; arquivo rastreado que sumiu da árvore
# de trabalho também não (não há o que medir).
#
# Detecção de função (heurística por texto, sem parser):
#   - definição .sh: `nome() {`, `function nome {` ou `function nome() {`;
#   - definição .ps1 (sem caixa): `function Nome {` ou `function Nome(...) {`;
#   - a função vai da linha da definição até a primeira linha seguinte que
#     começa com a mesma indentação da definição seguida de `}`; contam as
#     linhas entre as duas, inclusive;
#   - definição que fecha na mesma linha (`f() { x; }`; em .ps1 `{ x }`) tem
#     uma linha;
#   - definição sem esse fim: achado "função sem fim reconhecido";
#   - cabeça de função fora das formas acima (`{` na linha seguinte, corpo em
#     subshell, parâmetros em várias linhas): achado "forma não reconhecida".
#   Limite conhecido: um `}` na indentação da definição dentro de heredoc
#   encerra a função antes da hora.
#
# Saída: `caminho:linha: mensagem` ou `caminho: mensagem` em stdout e, no fim,
# `total: N achado(s)`. Código 0 sem achado, 1 com achado, 2 incompleto.
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
unset CDPATH
export LC_ALL=C

readonly MAX_FILE=400 MAX_FUNC=60 MAX_HOOK=150 MAX_CORE=15000

# Programa awk: lê o arquivo no stdin e escreve um registro por linha,
# separado por tab: L<n> (linhas), G (gerado), F<linha><tamanho><nome>,
# U<linha><nome> (sem fim) e N<linha> (forma não reconhecida).
read -r -d '' MEASURE_AWK << 'AWK' || :
  { sub(/\r$/, ""); line[NR] = $0 }
  END {
    printf "L\t%d\n", NR
    if (KIND == "go") {
      for (i = 1; i <= NR; i++) {
        if (line[i] ~ /^[ \t]*$/ || line[i] ~ /^\/\/go:build/) continue
        if (line[i] ~ /^\/\/ Code generated .* DO NOT EDIT\.$/) print "G"
        break
      }
      exit
    }
    n = "[A-Za-z_][A-Za-z0-9_:.@-]*"
    kw = "[Ff][Uu][Nn][Cc][Tt][Ii][Oo][Nn][ \t]+"
    if (KIND == "sh") {
      head = "^(function[ \t]+" n "|" n "[ \t]*\\(\\))"
      def = "^(function[ \t]+" n "([ \t]*\\(\\))?|" n "[ \t]*\\(\\))[ \t]*\\{"
      one = "[;&][ \t]*\\}([ \t;|&<>].*)?$"
    } else {
      head = "^" kw n
      def = "^" kw n "([ \t]*\\(.*\\))?[ \t]*\\{"
      one = "[ \t;]\\}[ \t]*$"
    }
    for (i = 1; i <= NR; i++) {
      match(line[i], /^[ \t]*/)
      ind = substr(line[i], 1, RLENGTH)
      rest = substr(line[i], RLENGTH + 1)
      if (rest !~ head) continue
      if (!match(rest, def)) { printf "N\t%d\n", i; continue }
      after = substr(rest, RSTART + RLENGTH)
      name = rest
      sub("^" kw, "", name)
      match(name, "^" n)
      name = substr(name, 1, RLENGTH)
      if (after ~ one) continue
      end = 0
      for (j = i + 1; j <= NR; j++) {
        if (substr(line[j], 1, length(ind)) == ind && substr(line[j], length(ind) + 1, 1) == "}") { end = j; break }
      }
      if (end == 0) printf "U\t%d\t%s\n", i, name
      else if (end - i + 1 > MAXF) printf "F\t%d\t%d\t%s\n", i, end - i + 1, name
    }
  }
AWK
readonly MEASURE_AWK

list_tmp="" out_tmp=""
# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local f
  for f in "$list_tmp" "$out_tmp"; do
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
  p="$(umask 077 && mktemp "${TMPDIR:-/tmp}/check-limits.XXXXXX" 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "mktemp falhou (código $status); não foi possível criar arquivo temporário"
  fi
  printf -v "$1" '%s' "$p"
}

count=0
core=0

finding() {
  printf '%s\n' "$1"
  count=$((count + 1))
}

# Mede um arquivo e emite os achados. $1 caminho, $2 tipo (go, sh, ps1).
check_file() {
  local path="$1" kind="$2" label lines=0 gen=0 status=0 tag a b c
  label="${path//[[:cntrl:]]/?}"
  awk -v KIND="$kind" -v MAXF="$MAX_FUNC" "$MEASURE_AWK" < "$path" > "$out_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "awk falhou (código $status) ao medir $label"
  fi
  while IFS=$'\t' read -r tag a b c; do
    case "$tag" in
      L) lines="$a" ;;
      G) gen=1 ;;
      F) finding "$label:$a: função $c com $b linhas (limite $MAX_FUNC)" ;;
      U) finding "$label:$a: função $b sem fim reconhecido" ;;
      N) finding "$label:$a: definição de função em forma não reconhecida" ;;
      *) fail_closed "saída inesperada do awk ao medir $label" ;;
    esac
  done < "$out_tmp"

  [ "$gen" -eq 0 ] || return 0
  if [ "$lines" -gt "$MAX_FILE" ]; then
    finding "$label: $lines linhas (limite $MAX_FILE)"
  fi
  case "$kind:$path" in
    sh:catalog/* | sh:packs/*)
      if [ "$lines" -gt "$MAX_HOOK" ]; then
        finding "$label: hook com $lines linhas (limite $MAX_HOOK)"
      fi
      ;;
  esac
  case "$path" in
    *_test.go | internal/testkit/*) ;;
    internal/*.go) core=$((core + lines)) ;;
  esac
}

main() {
  local root rec mode path kind status
  local -a records=()

  if [ "$#" -ne 0 ]; then
    fail_closed "uso: check-limits.sh (sem argumentos)"
  fi
  new_tmp list_tmp
  new_tmp out_tmp

  status=0
  root="$(git rev-parse --show-toplevel 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ] || [ -z "$root" ]; then
    fail_closed "não é um repositório git; não há arquivos rastreados para verificar"
  fi
  cd "$root" || fail_closed "não foi possível entrar na raiz do repositório"

  status=0
  git ls-files -s -z > "$list_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git ls-files falhou (código $status); a lista de arquivos rastreados não é confiável"
  fi
  mapfile -d '' -t records < "$list_tmp"

  for rec in "${records[@]}"; do
    [ -n "$rec" ] || continue
    mode="${rec%% *}"
    path="${rec#*$'\t'}"
    case "$mode" in
      100644 | 100755) ;;
      120000 | 160000) continue ;;
      *) fail_closed "modo git inesperado ($mode) em ${path//[[:cntrl:]]/?}" ;;
    esac
    case "$path" in
      *.go) kind='go' ;;
      *.sh) kind='sh' ;;
      *.ps1) kind='ps1' ;;
      *) continue ;;
    esac
    if [ -L "$path" ] || [ ! -f "$path" ]; then
      continue
    fi
    check_file "$path" "$kind"
  done

  if [ "$core" -gt "$MAX_CORE" ]; then
    finding "internal/: núcleo com $core linhas de Go (limite $MAX_CORE)"
  fi
  printf 'total: %d achado(s)\n' "$count"
  if [ "$count" -eq 0 ]; then
    exit 0
  fi
  exit 1
}

main "$@"
