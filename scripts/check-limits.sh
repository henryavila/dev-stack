#!/usr/bin/env bash
# Limites duros da decisão 19 sobre os arquivos rastreados pelo git.
#
#   - arquivo .go, .sh, shell sem .sh, PowerShell ou .awk com mais de 400
#     linhas;
#   - função .sh, shell sem .sh ou PowerShell com mais de 60 linhas de corpo
#     (em Go é o funlen do golangci): as linhas entre a linha da definição e
#     a da `}` final, sem as duas, com comentários e brancos; a função .awk
#     não é medida (pediria um parser de awk);
#   - hook bash (.sh ou shell sem .sh sob catalog/ ou packs/) com mais de
#     150 linhas;
#   - núcleo com mais de 15.000 linhas de Go: .go sob internal/, sem _test.go,
#     sem internal/testkit/ e sem gerado;
#   - pacote Go acima do teto de scripts/limits/ceilings.tsv (ADR 0002,
#     D05-30; gatelint pelo ADR 0024), contado como o núcleo, por pasta
#     exata; a linha com /* soma os subpacotes diretos (sem testdata/ e sem
#     pasta que começa por _ ou ., como o Go) e pode conferir cada um; o
#     subpacote com linha própria segue só ela (ADR 0042). O formato está no
#     cabeçalho da tabela; ausente, ilegível ou fora dele, sai 2.
#
# Extensões: .go com caixa (o go só compila .go); .sh, .ps1, .psm1, .psd1 e
# .awk em qualquer caixa. Como no shellcheck do gate.sh, todo arquivo sob
# scripts/hooks/ e todo arquivo sem uma dessas extensões que o shell_shebang
# de scripts/shell/shebang.sh (a mesma função do gate.sh) reconhece como
# shell são medidos como .sh; um arquivo sem extensão medida que não pode
# ser lido, ou cujo shebang não dá para classificar, sai 2.
#
# Gerado: .go cuja primeira linha que não é vazia nem //go:build casa com
# ^// Code generated .* DO NOT EDIT\.$. Fica fora dos limites de linhas, do
# núcleo e do teto do pacote. Nenhuma outra exclusão existe. O cabeçalho num
# comentário antes do package, fora dessa linha ou nela com recuo, é achado
# "cabeçalho de gerado fora da primeira linha útil ou com recuo" (D05-32): o
# Go o vê e o funlen pularia o arquivo. Limite aceito: um .go escrito à mão com o
# cabeçalho forjado na primeira linha útil foge dos limites; a recusa é da
# governança (D05-33, ADR 0017).
#
# Linhas: as do arquivo da árvore de trabalho; a última conta mesmo sem \n;
# BOM UTF-8 e CR do fim da linha são tirados. CR sem LF (o arquivo viraria
# uma linha só e fugiria dos limites) é achado "fim de linha CR sem LF" na
# primeira linha onde aparece, em todos os tipos medidos. Symlink e submódulo
# não são medidos; arquivo rastreado que sumiu da árvore de trabalho também
# não (não há o que medir).
#
# Função .sh: a contagem vem do shfmt (.tools/bin/shfmt, versão fixada em
# scripts/tools.versions), que lê o arquivo como bash (`-ln bash --to-json`).
# Cada nó FuncDecl dá a linha da definição (Pos) e a do fim (End); o corpo
# é End - Pos - 1, e uma `{` na linha seguinte à definição conta. Heredoc, string, grupo interno, nome
# com qualquer caractere e definição no meio da linha ficam a cargo do
# parser. Um .sh que o shfmt não lê é achado "não analisável pelo shfmt" na
# linha 1. Sem .tools/bin/shfmt, com algum .sh rastreado, a saída é 2.
#
# Função PowerShell (tokenização simples, sem parser): as regras estão no
# cabeçalho de scripts/limits/measure.awk, que as aplica.
#
# Saída: `caminho:linha: mensagem` ou `caminho: mensagem` em stdout e, no fim,
# `total: N achado(s)`. Código 0 sem achado, 1 com achado, 2 incompleto.
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
unset CDPATH
export LC_ALL=C

readonly MAX_FILE=400 MAX_FUNC=60 MAX_HOOK=150 MAX_CORE=15000

