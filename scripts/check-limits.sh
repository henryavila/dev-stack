#!/usr/bin/env bash
# Limites duros da decisão 19 sobre os arquivos rastreados pelo git.
#
#   - arquivo .go, .sh ou PowerShell com mais de 400 linhas;
#   - função .sh ou PowerShell com mais de 60 linhas de corpo (em Go é o
#     funlen do golangci): as linhas entre a linha da definição e a da `}`
#     final, sem as duas, com comentários e brancos;
#   - hook bash (.sh sob catalog/ ou packs/) com mais de 150 linhas;
#   - núcleo com mais de 15.000 linhas de Go: .go sob internal/, sem _test.go,
#     sem internal/testkit/ e sem gerado.
#
# Extensões: .go com caixa (o go só compila .go); .sh, .ps1, .psm1 e .psd1 em
# qualquer caixa.
#
# Gerado: .go cuja primeira linha que não é vazia nem //go:build casa com
# ^// Code generated .* DO NOT EDIT\.$. Fica fora dos limites de linhas e do
# núcleo. Nenhuma outra exclusão existe. Limite conhecido: um .go escrito à
# mão com esse cabeçalho forjado foge dos limites (decisão pendente do ADR
# do D05).
#
# Linhas: as do arquivo da árvore de trabalho; a última conta mesmo sem \n;
# BOM UTF-8 e CR do fim da linha são tirados. CR sem LF (o arquivo viraria
# uma linha só e fugiria dos limites) é achado "fim de linha CR sem LF" na
# primeira linha onde aparece, em .go, .sh e PowerShell. Symlink e submódulo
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
# Função PowerShell (tokenização simples, sem parser):
#   - strings '...' e "..." (com crase de escape), here-strings @'...'@ e
#     @"..."@, comentários # e <# ... #> viram brancos antes de contar chaves;
#   - definição: `function` ou `filter` (sem caixa) no começo da linha ou
#     depois de ; { } | & (, seguido de nome, `(...)` opcional na mesma linha
#     e `{`; a função vai até a `}` que fecha essa `{` (pares de chaves);
#   - `function` ou `filter` sem nome válido, sem `{` na mesma linha ou com
#     parâmetros em várias linhas: achado "forma não reconhecida";
#   - o que a tokenização não sabe medir é achado, nunca passa: `}` sem par e
#     `{` que sobra no fim ("chaves desbalanceadas"), `$(` em string de aspas
#     duplas ou here-string @"..."@ ("subexpressão em string"), aspas
#     tipográficas “ ” ‘ ’ „ ‚ ‛ fora de comentário ("aspas tipográficas");
#   - `class`, `workflow` e `configuration` (sem caixa) no começo de instrução
#     são achado "forma não reconhecida": os métodos de class e o corpo de
#     workflow e configuration não são medidos (escolhida a opção mais
#     simples; medir métodos pede parser).
#   Limite conhecido: `#` colado no meio de um token (`a#b`) é lido como
#   comentário.
#
# Saída: `caminho:linha: mensagem` ou `caminho: mensagem` em stdout e, no fim,
# `total: N achado(s)`. Código 0 sem achado, 1 com achado, 2 incompleto.
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
unset CDPATH
export LC_ALL=C

readonly MAX_FILE=400 MAX_FUNC=60 MAX_HOOK=150 MAX_CORE=15000