# Programa awk: lê o `shfmt --to-json` (um membro por linha, indentado por
# tab) e escreve F<linha><corpo><nome> por função acima do limite, em ordem
# de linha, ou X se a saída não tem a forma esperada. key[d] é a última chave
# que abriu objeto ou lista na indentação d; o estado da indentação d+1 é
# apagado quando o objeto que a contém fecha.
read -r -d '' FUNC_AWK << 'AWK' || :
  { match($0, /^\t*/); d = RLENGTH; s = substr($0, d + 1) }
  s ~ /^"[A-Za-z]+": [[{]$/ { k = s; sub(/^"/, "", k); sub(/".*$/, "", k); key[d] = k; next }
  s ~ /^"Type": "[A-Za-z]+",?$/ {
    t = s; sub(/^"Type": "/, "", t); sub(/",?$/, "", t); type[d] = t
    if (d == 1 && t == "File") file = 1
    next
  }
  s ~ /^"Line": [0-9]+,?$/ {
    v = s; gsub(/[^0-9]/, "", v)
    if (key[d - 1] == "Pos") pos[d - 1] = v
    if (key[d - 1] == "End") fin[d - 1] = v
    next
  }
  s ~ /^"Value": ".*",?$/ && key[d - 1] == "Name" {
    v = s; sub(/^"Value": "/, "", v); sub(/",?$/, "", v); sub(/^\357\273\277/, "", v)
    name[d - 1] = v
    next
  }
  s ~ /^[]}],?$/ {
    c = d + 1
    if (type[c] == "FuncDecl") {
      if (pos[c] == "" || fin[c] == "" || name[c] == "") bad = 1
      else if (fin[c] - pos[c] - 1 > MAXF) {
        out[pos[c]] = out[pos[c]] sprintf("F\t%d\t%d\t%s\n", pos[c], fin[c] - pos[c] - 1, name[c])
        if (pos[c] + 0 > last) last = pos[c] + 0
      }
    }
    delete type[c]; delete pos[c]; delete fin[c]; delete name[c]
  }
  END {
    if (bad || !file) { print "X"; exit }
    for (i = 1; i <= last; i++) if (i in out) printf "%s", out[i]
  }
AWK
readonly FUNC_AWK

list_tmp="" out_tmp="" json_tmp="" err_tmp=""
# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local f
  for f in "$list_tmp" "$out_tmp" "$json_tmp" "$err_tmp"; do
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

# Programa awk que mede linhas e funções PowerShell, ao lado deste script
# (os registros que ele escreve estão no cabeçalho dele).
MEASURE_AWK="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/limits/measure.awk"
readonly MEASURE_AWK

# Tabela de tetos por pacote, ao lado deste script (formato no cabeçalho dela).
CEILINGS="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/limits/ceilings.tsv"
readonly CEILINGS

# Reconhecimento do shell pelo shebang, o mesmo do shellcheck do gate.sh
# (scripts/shell/shebang.sh, ADR 0021). Sem ele, nada é medido.
SHEBANG_LIB="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/shell/shebang.sh"
if [ ! -f "$SHEBANG_LIB" ]; then
  fail_closed "auxiliar ausente: scripts/shell/shebang.sh"
fi
# shellcheck source=/dev/null # biblioteca comum com o gate.sh, ao lado deste script
source "$SHEBANG_LIB"

# $1 é o nome da variável global que recebe o caminho do temporário.
new_tmp() {
  local p status=0
  p="$(umask 077 && mktemp "${TMPDIR:-/tmp}/check-limits.XXXXXX" 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "mktemp falhou (código $status); não foi possível criar arquivo temporário"
  fi
  printf -v "$1" '%s' "$p"
}

readonly SHFMT='.tools/bin/shfmt'
count=0
core=0
paths=()
kinds=()
declare -A pkg_lines=() own_row=() # linhas de Go por pasta; pasta com linha própria
ceil_pat=() ceil_cap=() ceil_each=() ceil_adr=()

finding() {
  printf '%s\n' "$1"
  count=$((count + 1))
}