# Programa awk: lê o arquivo no stdin e escreve um registro por linha,
# separado por tab: L<n> (linhas), R<linha> (primeira com CR sem LF), G
# (gerado), F<linha><corpo><nome>,
# N<linha> (forma não reconhecida) e, no PowerShell, S<linha> ($( em string),
# Q<linha> (aspas tipográficas), B<linha> (chave sem par) e C<linha> (class,
# workflow ou configuration).
read -r -d '' MEASURE_AWK << 'AWK' || :
  NR == 1 { sub(/^\357\273\277/, "") }
  { sub(/\r$/, ""); if (!cr && index($0, "\r")) cr = NR; line[NR] = $0 }
  END {
    printf "L\t%d\n", NR
    if (cr) printf "R\t%d\n", cr
    n = "[A-Za-z_][A-Za-z0-9_:.@-]*"
    if (KIND == "sh") exit
    if (KIND == "go") {
      for (i = 1; i <= NR; i++) {
        if (line[i] ~ /^[ \t]*$/ || line[i] ~ /^\/\/go:build/) continue
        if (line[i] ~ /^\/\/ Code generated .* DO NOT EDIT\.$/) print "G"
        break
      }
    } else {
      # PowerShell 1: código sem string nem comentário. st: 0 código,
      # 1 '...', 2 "...", 3 <#...#>, 4 @'...'@, 5 @"..."@.
      st = 0
      for (i = 1; i <= NR; i++) {
        s = line[i]; out = ""; j = 1
        if (st == 4 || st == 5) {
          if (substr(s, 1, 2) != (st == 4 ? "'@" : "\"@")) {
            if (st == 5 && index(s, "$(")) subx[i] = 1
            if (s ~ /\342\200[\230\231\232\233\234\235\236]/) tq[i] = 1
            code[i] = ""; continue
          }
          st = 0; out = "  "; j = 3
        }
        while (j <= length(s)) {
          c = substr(s, j, 1); c2 = substr(s, j, 2)
          if (st != 3 && substr(s, j, 3) ~ /^\342\200[\230\231\232\233\234\235\236]$/) tq[i] = 1
          if (st == 3) { if (c2 == "#>") { st = 0; out = out "  "; j += 2 } else { out = out " "; j++ }; continue }
          if (st == 1) { if (c == "'") st = 0; out = out " "; j++; continue }
          if (st == 2) {
            if (c == "`") { out = out "  "; j += 2; continue }
            if (c2 == "$(") subx[i] = 1
            if (c == "\"") st = 0
            out = out " "; j++; continue
          }
          if (c2 == "<#") { st = 3; out = out "  "; j += 2; continue }
          if (c == "#") break
          if ((c2 == "@'" || c2 == "@\"") && substr(s, j + 2) ~ /^[ \t]*$/) { st = (c2 == "@'") ? 4 : 5; break }
          if (c == "`") { out = out "  "; j += 2; continue }
          if (c == "'") st = 1
          else if (c == "\"") st = 2
          out = out ((st == 0) ? c : " "); j++
        }
        code[i] = out
      }
      # PowerShell 2: pares de chaves; shut[linha, coluna da {] = linha da }.
      sp = 0
      for (i = 1; i <= NR; i++) {
        for (j = 1; j <= length(code[i]); j++) {
          c = substr(code[i], j, 1)
          if (c == "{") { sp++; si[sp] = i; sj[sp] = j }
          else if (c == "}" && sp > 0) { shut[si[sp], sj[sp]] = i; sp-- }
          else if (c == "}") unb[i] = 1
        }
      }
      for (k = 1; k <= sp; k++) unb[si[k]] = 1
      # PowerShell 3: definições, em qualquer ponto da linha.
      for (i = 1; i <= NR; i++) {
        if (i in subx) printf "S\t%d\n", i
        if (i in tq) printf "Q\t%d\n", i
        if (i in unb) printf "B\t%d\n", i
        low = tolower(code[i]); off = 0
        if (low ~ /(^|[;{}|&(])[ \t]*(class|workflow|configuration)([ \t]|$)/) printf "C\t%d\n", i
        while (match(substr(low, off + 1), /(^|[;{}|&(])[ \t]*(function|filter)([ \t]|$)/)) {
          p = off + RSTART + RLENGTH
          off = p - 1
          r = substr(code[i], p)
          match(r, /^[ \t]*/); p += RLENGTH; r = substr(code[i], p)
          if (!match(r, "^" n)) { printf "N\t%d\n", i; continue }
          name = substr(r, 1, RLENGTH); p += RLENGTH
          match(substr(code[i], p), /^[ \t]*/); p += RLENGTH
          if (substr(code[i], p, 1) == "(") {
            depth = 0
            for (q = p; q <= length(code[i]); q++) {
              c = substr(code[i], q, 1)
              if (c == "(") depth++
              else if (c == ")" && --depth == 0) break
            }
            if (depth != 0) { printf "N\t%d\n", i; continue }
            p = q + 1
            match(substr(code[i], p), /^[ \t]*/); p += RLENGTH
          }
          if (substr(code[i], p, 1) != "{") { printf "N\t%d\n", i; continue }
          if (!((i, p) in shut)) continue
          if (shut[i, p] - i - 1 > MAXF) printf "F\t%d\t%d\t%s\n", i, shut[i, p] - i - 1, name
        }
      }
    }
  }
AWK
readonly MEASURE_AWK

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

# Mede um arquivo e emite os achados. $1 caminho, $2 tipo (go, sh, ps1).
check_file() {
  local path="$1" kind="$2" label lines=0 gen=0 status=0 tag a b c
  label="${path//[[:cntrl:]]/?}"
  awk -v KIND="$kind" -v MAXF="$MAX_FUNC" "$MEASURE_AWK" < "$path" > "$out_tmp" 2>/dev/null || status=$?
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
      R) finding "$label:$a: fim de linha CR sem LF" ;;
      C) finding "$label:$a: forma não reconhecida (class/workflow/configuration)" ;;
      N) finding "$label:$a: definição de função em forma não reconhecida" ;;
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
      *.go) kind='go' ;;
      *)
        case "${path,,}" in
          *.sh) kind='sh' ;;
          *.ps1 | *.psm1 | *.psd1) kind='ps1' ;;
          *) continue ;;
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