# Acrescenta ao $out_tmp os registros F das funções do .sh $1 ($2 é o rótulo),
# lidas pelo shfmt; arquivo que o shfmt não lê vira achado.
measure_sh() {
  local path="$1" label="$2" status=0
  "$SHFMT" -ln bash --to-json < "$path" > "$json_tmp" 2> "$err_tmp" || status=$?
  if [ "$status" -eq 1 ]; then
    finding "$label:1: não analisável pelo shfmt"
    printf '%s: shfmt: %s\n' "$label" "$(head -c 500 "$err_tmp")" >&2
    return 0
  fi
  if [ "$status" -ne 0 ]; then
    fail_closed "shfmt falhou (código $status) ao ler $label"
  fi
  awk -v MAXF="$MAX_FUNC" "$FUNC_AWK" < "$json_tmp" >> "$out_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "awk falhou (código $status) ao ler a saída do shfmt para $label"
  fi
}

# Mede um arquivo e emite os achados. $1 caminho, $2 tipo (go, sh, ps1, awk).
check_file() {
  local path="$1" kind="$2" label lines=0 gen=0 status=0 tag a b c
  label="${path//[[:cntrl:]]/?}"
  awk -v KIND="$kind" -v MAXF="$MAX_FUNC" -f "$MEASURE_AWK" < "$path" > "$out_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "awk falhou (código $status) ao medir $label"
  fi
  if [ "$kind" = 'sh' ]; then
    measure_sh "$path" "$label"
  fi
  while IFS=$'\t' read -r tag a b c; do
    case "$tag" in
      L) lines="$a" ;;
      G) gen=1 ;;
      F) finding "$label:$a: função $c com $b linhas no corpo (limite $MAX_FUNC)" ;;
      S) finding "$label:$a: subexpressão em string não analisável" ;;
      Q) finding "$label:$a: aspas tipográficas não analisáveis" ;;
      B) finding "$label:$a: chaves desbalanceadas (forma não reconhecida)" ;;
      H) finding "$label:$a: # colado em token (forma não reconhecida)" ;;
      R) finding "$label:$a: fim de linha CR sem LF" ;;
      C) finding "$label:$a: forma não reconhecida (class/workflow/configuration)" ;;
      N) finding "$label:$a: definição de função em forma não reconhecida" ;;
      E) finding "$label:$a: cabeçalho de gerado fora da primeira linha útil ou com recuo (ADR 0015)" ;;
      X) fail_closed "saída inesperada do shfmt ao medir $label" ;;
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
  case "$kind:$path" in
    go:*_test.go) ;;
    go:*/*) pkg_lines[${path%/*}]=$((${pkg_lines[${path%/*}]:-0} + lines)) ;;
  esac
}

# Lê a tabela de tetos em ceil_*; ausente, ilegível, vazia ou com linha fora
# do formato (inclusive pacote repetido) sai 2.
read_ceilings() {
  local line n=0 seen=' ' re
  re=$'^([A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*)(/[*])?\t([1-9][0-9]{0,8})\t(-|[1-9][0-9]{0,8})\t([0-9]{4})$'
  if [ ! -f "$CEILINGS" ] || [ ! -r "$CEILINGS" ]; then
    fail_closed "tabela de tetos ausente ou ilegível: scripts/limits/ceilings.tsv"
  fi
  while IFS= read -r line || [ -n "$line" ]; do
    n=$((n + 1))
    case "$line" in '' | '#'*) continue ;; esac
    if ! [[ "$line" =~ $re ]] || [[ "$seen" == *" ${line%%$'\t'*} "* ]] ||
      { [ -z "${BASH_REMATCH[3]}" ] && [ "${BASH_REMATCH[5]}" != '-' ]; }; then
      fail_closed "linha $n fora do formato em scripts/limits/ceilings.tsv"
    fi
    seen+="${line%%$'\t'*} "
    [ -n "${BASH_REMATCH[3]}" ] || own_row[${BASH_REMATCH[1]}]=1
    ceil_pat+=("${BASH_REMATCH[1]}${BASH_REMATCH[3]}")
    ceil_cap+=("${BASH_REMATCH[4]}")
    ceil_each+=("${BASH_REMATCH[5]}")
    ceil_adr+=("${BASH_REMATCH[6]}")
  done < "$CEILINGS"
  if [ "${#ceil_pat[@]}" -eq 0 ]; then
    fail_closed "tabela de tetos sem linha: scripts/limits/ceilings.tsv"
  fi
}

# Achado se $2 linhas passam do teto $3 do pacote $1 (ADR $4).
over() {
  if [ "$2" -gt "$3" ]; then
    finding "${1//[[:cntrl:]]/?}: $2 linhas de Go (teto $3, ADR $4)"
  fi
}

# Confere cada linha da tabela, na ordem dela; os subpacotes de uma linha com
# /* saem em ordem de nome. testdata/, _* e .* não são pacote: fora de pkgs.
check_ceilings() {
  local i base sum v p
  local -a pkgs=()
  for p in "${!pkg_lines[@]}"; do
    case "/$p/" in
      */testdata/* | */_* | */.*) ;;
      *) printf '%s\0' "$p" ;;
    esac
  done | sort -z > "$list_tmp"
  mapfile -d '' -t pkgs < "$list_tmp"
  for i in "${!ceil_pat[@]}"; do
    base="${ceil_pat[$i]%/[*]}"
    if [ "$base" = "${ceil_pat[$i]}" ]; then
      over "$base" "${pkg_lines[$base]:-0}" "${ceil_cap[$i]}" "${ceil_adr[$i]}"
      continue
    fi
    sum=0
    for p in "${pkgs[@]}"; do
      [ "${p%/*}" = "$base" ] && [ -z "${own_row[$p]:-}" ] || continue
      v="${pkg_lines[$p]}"
      sum=$((sum + v))
    done
    over "${ceil_pat[$i]}" "$sum" "${ceil_cap[$i]}" "${ceil_adr[$i]}"
    [ "${ceil_each[$i]}" != '-' ] || continue
    for p in "${pkgs[@]}"; do
      [ "${p%/*}" != "$base" ] || [ -n "${own_row[$p]:-}" ] ||
        over "$p" "${pkg_lines[$p]}" "${ceil_each[$i]}" "${ceil_adr[$i]}"
    done
  done
}

# Enche paths e kinds com os arquivos rastreados a medir.
list_files() {
  local rec mode path kind status=0
  local -a records=()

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
      scripts/hooks/*) kind='sh' ;; # como no shellcheck do gate.sh, com ou sem shebang
      *.go) kind='go' ;;
      *)
        case "${path,,}" in
          *.sh) kind='sh' ;;
          *.ps1 | *.psm1 | *.psd1) kind='ps1' ;;
          *.awk) kind='awk' ;;
          *)
            status=0
            shell_shebang "$path" || status=$?
            if [ "$status" -eq 2 ]; then
              fail_closed "não foi possível classificar o shebang de ${path//[[:cntrl:]]/?} (arquivo ilegível ou opção do env desconhecida)"
            fi
            [ "$status" -eq 0 ] || continue
            kind='sh'
            ;;
        esac
        ;;
    esac
    if [ -L "$path" ] || [ ! -f "$path" ]; then
      continue
    fi
    paths+=("$path")
    kinds+=("$kind")
  done
}

main() {
  local root i status=0

  if [ "$#" -ne 0 ]; then
    fail_closed "uso: check-limits.sh (sem argumentos)"
  fi
  new_tmp list_tmp
  new_tmp out_tmp
  new_tmp json_tmp
  new_tmp err_tmp

  root="$(git rev-parse --show-toplevel 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ] || [ -z "$root" ]; then
    fail_closed "não é um repositório git; não há arquivos rastreados para verificar"
  fi
  cd "$root" || fail_closed "não foi possível entrar na raiz do repositório"

  read_ceilings
  list_files
  case " ${kinds[*]-} " in
    *' sh '*)
      if [ ! -f "$SHFMT" ] || [ ! -x "$SHFMT" ]; then
        fail_closed "ferramenta ausente: $SHFMT (bash scripts/tools.sh a instala)"
      fi
      ;;
  esac
  for i in "${!paths[@]}"; do
    check_file "${paths[$i]}" "${kinds[$i]}"
  done

  check_ceilings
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
